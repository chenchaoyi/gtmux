import AppKit
import os
import SwiftUI
import XCTest

@testable import GtmuxBar

private func decodeProposalJSON<T: Decodable>(_ json: String) throws -> T {
    let decoder = JSONDecoder()
    decoder.keyDecodingStrategy = .convertFromSnakeCase
    return try decoder.decode(T.self, from: Data(json.utf8))
}

private final class ProposalFakeClient: HQWorkspaceServing, @unchecked Sendable {
    struct RecordedAction: Equatable {
        let id: String
        let action: String
        let reason: String?
    }

    private let lock = NSLock()
    private var _snapshot: HQWorkspaceSnapshot
    private var _recorded: [RecordedAction] = []
    private var _calibrationSnapshot: HQCalibrationSnapshot?
    private var _calibrationFetchCount = 0
    var failActionError: Error?
    var failCalibrationError: Error?
    var gate: DispatchSemaphore?
    var entered: DispatchSemaphore?

    init(snapshot: HQWorkspaceSnapshot, calibration: HQCalibrationSnapshot? = nil) {
        self._snapshot = snapshot
        self._calibrationSnapshot = calibration
    }

    var calibrationFetchCount: Int {
        lock.withLock { _calibrationFetchCount }
    }

    func setCalibration(_ snap: HQCalibrationSnapshot?) {
        lock.withLock { _calibrationSnapshot = snap }
    }

    var recorded: [RecordedAction] {
        lock.lock()
        defer { lock.unlock() }
        return _recorded
    }

    func updateSnapshot(_ transform: (inout HQWorkspaceSnapshot) -> Void) {
        lock.lock()
        defer { lock.unlock() }
        transform(&self._snapshot)
    }

    func snapshot() throws -> HQWorkspaceSnapshot {
        lock.lock()
        defer { lock.unlock() }
        return _snapshot
    }

    func detail(_ scope: String, before: UInt64?, earlier: Int) throws -> HQWorkspaceDetail {
        try decodeProposalJSON(
            #"{"schema":1,"messages":[],"turns":[],"earlier_available":false,"changes":[],"events":[],"warnings":[]}"#
        )
    }

    func participant(_ matter: String, association: String) throws -> HQWorkspaceDetail {
        try detail(matter, before: nil, earlier: 0)
    }

    func act(_ action: HQWorkspaceAction) throws {}
    func drain() throws {}

    func actOnProposal(id: String, action: String, reason: String?) async throws {
        let err: Error? = lock.withLock {
            _recorded.append(RecordedAction(id: id, action: action, reason: reason))
            return failActionError
        }
        entered?.signal()
        if let gate {
            await withCheckedContinuation { cont in
                DispatchQueue.global(qos: .userInitiated).async {
                    _ = gate.wait(timeout: .now() + 5)
                    cont.resume()
                }
            }
        }
        if let err { throw err }
        lock.withLock {
            if var proposals = _snapshot.overview?.proposals {
                proposals.removeAll { $0.id == id }
                _snapshot.overview?.proposals = proposals
                _snapshot.revision += 1
            }
        }
    }

    func fetchCalibration() async throws -> HQCalibrationSnapshot {
        let (snap, err) = lock.withLock { () -> (HQCalibrationSnapshot?, Error?) in
            _calibrationFetchCount += 1
            return (_calibrationSnapshot, failCalibrationError)
        }
        if let err { throw err }
        if let snap { return snap }
        return HQCalibrationSnapshot(
            windowDays: 30,
            tally: HQCalibrationTally(sinceSec: 0, given: 0, taken: 0, declined: 0, moot: 0, open: 0, omissions: 0),
            categories: [],
            recentFeedback: [],
            expiredStale: 0
        )
    }
}

@MainActor
final class HQProposalsTests: XCTestCase {
    private func makeProposal(
        id: String,
        category: String = "hygiene",
        autonomyLevel: String = "L2",
        reversibility: String = "reversible",
        project: String? = "gtmux",
        summary: String = "Clean stale worktree",
        whyNow: String = "Branch merged 2 days ago.",
        proposedAction: String = "Run git worktree prune"
    ) -> HQProposal {
        HQProposal(
            id: id,
            category: category,
            project: project,
            matterId: nil,
            summary: summary,
            whyNow: whyNow,
            evidenceRefs: ["git:branch-merged"],
            proposedAction: proposedAction,
            autonomyLevel: autonomyLevel,
            reversibility: reversibility,
            status: "open",
            createdAt: 1_700_000_000,
            expiresAt: 1_700_604_800,
            decidedAt: nil,
            decisionReason: nil,
            deferUntil: nil,
            adviceId: "adv-1"
        )
    }

