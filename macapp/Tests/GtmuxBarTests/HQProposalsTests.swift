import AppKit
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
    var failActionError: Error?
    var gate: DispatchSemaphore?
    var entered: DispatchSemaphore?

    init(snapshot: HQWorkspaceSnapshot) {
        self._snapshot = snapshot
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
                    gate.wait()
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
        var captured: [[String]] = []
        let client = HQWorkspaceClient(execute: { args, _ in
            captured.append(args)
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
}
