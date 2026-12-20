import Foundation

/// Which agent pane a screenshot goes to, remembered between captures.
struct ScreenshotTarget: Equatable {
    let paneID: String
    let session: String

    private static let key = "screenshot.lastTarget"

    /// tmux ids are only stable for one server's life, so the session name rides along: a
    /// renumbered %N in another session is not the pane the user chose.
    static func load(_ defaults: UserDefaults = .standard) -> ScreenshotTarget? {
        guard let raw = defaults.string(forKey: key) else { return nil }
        let parts = raw.split(separator: "\t", maxSplits: 1, omittingEmptySubsequences: false)
        guard parts.count == 2, !parts[0].isEmpty else { return nil }
        return ScreenshotTarget(paneID: String(parts[0]), session: String(parts[1]))
    }

    func save(_ defaults: UserDefaults = .standard) {
        defaults.set(paneID + "\t" + session, forKey: Self.key)
    }
}

enum ScreenshotTargets {
    /// The default target: the agent pane a terminal showed most recently (what the user was
    /// looking at before the capture), then the last target used, then the most recently
    /// active agent. A pane waiting on the user is never the default.
    static func defaultTarget(candidates: [Agent], viewedAt: [String: Int64], last: ScreenshotTarget?) -> Agent? {
        let open = candidates.filter { $0.state != .waiting }
        if let viewed = open
            .filter({ (viewedAt[$0.paneID] ?? 0) > 0 })
            .max(by: { (viewedAt[$0.paneID] ?? 0) < (viewedAt[$1.paneID] ?? 0) }) {
            return viewed
        }
        if let last, let a = open.first(where: { $0.paneID == last.paneID && $0.session == last.session }) {
            return a
        }
        return open.max(by: { $0.activityAt < $1.activityAt }) ?? candidates.first
    }

    /// The agent pane a terminal showed most recently, waiting or not; nil when none was.
    static func recentPane(candidates: [Agent], viewedAt: [String: Int64]) -> String? {
        candidates
            .filter { (viewedAt[$0.paneID] ?? 0) > 0 }
            .max { (viewedAt[$0.paneID] ?? 0) < (viewedAt[$1.paneID] ?? 0) }?
            .paneID
    }

    /// `viewed_at` per pane id from `gtmux panes --json`; empty on anything unexpected.
    static func viewedAt(fromPanesJSON data: Data) -> [String: Int64] {
        struct Row: Decodable {
            let pane_id: String
            let viewed_at: Int64?
        }
        guard let rows = try? JSONDecoder().decode([Row].self, from: data) else { return [:] }
        var out: [String: Int64] = [:]
        for r in rows {
            if let v = r.viewed_at, v > 0 { out[r.pane_id] = v }
        }
        return out
    }
}

enum ScreenshotSendResult: Equatable {
    case delivered(queued: Bool)
    case activeTurnAccepted
    case refusedWaiting
    /// An explicit refusal before mutation, with a protocol reason rather than a human request.
    case refusedUnavailable(String)
    /// Refused as waiting AFTER the paste: the Enter was withheld, so the note and the image
    /// path may still be in the agent's input box.
    case heldAfterPaste
    case paneGone
    /// The fresh agent list could not be read, so nothing was checked or sent.
    case agentsUnreadable
    case refusedDraft(String)
    case duplicate
    case notConfirmed(String)
    case failed(String)

    var isSuccess: Bool {
        if case .activeTurnAccepted = self { return true }
        if case .delivered = self { return true }
        return false
    }

    var receiptState: String {
        switch self {
        case .activeTurnAccepted: return "active-turn-accepted"
        case .delivered(queued: true): return "queued"
        case .delivered(queued: false): return "delivered"
        default: return "not-delivered"
        }
    }

    /// Stable diagnostics only: never log message text, image paths or arbitrary stderr.
    var reasonCode: String {
        switch self {
        case .refusedWaiting: return "confirmation-required"
        case .refusedUnavailable(let code): return code
        case .heldAfterPaste: return "held-after-paste"
        case .paneGone: return "target-gone"
        case .agentsUnreadable: return "agents-unavailable"
        case .refusedDraft: return "unsent-draft"
        case .duplicate: return "duplicate-guard"
        case .notConfirmed: return "receipt-unconfirmed"
        case .failed: return "send-failed"
        default: return "accepted"
        }
    }
}

/// Sends the note and the image file through `gtmux send`, which verifies the landing,
/// guards an unsent draft and refuses an identical payload sent twice. The file is copied
/// into gtmux's uploads dir by `--attach`, named by its content, so a retry of the same
/// screenshot and note is the same message and the interlock can recognise it.
enum ScreenshotSender {
    static func arguments(pane: String, png: String) -> [String] {
        ["send", "--json", pane, "--message-file", "-", "--attach", png]
    }

    /// Checks the target against a FRESH agent list (nil when it could not be read). A
    /// waiting agent is refused: typed text and Enter could answer its permission prompt or
    /// question for the user. A pane id is only stable for one tmux server, so the session
    /// must match too: %N reused by another session is not the pane the user chose.
    static func preflight(target: String, session: String, agents: [Agent]?) -> ScreenshotSendResult? {
        guard let agents else { return .agentsUnreadable }
        guard let a = agents.first(where: { $0.paneID == target }),
              session.isEmpty || a.session == session else { return .paneGone }
        if a.state == .waiting { return .refusedWaiting }
        return nil
    }