    private func snapshotWithProposalsJSON() -> String {
        #"{"schema":1,"revision":3,"matters":[{"id":"matter-input","title":"Approve release target","state":"needs-input","created_at":100,"updated_at":100,"revision":1,"participants":[],"user_input":{"id":"q-1","kind":"decision","prompt":"Confirm release channel","why":"Blocking release decision.","impact":"Selects destination.","choices":["Beta","Prod"],"at":100}}],"conversations":[],"overview":{"generated_at":200,"since":100,"needs_input":[{"matter_id":"matter-input"}],"following":[],"recent":[],"recent_total":0,"proposals":[{"id":"prop-l2","category":"hygiene","project":"gtmux","matter_id":"matter-input","summary":"Prune merged worktree","why_now":"Branch merged and idle for 3 days.","evidence_refs":["git:merged","pane:%12"],"proposed_action":"Remove clean worktree /tmp/wt-old","autonomy_level":"L2","reversibility":"reversible","status":"open","created_at":150,"expires_at":750,"advice_id":"adv-42"},{"id":"prop-l4","category":"momentum","project":"gtmux","summary":"Force-push rebased release branch","why_now":"Release branch diverged after hotfix.","proposed_action":"git push --force-with-lease origin release","autonomy_level":"L4","reversibility":"irreversible","status":"open","created_at":160}]}}"#
    }

    func testProposalDecodingWithAndWithoutProposalsField() throws {
        let withProposals: HQWorkspaceSnapshot = try decodeProposalJSON(snapshotWithProposalsJSON())
        let proposals = try XCTUnwrap(withProposals.overview?.proposals)
        XCTAssertEqual(proposals.count, 2)
        XCTAssertEqual(HQOverviewModel.proposals(in: withProposals).count, 2)

        let first = proposals[0]
        XCTAssertEqual(first.id, "prop-l2")
        XCTAssertEqual(first.category, "hygiene")
        XCTAssertEqual(first.project, "gtmux")
        XCTAssertEqual(first.matterId, "matter-input")
        XCTAssertEqual(first.summary, "Prune merged worktree")
        XCTAssertEqual(first.whyNow, "Branch merged and idle for 3 days.")
        XCTAssertEqual(first.evidenceRefs, ["git:merged", "pane:%12"])
        XCTAssertEqual(first.proposedAction, "Remove clean worktree /tmp/wt-old")
        XCTAssertEqual(first.autonomyLevel, "L2")
        XCTAssertEqual(first.reversibility, "reversible")
        XCTAssertEqual(first.status, "open")
        XCTAssertEqual(first.createdAt, 150)
        XCTAssertEqual(first.expiresAt, 750)
        XCTAssertEqual(first.adviceId, "adv-42")
        XCTAssertTrue(first.allowsStandingAuto)

        let second = proposals[1]
        XCTAssertEqual(second.id, "prop-l4")
        XCTAssertEqual(second.autonomyLevel, "L4")
        XCTAssertEqual(second.reversibility, "irreversible")
        XCTAssertFalse(second.allowsStandingAuto)

        // Verify backward-compatible decoding when older CLIs omit "proposals".
        let legacyJSON = #"{"schema":1,"revision":1,"matters":[],"conversations":[],"overview":{"generated_at":200,"since":100,"needs_input":[],"following":[],"recent":[],"recent_total":0}}"#
        let withoutProposals: HQWorkspaceSnapshot = try decodeProposalJSON(legacyJSON)
        XCTAssertNil(withoutProposals.overview?.proposals)
        XCTAssertTrue(HQOverviewModel.proposals(in: withoutProposals).isEmpty)

        // Verify Codable round-trip preserves equality.
        let encoded = try JSONEncoder().encode(first)
        let roundTripped = try JSONDecoder().decode(HQProposal.self, from: encoded)
        XCTAssertEqual(roundTripped, first)
    }

    func testAllowsStandingAutoGating() {
        XCTAssertTrue(makeProposal(id: "p1", autonomyLevel: "L1", reversibility: "reversible").allowsStandingAuto)
        XCTAssertTrue(makeProposal(id: "p2", autonomyLevel: "L2", reversibility: "reversible").allowsStandingAuto)
        XCTAssertFalse(makeProposal(id: "p3", autonomyLevel: "L3", reversibility: "reversible").allowsStandingAuto)
        XCTAssertFalse(makeProposal(id: "p4", autonomyLevel: "L4", reversibility: "reversible").allowsStandingAuto)
        XCTAssertFalse(makeProposal(id: "p5", autonomyLevel: "L1", reversibility: "irreversible").allowsStandingAuto)
        XCTAssertFalse(makeProposal(id: "p6", autonomyLevel: "L2", reversibility: "irreversible").allowsStandingAuto)
        XCTAssertFalse(makeProposal(id: "p7", autonomyLevel: "L3", reversibility: "irreversible").allowsStandingAuto)
        XCTAssertFalse(makeProposal(id: "p8", autonomyLevel: "L4", reversibility: "irreversible").allowsStandingAuto)
    }

