import AppKit
import SwiftUI
import XCTest
@testable import GtmuxBar

// MBP-001, MBP-002, MBP-003, MBP-004: Menu-bar main page summary alignment, calm HQ
// inline alert strip & clickable HQ acts, tiered environment health & concise footer,
// and targeted screenshot pane preselection.
@MainActor final class MenuMainPolishTests: XCTestCase {
    private func decodeAgent(_ json: String) throws -> Agent {
        try JSONDecoder().decode(Agent.self, from: Data(json.utf8))
    }

    // MBP-001
    func testSummaryTextAlignsWithVisibleSectionsInEnAndZh() throws {
        let original = L10n.shared.mode
        defer { L10n.shared.mode = original }

        let hq = try decodeAgent(#"{"pane_id":"%0","session":"hq","agent":"Codex","role":"supervisor","status":"idle"}"#)
        let errored = try decodeAgent(#"{"pane_id":"%3","session":"mp","agent":"Claude Code","status":"idle","error":true,"error_text":"limit"}"#)
        let work1 = try decodeAgent(#"{"pane_id":"%12","session":"gtmux","agent":"Antigravity","status":"working"}"#)
        let work2 = try decodeAgent(#"{"pane_id":"%7","session":"web","agent":"Antigravity","status":"working"}"#)
        let idle1 = try decodeAgent(#"{"pane_id":"%15","session":"s1","agent":"Antigravity","status":"idle"}"#)
        let idle2 = try decodeAgent(#"{"pane_id":"%8","session":"s2","agent":"Claude Code","status":"idle"}"#)
        let idle3 = try decodeAgent(#"{"pane_id":"%5","session":"s3","agent":"Claude Code","status":"idle"}"#)
        let ext1 = try decodeAgent(#"{"source":"native","current_client":"unconfirmed","session_id":"e1","can_read_conversation":true,"agent":"DeepSeek Harness","status":"idle","follow":{"hq":true,"notify":false,"knowledge":false,"revision":1}}"#)
        let ext2 = try decodeAgent(#"{"source":"native","current_client":"unconfirmed","session_id":"e2","can_read_conversation":true,"agent":"DeepSeek Harness","status":"idle","follow":{"hq":true,"notify":false,"knowledge":false,"revision":1}}"#)

        let store = AgentStore(readPoll: { _ in nil })
        store.setAgentsForTesting([hq, errored, work1, work2, idle1, idle2, idle3, ext1, ext2])
        let view = MenuView(store: store, l10n: .shared, onJump: { _ in }, onAction: { _ in })

        L10n.shared.mode = .zh
        XCTAssertEqual(view.summaryText, "1 出错 · 2 运行中 · 3 空闲 · 2 外部")

        L10n.shared.mode = .en
        XCTAssertEqual(view.summaryText, "1 errored · 2 working · 3 idle · 2 external")
    }

    // MBP-002
    func testHQCollapsedAlertStripBannerDoorsAndClickableActs() throws {
        let redReport = try JSONDecoder().decode(
            ResourceReport.self,
            from: Data(#"{"machine":{"tier":"red","disk_free_gb":12,"disk_use_pct":98,"mem_free_pct":44,"load_ratio":0.5,"ncpu":14},"orphans":[{"pid":123,"rss_mb":50,"cpu":0.1,"comm":"node"}]}"#.utf8))
        let greenReport = try JSONDecoder().decode(
            ResourceReport.self,
            from: Data(#"{"machine":{"tier":"","disk_free_gb":120,"disk_use_pct":40,"mem_free_pct":60,"load_ratio":0.2,"ncpu":14}}"#.utf8))

        let alert = MenuView.collapsedHQAlertRow(state: .resource, resource: redReport, zh: true)
        XCTAssertEqual(alert?.key, .machine)
        XCTAssertEqual(alert?.tone, .red)
        XCTAssertEqual(alert?.door, .machine)

        XCTAssertNil(MenuView.collapsedHQAlertRow(state: .normal, resource: redReport, zh: true))
        XCTAssertNil(MenuView.collapsedHQAlertRow(state: .resource, resource: greenReport, zh: true))

        XCTAssertTrue(MenuView.showsHQBannerDoors(expanded: false))
        XCTAssertFalse(MenuView.showsHQBannerDoors(expanded: true))

        let actsRow = HQReportRow(key: .did, label: "HQ 操作", value: "24 小时：任务分派 2", tone: .plain, door: nil, wraps: false)
        XCTAssertEqual(MenuView.hqRowDestination(for: actsRow), .activity)

        let machineRow = HQReportRow(key: .machine, label: "机器", value: "磁盘 98%", tone: .red, door: .machine, wraps: true)
        XCTAssertEqual(MenuView.hqRowDestination(for: machineRow), .resource(.machine))
    }

    // MBP-003
    func testEnvironmentHealthSeverityTiersAndConciseVersionLabel() {
        let original = L10n.shared.mode
        defer { L10n.shared.mode = original }

        let clean = EnvironmentReport(
            schema: 1, version: "1.0.220", checkedAt: 1_000,
            sections: [EnvironmentReport.Section(title: "gtmux", rows: [EnvironmentReport.Row(status: "ok", label: "CLI", value: "1.0.220", note: "")])],
            counts: ["ok": 1, "recommended": 0, "blocking": 0, "info": 0])
        let advisoryOnly = EnvironmentReport(
            schema: 1, version: "1.0.220", checkedAt: 1_000,
            sections: [EnvironmentReport.Section(title: "HQ", rows: [EnvironmentReport.Row(status: "recommended", label: "Board", value: "long", note: "")])],
            counts: ["ok": 50, "recommended": 5, "blocking": 0, "info": 8])
        let blocking = EnvironmentReport(
            schema: 1, version: "1.0.220", checkedAt: 1_000,
            sections: [EnvironmentReport.Section(title: "tmux", rows: [EnvironmentReport.Row(status: "blocking", label: "tmux", value: "missing", note: "")])],
            counts: ["ok": 10, "recommended": 2, "blocking": 1, "info": 0])

        XCTAssertEqual(MenuView.environmentDisplayMode(checking: false, failed: false, report: clean), .hidden)
        XCTAssertEqual(MenuView.environmentDisplayMode(checking: false, failed: false, report: advisoryOnly), .compactBadge(5))
        XCTAssertEqual(MenuView.environmentDisplayMode(checking: false, failed: false, report: blocking), .fullBanner)
        XCTAssertEqual(MenuView.environmentDisplayMode(checking: true, failed: false, report: clean), .fullBanner)
        XCTAssertEqual(MenuView.environmentDisplayMode(checking: false, failed: true, report: clean), .fullBanner)

        L10n.shared.mode = .zh
        XCTAssertEqual(MenuView.formatVersionLabel(version: "1.0.220", state: .idle, l10n: .shared), "v1.0.220")
        XCTAssertEqual(MenuView.formatVersionLabel(version: "1.0.220", state: .upToDate("1.0.220"), l10n: .shared), "v1.0.220 · 已是最新")

        L10n.shared.mode = .en
        XCTAssertEqual(MenuView.formatVersionLabel(version: "1.0.220", state: .idle, l10n: .shared), "v1.0.220")
        XCTAssertEqual(MenuView.formatVersionLabel(version: "1.0.220", state: .checking, l10n: .shared), "v1.0.220 · checking…")
    }

    // MBP-004
    func testScreenshotResolveTargetPrefersExplicitPaneThenFallsBack() throws {
        let a1 = try decodeAgent(#"{"pane_id":"%1","session":"api","agent":"Codex","status":"working"}"#)
        let a2 = try decodeAgent(#"{"pane_id":"%2","session":"web","agent":"Claude Code","status":"idle"}"#)
        let candidates = [a1, a2]
        let viewed: [String: Int64] = ["%1": 100, "%2": 500]

        let preferred = ScreenshotController.resolveTargetPane(
            preferredPaneID: "%1", candidates: candidates, viewedAt: viewed, last: ScreenshotTarget(paneID: "%2", session: "web"))
        XCTAssertEqual(preferred?.paneID, "%1")

        let fallbackMissing = ScreenshotController.resolveTargetPane(
            preferredPaneID: "%99", candidates: candidates, viewedAt: viewed, last: ScreenshotTarget(paneID: "%2", session: "web"))
        XCTAssertEqual(fallbackMissing?.paneID, "%2")

        let fallbackNil = ScreenshotController.resolveTargetPane(
            preferredPaneID: nil, candidates: candidates, viewedAt: viewed, last: nil)
        XCTAssertEqual(fallbackNil?.paneID, "%2")
    }
}