    static func interpret(status: Int32, stdout: String, stderr: String) -> ScreenshotSendResult {
        struct Reply: Decodable {
            let delivered: Bool
            let state: String
            let evidence: String?
        }
        if let line = stdout.split(separator: "\n").last,
           let reply = try? JSONDecoder().decode(Reply.self, from: Data(line.utf8)) {
            let evidence = reply.evidence ?? ""
            let inconsistent = "inconsistent send receipt"
            if reply.delivered && !["landed", "sent"].contains(reply.state) {
                return .notConfirmed(inconsistent)
            }
            if status != 0 && ["landed", "sent", "queued"].contains(reply.state) { return .notConfirmed(inconsistent) }
            if reply.state == "queued" && reply.delivered || ["landed", "sent"].contains(reply.state) && !reply.delivered { return .notConfirmed(inconsistent) }
            switch reply.state {
            case "landed", "sent": return .delivered(queued: false)
            case "queued":
                if evidence.hasPrefix("codex-active-accepted:") {
                    guard evidence.count > "codex-active-accepted:".count else {
                        return .notConfirmed("missing active turn receipt")
                    }
                    return .activeTurnAccepted
                }
                if evidence == "codex-active-already-accepted" { return .activeTurnAccepted }
                return .delivered(queued: true)
            case "refused-draft": return .refusedDraft(evidence)
            case "refused-duplicate": return .duplicate
            case "refused-waiting":
                if pastedFirst(evidence) { return .heldAfterPaste }
                if evidence == "input-awaiting-confirmation" ||
                    evidence == "the agent is waiting on a decision (a permission prompt or a question)" ||
                    evidence == "a choice menu is on the screen" || evidence.hasPrefix("a choice menu is open: ") {
                    return .refusedWaiting
                }
                if unavailableReasons.contains(evidence) { return .refusedUnavailable(evidence) }
                // This state also carries identity/connection failures. Unknown evidence
                // is not proof of a pending human request or of successful delivery.
                return .notConfirmed(evidence.isEmpty ? "refusal-reason-unavailable" : evidence)
            default: return .notConfirmed(evidence.isEmpty ? reply.state : evidence)
            }
        }
        let message = stderr.isEmpty ? "gtmux send exited \(status)" : stderr
        if message.contains("pane not found") || message.contains("找不到该 pane") { return .paneGone }
        return .failed(message)
    }

    /// `gtmux send` starts the evidence of a refusal that came after the paste with one of
    /// these (dispatch.EvidenceHeldBeforeEnter / EvidenceHeldBeforeRetry).
    static let pastedPrefixes = ["stopped before Enter: ", "Enter not retried: "]
    static let unavailableReasons: Set<String> = [
        "codex-frontend-unavailable", "expected-conversation-changed", "codex-input-target-changed",
        "input-metadata-unavailable", "input-metadata-rejected", "input-metadata-mismatch",
        "input-thread-not-loaded", "input-state-unavailable", "input-turn-unavailable",
        "input-turn-rejected", "input-turn-changed", "input-turn-view-unavailable"
    ]

    static func pastedFirst(_ evidence: String) -> Bool {
        pastedPrefixes.contains { evidence.hasPrefix($0) }
    }

    static let preflightTimeout: TimeInterval = 4
    static let dispatchTimeout: TimeInterval = 15

    /// Re-reads the agents with a bounded 4s timeout, then sends with a bounded 15s timeout,
    /// off the main thread; reports on the main queue so a hung CLI can never lock the editor.
    static func send(pane: String, session: String, note: String, png: URL,
                     completion: @escaping (ScreenshotSendResult) -> Void) {
        sendBounded(
            pane: pane,
            session: session,
            note: note,
            png: png,
            readAgents: { GtmuxCLI.capturePoll(["agents", "--json", "--pane", $0], timeout: preflightTimeout) },
            runDispatch: { args, stdinData in
                GtmuxCLI.captureBounded(args, timeout: dispatchTimeout, stdin: stdinData)
            },
            completion: completion
        )
    }

    static func sendBounded(
        pane: String,
        session: String,
        note: String,
        png: URL,
        readAgents: @escaping @Sendable (String) -> Data?,
        runDispatch: @escaping @Sendable ([String], Data) -> (status: Int32, stdout: String, stderr: String),
        completion: @escaping (ScreenshotSendResult) -> Void
    ) {
        DispatchQueue.global(qos: .userInitiated).async {
            // A failed read is not "the pane is gone": say what actually happened.
            let agents = readAgents(pane).flatMap { try? JSONDecoder().decode([Agent].self, from: $0) }
            let result: ScreenshotSendResult
            let stage: String
            if let refused = preflight(target: pane, session: session, agents: agents) {
                result = refused
                stage = "preflight"
            } else {
                let r = runDispatch(arguments(pane: pane, png: png.path), Data((note + "\n").utf8))
                result = interpret(status: r.status, stdout: r.stdout, stderr: r.stderr)
                stage = "dispatch"
            }
            DiagLog.act("act.screenshot.send", target: pane, outcome: result.isSuccess ? "ok" : "refused",
                        "screenshot input receipt", ["receipt_state": result.receiptState,
                            "reason_code": result.reasonCode, "stage": stage])
            DispatchQueue.main.async { completion(result) }
        }
    }
}
