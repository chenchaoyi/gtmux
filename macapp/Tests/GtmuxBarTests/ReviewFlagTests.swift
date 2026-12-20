import AppKit
import SwiftUI
import XCTest
@testable import GtmuxBar

final class ReviewFlagTests: XCTestCase {
    func testAgentDecodingReviewFlagFieldsAndBackwardCompatibility() throws {
        let json = """
        [
          {
            "pane_id": "%1",
            "session": "api",
            "agent": "Claude Code",
            "status": "idle",
            "task": "finish review",
            "needs_review": true,
            "review_source": "manual",
            "review_at": 1700001234
          },
          {
            "pane_id": "%2",
            "session": "web",
            "agent": "Codex",
            "status": "idle",
            "task": "legacy payload"
          }
        ]
        """
        let decoded = try JSONDecoder().decode([Agent].self, from: Data(json.utf8))
        XCTAssertEqual(decoded.count, 2)
        XCTAssertTrue(decoded[0].needsReview)
        XCTAssertEqual(decoded[0].reviewSource, "manual")
        XCTAssertEqual(decoded[0].reviewAt, 1700001234)
        XCTAssertFalse(decoded[1].needsReview)
        XCTAssertNil(decoded[1].reviewSource)
        XCTAssertNil(decoded[1].reviewAt)
    }

    func testRadarSectionsPlaceNeedsReviewBetweenWaitingAndWorkingWithoutDuplicates() {
        var wait = Agent(paneID: "%1", session: "wait", agent: "Claude Code", status: "waiting", task: "approve")
        wait.needsReview = true
        wait.reviewSource = "manual"
        wait.reviewAt = 500

        var work = Agent(paneID: "%2", session: "work", agent: "Codex", status: "working", task: "building")
        work.needsReview = true
        work.reviewSource = "manual"
        work.reviewAt = 400

        var revOld = Agent(paneID: "%3", session: "old", agent: "Claude Code", status: "idle", task: "older review")
        revOld.needsReview = true
        revOld.reviewSource = "auto"
        revOld.reviewAt = 100

        var revNew = Agent(paneID: "%4", session: "new", agent: "Codex", status: "idle", task: "newer review")
        revNew.needsReview = true
        revNew.reviewSource = "manual"
        revNew.reviewAt = 300

        let plainIdle = Agent(paneID: "%5", session: "plain", agent: "Gemini", status: "idle", task: "already read")

        // Pure execution-state sections: Waiting -> Working -> Idle (no separate Needs review section).
        let secs = AgentStore.groupRadarSections([wait, work, revOld, revNew, plainIdle])
        XCTAssertEqual(secs.count, 3)

        XCTAssertEqual(secs[0].status, .waiting)
        XCTAssertEqual(secs[0].agents.map(\.paneID), ["%1"])

        XCTAssertEqual(secs[1].status, .working)
        XCTAssertEqual(secs[1].agents.map(\.paneID), ["%2"])

        // Unread idle panes float to the top of Idle sorted by reviewAt desc, followed by read idle panes.
        XCTAssertEqual(secs[2].status, .idle)
        XCTAssertTrue(secs[2].hasUnread)
        XCTAssertEqual(secs[2].agents.map(\.paneID), ["%4", "%3", "%5"])

        // Total panes across sections equals unique input panes (no duplicates).
        let allIDs = secs.flatMap { $0.agents.map(\.paneID) }
        XCTAssertEqual(Set(allIDs).count, allIDs.count)
    }

    func testNeedsReviewSectionDisappearsWhenEmpty() {
        let idle = Agent(paneID: "%5", session: "plain", agent: "Gemini", status: "idle", task: "done")
        let secs = AgentStore.groupRadarSections([idle])
        XCTAssertEqual(secs.count, 1)
        XCTAssertFalse(secs[0].hasUnread)
        XCTAssertEqual(secs[0].status, .idle)
    }

    func testReviewFlagRequestConstructionLocalAndRemote() throws {
        let ep = (baseURL: URL(string: "http://127.0.0.1:7777")!, token: "tok123")

        let localReq = try XCTUnwrap(ReviewFlagClient.request(pane: "%9", action: .autoClear, endpoint: ep))
        XCTAssertEqual(localReq.httpMethod, "POST")
        XCTAssertEqual(localReq.url?.path, "/api/review-flag")
        XCTAssertEqual(localReq.value(forHTTPHeaderField: "Authorization"), "Bearer tok123")
        let localBody = try XCTUnwrap(JSONSerialization.jsonObject(with: XCTUnwrap(localReq.httpBody)) as? [String: String])
        XCTAssertEqual(localBody["pane"], "%9")
        XCTAssertEqual(localBody["action"], "auto_clear")

        let remoteReq = try XCTUnwrap(ReviewFlagClient.request(pane: nil, action: .clearAll, remoteID: "srv-1", endpoint: ep))
        XCTAssertEqual(remoteReq.url?.path, "/api/remote/srv-1/api/review-flag")
        let remoteBody = try XCTUnwrap(JSONSerialization.jsonObject(with: XCTUnwrap(remoteReq.httpBody)) as? [String: String])
        XCTAssertNil(remoteBody["pane"])
        XCTAssertEqual(remoteBody["action"], "clear_all")
    }