    func testClientActOnProposalCLIArgs() async throws {
        let capturedLock = OSAllocatedUnfairLock(initialState: [[String]]())
        var captured: [[String]] { capturedLock.withLock { $0 } }
        let client = HQWorkspaceClient(execute: { args, _ in
            capturedLock.withLock { $0.append(args) }
            return (0, #"{"proposal":{"id":"prop-1","status":"approved"}}"#, "")
        })

        try await client.actOnProposal(id: "prop-1", action: "approve", reason: nil)
        try await client.actOnProposal(id: "prop-2", action: "dismiss", reason: "  not now  ")
        try await client.actOnProposal(id: "prop-3", action: "defer", reason: "   ")

        XCTAssertEqual(captured.count, 3)
        XCTAssertEqual(captured[0], ["hq", "proposals", "act", "--id", "prop-1", "--action", "approve", "--json"])
        XCTAssertEqual(captured[1], ["hq", "proposals", "act", "--id", "prop-2", "--action", "dismiss", "--reason", "not now", "--json"])
        XCTAssertEqual(captured[2], ["hq", "proposals", "act", "--id", "prop-3", "--action", "defer", "--json"])

        let failing = HQWorkspaceClient(execute: { _, _ in
            (1, "", "cannot grant standing auto-allow to an irreversible or non-L1/L2 proposal")
        })
        do {
            try await failing.actOnProposal(id: "prop-l4", action: "always", reason: nil)
            XCTFail("Expected failing CLI command to throw")
        } catch {
            XCTAssertTrue(error.localizedDescription.contains("irreversible"))
        }
    }

    func testStoreActOnProposalStateTransitionsAndRefresh() async throws {
        let initial: HQWorkspaceSnapshot = try decodeProposalJSON(snapshotWithProposalsJSON())
        let fake = ProposalFakeClient(snapshot: initial)
        let entered = DispatchSemaphore(value: 0)
        let release = DispatchSemaphore(value: 0)
        fake.entered = entered
        fake.gate = release

        let store = HQWorkspaceStore(client: fake, resources: HQResourceStore(read: { _ in nil }))
        store.refresh()
        try await HQChoiceTestSupport.waitUntil { !store.loading }
        XCTAssertEqual(HQOverviewModel.proposals(in: store.snapshot).map(\.id), ["prop-l2", "prop-l4"])
        let serialBefore = store.refreshSerial

        let actionTask = Task {
            await store.actOnProposal(id: "prop-l2", action: "always", reason: "safe cleanup")
        }

        // Wait until the client call is in flight and verify busy proposal ID tracking.
        try await HQChoiceTestSupport.waitUntil {
            entered.wait(timeout: .now()) == .success
        }
        XCTAssertEqual(store.actingProposalId, "prop-l2")

        release.signal()
        await actionTask.value

        XCTAssertNil(store.actingProposalId)
        XCTAssertNil(store.error)
        XCTAssertEqual(store.refreshSerial, serialBefore + 1)
        XCTAssertEqual(
            fake.recorded,
            [ProposalFakeClient.RecordedAction(id: "prop-l2", action: "always", reason: "safe cleanup")]
        )
        XCTAssertEqual(HQOverviewModel.proposals(in: store.snapshot).map(\.id), ["prop-l4"])
    }

    func testStoreActOnProposalErrorHandling() async throws {
        let initial: HQWorkspaceSnapshot = try decodeProposalJSON(snapshotWithProposalsJSON())
        let fake = ProposalFakeClient(snapshot: initial)
        fake.failActionError = HQWorkspaceError.command("proposal already decided")

        let store = HQWorkspaceStore(client: fake, resources: HQResourceStore(read: { _ in nil }))
        store.refresh()
        try await HQChoiceTestSupport.waitUntil { !store.loading }
        XCTAssertEqual(HQOverviewModel.proposals(in: store.snapshot).count, 2)

        await store.actOnProposal(id: "prop-l4", action: "approve", reason: nil)

        XCTAssertNil(store.actingProposalId)
        XCTAssertEqual(store.error, "proposal already decided")
        XCTAssertEqual(HQOverviewModel.proposals(in: store.snapshot).map(\.id), ["prop-l2", "prop-l4"])
    }

    func testOverviewRendersProposalsTraySeparatelyAndGatesAlwaysAllow() async throws {
        NativeUIProbe.prepareAccessibility()
        let snapshot: HQWorkspaceSnapshot = try decodeProposalJSON(snapshotWithProposalsJSON())
        let fake = ProposalFakeClient(snapshot: snapshot)
        let store = HQWorkspaceStore(client: fake, resources: HQResourceStore(read: { _ in nil }))
        store.refresh()
        try await HQChoiceTestSupport.waitUntil { !store.loading }

        for scheme in [ColorScheme.light, .dark] {
            for width in [CGFloat(640), 1000] {
                let host = NSHostingView(
                    rootView: HQWorkspaceOverview(l10n: .shared, store: store)
                        .environment(\.colorScheme, scheme)
                        .font(HQTypography.body)
                        .background(Color(nsColor: .windowBackgroundColor))
                )
                let window = NSWindow(
                    contentRect: NSRect(x: 100, y: 100, width: width, height: 860),
                    styleMask: [.borderless],
                    backing: .buffered,
                    defer: false
                )
                window.isReleasedWhenClosed = false
                window.appearance = NSAppearance(named: scheme == .dark ? .darkAqua : .aqua)
                window.contentView = host
                window.orderFront(nil)
                defer { window.close() }

                try await Task.sleep(nanoseconds: 120_000_000)
                host.layoutSubtreeIfNeeded()

                XCTAssertNotNil(NativeUIProbe.find("hq-overview-matter-matter-input", in: host))
                XCTAssertNotNil(NativeUIProbe.find("hq-overview-proposals", in: host))
                XCTAssertNotNil(NativeUIProbe.find("hq-proposal-prop-l2", in: host))
                XCTAssertNotNil(NativeUIProbe.find("hq-proposal-prop-l4", in: host))

                // Reversible L2 exposes all four 1-tap actions including Always allow.
                XCTAssertNotNil(NativeUIProbe.find("hq-proposal-approve-prop-l2", in: host))
                XCTAssertNotNil(NativeUIProbe.find("hq-proposal-defer-prop-l2", in: host))
                XCTAssertNotNil(NativeUIProbe.find("hq-proposal-dismiss-prop-l2", in: host))
                XCTAssertNotNil(NativeUIProbe.find("hq-proposal-always-prop-l2", in: host))

                // Irreversible L4 exposes Approve/Snooze/Dismiss but NEVER Always allow.
                XCTAssertNotNil(NativeUIProbe.find("hq-proposal-approve-prop-l4", in: host))
                XCTAssertNotNil(NativeUIProbe.find("hq-proposal-defer-prop-l4", in: host))
                XCTAssertNotNil(NativeUIProbe.find("hq-proposal-dismiss-prop-l4", in: host))
                XCTAssertNil(NativeUIProbe.find("hq-proposal-always-prop-l4", in: host))

                XCTAssertLessThanOrEqual(host.fittingSize.width, width + 1, "Proposal tray overflow at width \(width)")
            }
        }
        store.stop()
    }

    func testPHP5004_ProposalHarmTierDecodingAndHighImpactHelper() throws {
        let highJSON = #"{"id":"p-high","category":"neglect","summary":"Fix failing deploy","why_now":"Blocked","proposed_action":"Inspect CI","autonomy_level":"L1","reversibility":"reversible","harm_tier":"high","status":"open","created_at":150}"#
        let lowJSON = #"{"id":"p-low","category":"hygiene","summary":"Tidy cache","why_now":"Minor","proposed_action":"Clean","autonomy_level":"L2","reversibility":"reversible","harm_tier":"low","status":"open","created_at":160}"#
        let unsetJSON = #"{"id":"p-med","category":"momentum","summary":"Merge PR","why_now":"Green","proposed_action":"Merge","autonomy_level":"L1","reversibility":"reversible","status":"open","created_at":170}"#

        let high: HQProposal = try decodeProposalJSON(highJSON)
        let low: HQProposal = try decodeProposalJSON(lowJSON)
        let unset: HQProposal = try decodeProposalJSON(unsetJSON)

        XCTAssertEqual(high.harmTier, "high")
        XCTAssertTrue(high.isHighHarm)
        XCTAssertEqual(low.harmTier, "low")
        XCTAssertFalse(low.isHighHarm)
        XCTAssertNil(unset.harmTier)
        XCTAssertFalse(unset.isHighHarm)
    }

    func testUDC006CalibrationModelsAndDecisionsCounts() async throws {
        let calibrationJSON = #"""
        {
          "window_days": 30,
          "tally": {
            "sinceSec": 1700000000,
            "given": 12,
            "taken": 7,
            "declined": 3,
            "moot": 1,
            "open": 0,
            "omissions": 1
          },
          "categories": [
            {
              "about": "hygiene",
              "given": 6,
              "taken": 1,
              "declined": 5,
              "moot": 0,
              "open": 0,
              "omissions": 0,
              "highHarmOmissions": 0,
              "harmPrevented": 1,
              "harmMissed": 0,
              "harmWeightedRate": 0.17,
              "takenRate": 0.1667,
              "hasRate": true,
              "shouldThrottle": true,
              "eligibleForL3": false,
              "throttleRecovered": false,
              "holdState": "change_throttle",
              "holdReason": "user-override",
              "userOverride": "quiet",
              "userOverrideReason": "Too noisy for now",
              "effectiveMode": "quiet"
            },
            {
              "about": "neglect",
              "given": 6,
              "taken": 6,
              "declined": 0,
              "moot": 0,
              "open": 0,
              "omissions": 1,
              "highHarmOmissions": 1,
              "harmPrevented": 18,
              "harmMissed": 10,
              "harmWeightedRate": 0.64,
              "takenRate": 1.0,
              "hasRate": true,
              "shouldThrottle": false,
              "eligibleForL3": false,
              "throttleRecovered": true,
              "holdState": "recover_omission",
              "holdReason": "high-harm-omission-guard",
              "effectiveMode": "normal"
            }
          ],
          "recent_feedback": [
            {
              "id": "adv-om-1",
              "at": 1700000100,
              "what": "Missed stalled release branch",
              "why": "CI failed overnight",
              "about": "neglect",
              "harmTier": "high",
              "outcome": "omission",
              "words": "Always flag stalled releases",
              "markedAt": 1700000200
            }
          ],
          "expired_stale": 2
        }
        """#

        // Verify decoding with both snake_case strategy (used by HQWorkspaceClient) and default JSONDecoder.
        let snapSnake: HQCalibrationSnapshot = try decodeProposalJSON(calibrationJSON)
        let snapDefault = try JSONDecoder().decode(HQCalibrationSnapshot.self, from: Data(calibrationJSON.utf8))
        XCTAssertEqual(snapSnake, snapDefault)

        XCTAssertEqual(snapSnake.windowDays, 30)
        XCTAssertEqual(snapSnake.expiredStale, 2)
        XCTAssertEqual(snapSnake.tally.given, 12)
        XCTAssertEqual(snapSnake.tally.taken, 7)
        XCTAssertEqual(snapSnake.tally.declined, 3)
        XCTAssertEqual(snapSnake.tally.moot, 1)
        XCTAssertEqual(snapSnake.tally.open, 0)
        XCTAssertEqual(snapSnake.tally.omissions, 1)

        XCTAssertEqual(snapSnake.categories.count, 2)
        let hygiene = snapSnake.categories[0]
        XCTAssertEqual(hygiene.about, "hygiene")
        XCTAssertEqual(hygiene.effectiveMode, "quiet")
        XCTAssertEqual(hygiene.userOverride, "quiet")
        XCTAssertEqual(hygiene.userOverrideReason, "Too noisy for now")
        XCTAssertEqual(hygiene.selectedOverrideMode, "quiet")
        XCTAssertTrue(hygiene.hasRate)
        XCTAssertTrue(hygiene.shouldThrottle)
        XCTAssertEqual(hygiene.takenRate, 0.1667, accuracy: 0.0001)

        let neglect = snapSnake.categories[1]
        XCTAssertEqual(neglect.about, "neglect")
        XCTAssertEqual(neglect.effectiveMode, "normal")
        XCTAssertNil(neglect.userOverride)
        XCTAssertEqual(neglect.selectedOverrideMode, "auto")
        XCTAssertEqual(neglect.omissions, 1)
        XCTAssertEqual(neglect.highHarmOmissions, 1)
        XCTAssertEqual(neglect.harmPrevented, 18)
        XCTAssertEqual(neglect.harmMissed, 10)
        XCTAssertTrue(neglect.throttleRecovered)
        XCTAssertEqual(neglect.holdState, "recover_omission")
        XCTAssertEqual(neglect.holdReason, "high-harm-omission-guard")

        XCTAssertEqual(snapSnake.recentFeedback.count, 1)
        let fb = snapSnake.recentFeedback[0]
        XCTAssertEqual(fb.id, "adv-om-1")
        XCTAssertEqual(fb.at, 1_700_000_100)
        XCTAssertEqual(fb.what, "Missed stalled release branch")
        XCTAssertEqual(fb.why, "CI failed overnight")
        XCTAssertEqual(fb.about, "neglect")
        XCTAssertEqual(fb.harmTier, "high")
        XCTAssertEqual(fb.outcome, "omission")
        XCTAssertEqual(fb.words, "Always flag stalled releases")
        XCTAssertEqual(fb.markedAt, 1_700_000_200)

        // Verify omission wrapper decoding and CLI arguments via HQWorkspaceClient.
        let omissionWrapperJSON = #"{"id":"adv-om-1","snapshot":\#(calibrationJSON)}"#
        let wrapped: HQCalibrationOmissionResponse = try decodeProposalJSON(omissionWrapperJSON)
        XCTAssertEqual(wrapped.id, "adv-om-1")
        XCTAssertEqual(wrapped.snapshot, snapSnake)

        let capturedArgsLock = OSAllocatedUnfairLock(initialState: [[String]]())
        var capturedArgs: [[String]] { capturedArgsLock.withLock { $0 } }
        let client = HQWorkspaceClient(execute: { args, _ in
            capturedArgsLock.withLock { $0.append(args) }
            if args.contains("omission") {
                return (0, omissionWrapperJSON, "")
            }
            return (0, calibrationJSON, "")
        })

        let fetched = try await client.fetchCalibration()
        let overridden = try await client.setCalibrationOverride(about: "hygiene", mode: "quiet", reason: "  less noise  ")
        let reported = try await client.reportCalibrationOmission(
            what: "Missed stalled release branch",
            about: "neglect",
            harm: "high",
            why: "CI failed overnight"
        )
        XCTAssertEqual(fetched, snapSnake)
        XCTAssertEqual(overridden, snapSnake)
        XCTAssertEqual(reported, snapSnake)
        XCTAssertEqual(capturedArgs[0], ["hq", "calibration", "status", "--json"])
        XCTAssertEqual(capturedArgs[1], ["hq", "calibration", "override", "--about", "hygiene", "--mode", "quiet", "--reason", "less noise", "--json"])
        XCTAssertEqual(capturedArgs[2], ["hq", "calibration", "omission", "--what", "Missed stalled release branch", "--about", "neglect", "--harm", "high", "--why", "CI failed overnight", "--json"])

        // Verify HQOverviewModel Blocking + Suggestions counts: explicit server counts and fallback.
        let explicitDecisionsJSON = #"{"schema":1,"revision":5,"matters":[],"conversations":[],"overview":{"generated_at":200,"since":100,"human_input":[{"matter_id":"m1"}],"needs_input":[{"matter_id":"m1"}],"following":[],"proposals":[{"id":"p1","category":"hygiene","summary":"Clean","why_now":"Old","proposed_action":"Prune","autonomy_level":"L2","reversibility":"reversible","status":"open","created_at":150},{"id":"p2","category":"neglect","summary":"Check PR","why_now":"Stale","proposed_action":"Review","autonomy_level":"L1","reversibility":"reversible","status":"open","created_at":160}],"decisions":{"blocking_count":2,"suggestions_count":3,"total_count":5},"recent":[],"recent_total":0}}"#
        let explicitSnap: HQWorkspaceSnapshot = try decodeProposalJSON(explicitDecisionsJSON)
        XCTAssertEqual(
            HQOverviewModel.decisions(in: explicitSnap),
            HQOverviewDecisions(blockingCount: 2, suggestionsCount: 3, totalCount: 5)
        )

        let fallbackHumanInputJSON = #"{"schema":1,"revision":4,"matters":[],"conversations":[],"overview":{"generated_at":200,"since":100,"human_input":[{"matter_id":"m1"}],"needs_input":[{"matter_id":"m1"}],"following":[],"proposals":[{"id":"p1","category":"hygiene","summary":"Clean","why_now":"Old","proposed_action":"Prune","autonomy_level":"L2","reversibility":"reversible","status":"open","created_at":150},{"id":"p2","category":"neglect","summary":"Check PR","why_now":"Stale","proposed_action":"Review","autonomy_level":"L1","reversibility":"reversible","status":"open","created_at":160}],"recent":[],"recent_total":0}}"#
        let fallbackSnap: HQWorkspaceSnapshot = try decodeProposalJSON(fallbackHumanInputJSON)
        XCTAssertNil(fallbackSnap.overview?.decisions)
        XCTAssertEqual(
            fallbackSnap.overview?.resolvedDecisions,
            HQOverviewDecisions(blockingCount: 1, suggestionsCount: 2, totalCount: 3)
        )
        XCTAssertEqual(
            HQOverviewModel.decisions(in: fallbackSnap),
            HQOverviewDecisions(blockingCount: 1, suggestionsCount: 2, totalCount: 3)
        )

        // Legacy snapshot omitting both decisions and human_input still counts Blocking matters + Suggestions.
        let legacyProposalsSnap: HQWorkspaceSnapshot = try decodeProposalJSON(snapshotWithProposalsJSON())
        XCTAssertEqual(
            HQOverviewModel.decisions(in: legacyProposalsSnap),
            HQOverviewDecisions(blockingCount: 1, suggestionsCount: 2, totalCount: 3)
        )
    }

    func testSUH004_ActOnProposalRefreshesCachedCalibrationAndToolbarRefreshTargetsCalibration() async throws {
        let snap: HQWorkspaceSnapshot = try decodeProposalJSON(snapshotWithProposalsJSON())
        let calInitial = HQCalibrationSnapshot(
            windowDays: 30,
            tally: HQCalibrationTally(sinceSec: 1_700_000_000, given: 4, taken: 2, declined: 1, moot: 0, open: 1, omissions: 0),
            categories: [],
            recentFeedback: [],
            expiredStale: 0
        )
        let calUpdated = HQCalibrationSnapshot(
            windowDays: 30,
            tally: HQCalibrationTally(sinceSec: 1_700_000_000, given: 4, taken: 3, declined: 1, moot: 0, open: 0, omissions: 0),
            categories: [],
            recentFeedback: [],
            expiredStale: 0
        )
        var capturedKB: [(String, String)] = []
        let captureLock = NSLock()
        let fake = ProposalFakeClient(snapshot: snap, calibration: calInitial)
        let resources = HQResourceStore(
            read: { _ in nil },
            captureKBCLI: { topic, lesson in
                captureLock.withLock { capturedKB.append((topic, lesson)) }
                return nil
            }
        )
        let store = HQWorkspaceStore(client: fake, resources: resources)
        store.refresh()
        try await HQChoiceTestSupport.waitUntil { !store.loading }

        await store.loadCalibration()
        XCTAssertEqual(store.calibration?.tally.taken, 2)
        XCTAssertEqual(fake.calibrationFetchCount, 1)

        // Acting on a proposal while calibration is cached triggers a background refresh without nil-ing calibration.
        fake.setCalibration(calUpdated)
        await store.actOnProposal(id: "prop-l2", action: "approve", reason: nil)
        XCTAssertNotNil(store.calibration, "Cached calibration must not be cleared during background refresh")
        try await HQChoiceTestSupport.waitUntil {
            fake.calibrationFetchCount >= 2 && store.calibration?.tally.taken == 3
        }
        XCTAssertEqual(store.calibration?.tally.taken, 3)

        // Toolbar refreshCurrent() reloads calibration when on Knowledge -> HQ Calibration subtab.
        store.select(.resource(.knowledge))
        store.resources.knowledgeNavigation.sectionTab = .calibration
        let beforeToolbarRefresh = fake.calibrationFetchCount
        store.refreshCurrent()
        try await HQChoiceTestSupport.waitUntil { fake.calibrationFetchCount > beforeToolbarRefresh }

        // Validation error sets calibrationError; subsequent valid capture clears it and tracks multiple feedback IDs.
        let validationErr = await store.captureFeedbackToKB(topic: "   ", lesson: "lesson", feedbackID: "fb-invalid")
        XCTAssertNotNil(validationErr)
        XCTAssertEqual(store.calibrationError, validationErr)

        let err1 = await store.captureFeedbackToKB(topic: "corrections", lesson: "First rule", feedbackID: "fb-1")
        let err2 = await store.captureFeedbackToKB(topic: "best-practices", lesson: "Second rule", feedbackID: "fb-2")
        XCTAssertNil(err1)
        XCTAssertNil(err2)
        XCTAssertNil(store.calibrationError)
        XCTAssertEqual(store.calibrationSavedFeedbackIDs, Set(["fb-1", "fb-2"]))
        store.stop()
    }

    func testSUH004_SidebarKnowledgeClickResetsCalibrationTabAndCalibrationCopyPolish() async throws {
        NativeUIProbe.prepareAccessibility()
        let snap: HQWorkspaceSnapshot = try decodeProposalJSON(snapshotWithProposalsJSON())
        let fake = ProposalFakeClient(snapshot: snap)
        let store = HQWorkspaceStore(client: fake, resources: HQResourceStore(read: { _ in nil }))
        store.refresh()
        try await HQChoiceTestSupport.waitUntil { !store.loading }

        // Put Knowledge navigation on Calibration subtab, then click Knowledge in the sidebar.
        store.resources.knowledgeNavigation.sectionTab = .calibration
        store.select(.resource(.knowledge))
        let host = NSHostingView(rootView: HQWorkspaceSidebar(l10n: .shared, store: store))
        let window = NSWindow(
            contentRect: NSRect(x: 100, y: 100, width: 280, height: 680),
            styleMask: [.titled], backing: .buffered, defer: false
        )
        window.isReleasedWhenClosed = false
        window.contentView = host
        window.orderFront(nil)
        defer { window.close(); store.stop() }

        try await Task.sleep(nanoseconds: 100_000_000)
        host.layoutSubtreeIfNeeded()
        let kbRow = try XCTUnwrap(NativeUIProbe.find("hq-sidebar-resource-knowledge", in: host))
        XCTAssertTrue(kbRow.accessibilityPerformPress())
        XCTAssertEqual(store.selection, .resource(.knowledge))
        XCTAssertEqual(
            store.resources.knowledgeNavigation.sectionTab,
            .knowledge,
            "Clicking Knowledge in the sidebar must reset sticky Calibration subtab back to Knowledge"
        )

        // Pluralization helper in EN and ZH.
        let prevLang = L10n.shared.mode
        defer { L10n.shared.mode = prevLang }
        L10n.shared.mode = .en
        XCTAssertEqual(HQCalibrationView.omissionCountText(1, l10n: .shared), "· 1 omission")
        XCTAssertEqual(HQCalibrationView.omissionCountText(3, l10n: .shared), "· 3 omissions")
        L10n.shared.mode = .zh
        XCTAssertEqual(HQCalibrationView.omissionCountText(2, l10n: .shared), "· 漏报 2")

        // Board decision copy text omits #0 prefix when unnumbered.
        XCTAssertEqual(HQBoardView.decisionCopyText(number: 0, headline: "Ship fix"), "Ship fix")
        XCTAssertEqual(HQBoardView.decisionCopyText(number: 4, headline: "Ship fix"), "#4 Ship fix")
    }

    func testSUH004_HiddenProposalNoteIsNotSubmittedOnAction() async throws {
        NativeUIProbe.prepareAccessibility()
        let snap: HQWorkspaceSnapshot = try decodeProposalJSON(snapshotWithProposalsJSON())
        let fake = ProposalFakeClient(snapshot: snap)
        let store = HQWorkspaceStore(client: fake, resources: HQResourceStore(read: { _ in nil }))
        store.refresh()
        try await HQChoiceTestSupport.waitUntil { !store.loading }

        let host = NSHostingView(
            rootView: HQWorkspaceOverview(l10n: .shared, store: store)
                .font(HQTypography.body)
        )
        let window = NSWindow(
            contentRect: NSRect(x: 100, y: 100, width: 820, height: 860),
            styleMask: [.titled], backing: .buffered, defer: false
        )
        window.isReleasedWhenClosed = false
        window.contentView = host
        window.orderFront(nil)
        defer { window.close(); store.stop() }

        try await Task.sleep(nanoseconds: 120_000_000)
        host.layoutSubtreeIfNeeded()

        // Reveal the note field, enter text, then hide it again before dismissing.
        let toggle = try XCTUnwrap(NativeUIProbe.find("hq-proposal-note-toggle-prop-l2", in: host))
        XCTAssertTrue(toggle.accessibilityPerformPress())
        try await Task.sleep(nanoseconds: 80_000_000)
        host.layoutSubtreeIfNeeded()

        let textFields = NativeUIProbe.views(NSTextField.self, in: host).filter { $0.isEditable }
        let noteField = try XCTUnwrap(textFields.first, "Proposal note text field should mount when toggled open")
        noteField.stringValue = "Secret note that was hidden"
        NotificationCenter.default.post(name: NSControl.textDidChangeNotification, object: noteField)
        try await Task.sleep(nanoseconds: 50_000_000)

        // Hide the note field again.
        XCTAssertTrue(toggle.accessibilityPerformPress())
        try await Task.sleep(nanoseconds: 80_000_000)
        host.layoutSubtreeIfNeeded()

        // Dismiss proposal and assert the hidden note was NOT attached.
        let dismiss = try XCTUnwrap(NativeUIProbe.find("hq-proposal-dismiss-prop-l2", in: host))
        XCTAssertTrue(dismiss.accessibilityPerformPress())
        try await HQChoiceTestSupport.waitUntil { !fake.recorded.isEmpty }
        XCTAssertEqual(fake.recorded.first?.id, "prop-l2")
        XCTAssertEqual(fake.recorded.first?.action, "dismiss")
        XCTAssertNil(fake.recorded.first?.reason, "A hidden proposal note must never be submitted")
    }
}