    // SAM-004
    @MainActor func testSAM004_MenuViewKeyboardClampingSortDeterminismAndScreenBudgets() async throws {
        // 1. MenuView selection clamping & search right-arrow guard.
        XCTAssertEqual(MenuView.clampedSelection(5, rowCount: 2), 1)
        XCTAssertEqual(MenuView.clampedSelection(3, rowCount: 0), 0)
        XCTAssertEqual(MenuView.clampedSelection(-2, rowCount: 4), 0)

        let waitingRow = Agent(paneID: "%1", session: "api", agent: "Codex", status: "waiting", task: "approve")
        XCTAssertFalse(
            MenuView.canExpandWaiting(searchActive: true, selected: 0, rows: [waitingRow]),
            "Pressing Right Arrow while search is active must never hijack cursor movement"
        )
        XCTAssertTrue(MenuView.canExpandWaiting(searchActive: false, selected: 0, rows: [waitingRow]))

        // 2. Deterministic tie-breakers on equal reviewAt / since / primary + unread-first remote idle sorting.
        var revA = Agent(paneID: "%1", session: "s", agent: "Codex", status: "idle", task: "same", since: 100, needsReview: true, reviewAt: 500)
        var revB = Agent(paneID: "%2", session: "s", agent: "Codex", status: "idle", task: "same", since: 100, needsReview: true, reviewAt: 500)
        let idleA = Agent(paneID: "%3", session: "s", agent: "Codex", status: "idle", task: "same", since: 100)
        let idleB = Agent(paneID: "%4", session: "s", agent: "Codex", status: "idle", task: "same", since: 100)
        let workA = Agent(paneID: "%5", session: "s", agent: "Codex", status: "working", task: "same")
        let workB = Agent(paneID: "%6", session: "s", agent: "Codex", status: "working", task: "same")
        revA.reviewSource = "auto"
        revB.reviewSource = "manual"

        let forward = AgentStore.groupRadarSections([workB, idleB, revB, workA, idleA, revA])
        let reverse = AgentStore.groupRadarSections([revA, idleA, workA, revB, idleB, workB])
        XCTAssertEqual(forward.map { $0.agents.map(\.paneID) }, reverse.map { $0.agents.map(\.paneID) })
        XCTAssertEqual(forward[0].agents.map(\.paneID), ["%5", "%6"])
        XCTAssertEqual(forward[1].agents.map(\.paneID), ["%1", "%2", "%3", "%4"])

        let waitingRemote = Agent(paneID: "%0", session: "s", agent: "Codex", status: "waiting", task: "ask")
        let rSorted1 = RemoteServersStore.sortAgents([idleB, revB, workB, waitingRemote, idleA, revA, workA])
        let rSorted2 = RemoteServersStore.sortAgents([workA, revA, idleA, waitingRemote, workB, revB, idleB])
        XCTAssertEqual(rSorted1.map(\.paneID), ["%0", "%5", "%6", "%1", "%2", "%3", "%4"])
        XCTAssertEqual(rSorted2.map(\.paneID), ["%0", "%5", "%6", "%1", "%2", "%3", "%4"])

        // 3. Light-mode WCAG contrast for MenuView "Clear all" ink (#0E7490 vs light background >= 4.5:1).
        func relativeLuminance(_ color: Color) -> Double {
            let ns = NSColor(color).usingColorSpace(.sRGB)!
            func lin(_ c: CGFloat) -> Double {
                let v = Double(c)
                return v <= 0.03928 ? v / 12.92 : pow((v + 0.055) / 1.055, 2.4)
            }
            return 0.2126 * lin(ns.redComponent) + 0.7152 * lin(ns.greenComponent) + 0.0722 * lin(ns.blueComponent)
        }
        func contrastRatio(_ a: Color, _ b: Color) -> Double {
            let l1 = relativeLuminance(a), l2 = relativeLuminance(b)
            return (max(l1, l2) + 0.05) / (min(l1, l2) + 0.05)
        }
        let lightInk = MenuView.clearAllReviewInk(for: .light)
        let darkInk = MenuView.clearAllReviewInk(for: .dark)
        XCTAssertGreaterThanOrEqual(contrastRatio(lightInk, Color(hex: 0xFCFCFD)), 4.5, "Light-mode Clear all ink must pass WCAG AA")
        XCTAssertGreaterThanOrEqual(contrastRatio(darkInk, Color(hex: 0x1C1C1F)), 4.5, "Dark-mode Clear all ink must pass WCAG AA")

        // 4. Screen budgets: PanelSize.targetVisibleHeight, RestoreSection maxHeight 180 ScrollView, and 13" Pairing bounds.
        let panel = PanelSize()
        panel.targetVisibleHeight = 710
        XCTAssertEqual(panel.effectiveVisibleHeight, 710)
        XCTAssertLessThanOrEqual(
            180 + PanelMetrics.listMax(visible: panel.effectiveVisibleHeight, chrome: 180),
            PanelMetrics.budget(visible: 710)
        )

        var manySessions: [RestorePlanSession] = []
        for idx in 0..<24 {
            manySessions.append(RestorePlanSession(
                name: "sess-\(idx)",
                windows: 2,
                panes: 3,
                agents: [RestorePlanAgent(agent: "Codex", loc: "sess-\(idx):0.0", cwd: "/tmp", sessionId: "id-\(idx)", goal: "Work \(idx)", alive: true)],
                state: "missing"
            ))
        }
        let planData = try JSONEncoder().encode(RestorePlan(savePath: "/tmp/save", sessions: manySessions))
        let restoreStore = AgentStore(readPoll: { _ in planData })
        restoreStore.setAgentsForTesting([Agent(paneID: "%1", session: "live", agent: "Codex", status: "idle")])
        restoreStore.refreshRestorePlan()
        for _ in 0..<50 where restoreStore.restorePlan == nil { try await Task.sleep(nanoseconds: 10_000_000) }

        NativeUIProbe.prepareAccessibility()
        let restoreHost = NSHostingView(
            rootView: RestoreSection(store: restoreStore, l10n: .shared, onRestore: {})
                .frame(width: 420)
                .fixedSize(horizontal: false, vertical: true)
        )
        let restoreWin = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 420, height: 300), styleMask: [.titled], backing: .buffered, defer: false)
        restoreWin.isReleasedWhenClosed = false
        restoreWin.contentView = restoreHost
        restoreWin.orderBack(nil)
        defer { restoreWin.close() }
        restoreHost.layoutSubtreeIfNeeded()
        try await Task.sleep(nanoseconds: 80_000_000)
        XCTAssertTrue(try XCTUnwrap(NativeUIProbe.find("restore-expand", in: restoreHost)).accessibilityPerformPress())
        try await Task.sleep(nanoseconds: 100_000_000)
        restoreHost.layoutSubtreeIfNeeded()
        XCTAssertFalse(NativeUIProbe.views(NSScrollView.self, in: restoreHost).isEmpty, "Expanded RestoreSection must wrap plan list in a ScrollView")
        // Header row (~38pt) + ScrollView (<= 180pt) + Divider (~1pt) stays compact and bounded well under 240pt.
        XCTAssertLessThanOrEqual(restoreHost.fittingSize.height, 240)

        let compact13Visible = CGRect(x: 0, y: 50, width: 1280, height: 700)
        let pairInitial = PairingLayout.initialContentSize(visibleFrame: compact13Visible, titleBarHeight: 28)
        let pairMin = PairingLayout.contentMinSize(visibleFrame: compact13Visible, titleBarHeight: 28)
        let pairMax = PairingLayout.contentMaxSize(visibleFrame: compact13Visible, titleBarHeight: 28)
        XCTAssertLessThanOrEqual(pairInitial.height + 28, compact13Visible.height, "Pairing window must never clip on a 13-inch display")
        XCTAssertLessThanOrEqual(pairMin.height, pairInitial.height)
        XCTAssertGreaterThanOrEqual(pairMax.height, pairInitial.height)

        let pairHost = NSHostingView(rootView: PairingView(l10n: .shared).frame(width: 600, height: 500))
        let pairWin = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 600, height: 500), styleMask: [.titled, .resizable], backing: .buffered, defer: false)
        pairWin.isReleasedWhenClosed = false
        pairWin.contentView = pairHost
        pairWin.orderBack(nil)
        defer { pairWin.close() }
        pairHost.layoutSubtreeIfNeeded()
        try await Task.sleep(nanoseconds: 50_000_000)
        pairHost.layoutSubtreeIfNeeded()
        XCTAssertFalse(NativeUIProbe.views(NSScrollView.self, in: pairHost).isEmpty, "PairingView must wrap content in a ScrollView")
    }
}
