import AppKit
import SwiftUI
import XCTest
@testable import GtmuxBar

final class HQUsageComparisonTests: XCTestCase {
    private func multiAgentReport(nowUnix: Int64) throws -> HQUsageReport {
        let json = """
        {
          "sources": [
            {"agent": "claude", "name": "Claude Code", "installed": true, "tokens": true, "account": "quota"},
            {"agent": "codex", "name": "Codex", "installed": true, "tokens": true, "account": "quota"},
            {"agent": "agy", "name": "Antigravity", "installed": true, "tokens": true, "account": "unsupported"}
          ],
          "limits": {
            "windows": [
              {"agent": "claude", "agent_name": "Claude Code", "label": "claude week (all models)", "kind": "week-all", "pct_used": 48, "reset_unix": \(nowUnix + 4 * 86400), "plan_type": "max"},
              {"agent": "codex", "agent_name": "Codex", "label": "codex week", "kind": "week", "pct_used": 8, "reset_unix": \(nowUnix + 6 * 86400), "plan_type": "pro"}
            ]
          },
          "sessions": [
            {"pane_id": "%20", "loc": "gtmux:0.0", "agent": "Antigravity", "agent_key": "agy", "tok": 1200000, "rate": 2400, "ctx": 0.42},
            {"pane_id": "%14", "loc": "hq:0.0", "agent": "Codex", "agent_key": "codex", "tok": 350000, "rate": 500, "ctx": 0.68}
          ],
          "history": {
            "today_out": 1000000,
            "week_out": 3800000,
            "today_in": 9500000,
            "week_in": 33500000,
            "days": [
              {"date": "2026-11-28", "out": 2800000, "in": 24000000, "by_agent": {"codex": {"out": 2000000, "in": 18000000}, "agy": {"out": 800000, "in": 6000000}}},
              {"date": "2026-11-29", "out": 1000000, "in": 9500000, "by_agent": {"codex": {"out": 250000, "in": 2500000}, "agy": {"out": 750000, "in": 7000000}}}
            ],
            "by_agent": [
              {"agent_key": "codex", "agent_name": "Codex", "today_out": 250000, "week_out": 2250000, "today_in": 2500000, "week_in": 20500000},
              {"agent_key": "agy", "agent_name": "Antigravity", "today_out": 750000, "week_out": 1550000, "today_in": 7000000, "week_in": 13000000}
            ],
            "activity": {
              "since": "2026-11-28",
              "all_out": 3800000,
              "peak_out": 2800000,
              "peak_date": "2026-11-28",
              "streak": 2,
              "best_streak": 2,
              "active_days": 2,
              "days_known": 2,
              "series": [
                {"date": "2026-11-28", "out": 2800000, "by_agent": {"codex": 2000000, "agy": 800000}},
                {"date": "2026-11-29", "out": 1000000, "by_agent": {"codex": 250000, "agy": 750000}}
              ]
            }
          }
        }
        """
        return try JSONDecoder().decode(HQUsageReport.self, from: Data(json.utf8))
    }

    // USG-CMP-004: Verify macOS agent discovery, report scoping, context capacity cards,
    // window pace, and deterministic comparative insights.
    func testUSGCMP004_AgentScopeAndComparativeInsights() throws {
        let now = Date(timeIntervalSince1970: 1_795_912_000)
        let report = try multiAgentReport(nowUnix: Int64(now.timeIntervalSince1970))

        let choices = hqDiscoverUsageAgents(report)
        XCTAssertEqual(choices.count, 3)

        let ctxCards = hqContextCapacityCards(report, zh: true)
        XCTAssertEqual(ctxCards.map(\.agent), ["agy"])
        XCTAssertEqual(ctxCards.first?.peakCtxPct, 42)

        let comp = try XCTUnwrap(hqBuildAgentComparison(report, zh: true, now: now))
        XCTAssertEqual(comp.rows.count, 3)
        XCTAssertEqual(comp.rows[0].agent, "codex")
        XCTAssertEqual(comp.rows[0].share7dPct, 59)
        XCTAssertTrue(comp.insights.contains { $0.contains("主力切换") })
        XCTAssertTrue(comp.insights.contains { $0.contains("额度余量对比") })

        let scoped = hqFilterUsageReport(report, allowed: ["agy"], now: now)
        XCTAssertEqual(scoped.sessions?.map(\.agentKey), ["agy"])
        XCTAssertEqual(scoped.limits?.windows?.count, 0)
        XCTAssertEqual(scoped.history?.weekOut, 1_550_000)
        XCTAssertEqual(scoped.history?.activity?.allOut, 1_550_000)
    }

    // AGY-LMT-002: Verify Antigravity session-model 5h window title, 5h pace span, and
    // weekly-preferred comparison headroom on macOS.
    func testAGYLMT002_AntigravitySessionModelPaceAndTitle() throws {
        let now = Date(timeIntervalSince1970: 1_795_912_000)
        let nowUnix = Int64(now.timeIntervalSince1970)
        let json = """
        {
          "sources": [
            {"agent": "agy", "name": "Antigravity", "installed": true, "tokens": true, "account": "quota"}
          ],
          "limits": {
            "windows": [
              {"agent": "agy", "agent_name": "Antigravity", "label": "agy 5h (Gemini)", "kind": "session-model", "model": "Gemini", "pct_used": 85, "reset_unix": \(nowUnix + 2 * 3600 + 30 * 60)},
              {"agent": "agy", "agent_name": "Antigravity", "label": "agy week (Gemini)", "kind": "week-model", "model": "Gemini", "pct_used": 70, "reset_unix": \(nowUnix + 4 * 86400)},
              {"agent": "agy", "agent_name": "Antigravity", "label": "agy 5h (Claude & GPT)", "kind": "session-model", "model": "Claude & GPT", "pct_used": 0}
            ]
          }
        }
        """
        let report = try JSONDecoder().decode(HQUsageReport.self, from: Data(json.utf8))
        let wins = try XCTUnwrap(report.limits?.windows)

        XCTAssertEqual(hqWindowTitle(wins[0], zh: false), "5h (Gemini)")
        XCTAssertEqual(hqWindowTitle(wins[0], zh: true), "5 小时（Gemini）")
        XCTAssertEqual(hqWindowTitle(wins[2], zh: true), "5 小时（Claude & GPT）")

        let pace = hqWindowPace(wins[0], zh: false, now: now)
        XCTAssertEqual(pace.elapsedPct, 50)
        XCTAssertTrue(pace.aheadOfPace)

        let unstartedPace = hqWindowPace(wins[2], zh: true, now: now)
        XCTAssertNil(unstartedPace.elapsedPct)
        XCTAssertEqual(unstartedPace.leftPct, 100)

        XCTAssertTrue(hqContextCapacityCards(report, zh: true).isEmpty)
        let comp = try XCTUnwrap(hqBuildAgentComparison(report, zh: true, now: now))
        XCTAssertEqual(comp.rows.first?.tightestQuotaPct, 70)
        XCTAssertEqual(comp.rows.first?.tightestQuotaLeftPct, 30)
    }

    // USG-POL-003: Verify concise window pace copy (no elapsed-window filler) and
    // streamlined macOS Usage views with agent logos and bounded failure banner render cleanly.
    @MainActor func testUSGPOL003_StreamlinedPaceAndUsageViewRendering() throws {
        let now = Date(timeIntervalSince1970: 1_795_912_000)
        let report = try multiAgentReport(nowUnix: Int64(now.timeIntervalSince1970))
        let wins = try XCTUnwrap(report.limits?.windows)

        let claudePaceEn = hqWindowPace(wins[0], zh: false, now: now)
        let claudePaceZh = hqWindowPace(wins[0], zh: true, now: now)
        XCTAssertEqual(claudePaceEn.elapsedPct, 43)
        XCTAssertEqual(claudePaceEn.label, "On pace")
        XCTAssertEqual(claudePaceZh.label, "节奏均衡")
        XCTAssertFalse(claudePaceEn.label.contains("of window elapsed"))
        XCTAssertFalse(claudePaceZh.label.contains("周期已过"))

        let codexPaceEn = hqWindowPace(wins[1], zh: false, now: now)
        let codexPaceZh = hqWindowPace(wins[1], zh: true, now: now)
        XCTAssertEqual(codexPaceEn.label, "On pace")
        XCTAssertEqual(codexPaceZh.label, "节奏均衡")

        let savedLang = L10n.shared.mode
        defer { L10n.shared.mode = savedLang }
        let store = HQResourceStore(readResult: { _ in .failed(status: -2, stderr: "timeout") })
        let nav = HQUsageNavigation(defaults: UserDefaults(suiteName: "gtmux.test.usgpol003") ?? .standard)
        nav.pickerOpen = true

        for lang in [LangMode.en, .zh] {
            L10n.shared.mode = lang
            for scheme in [ColorScheme.light, .dark] {
                let accountsView = HQUsageAccounts(l10n: .shared, report: report)
                    .frame(width: 720)
                    .environment(\.colorScheme, scheme)
                let accountsImg = ImageRenderer(content: accountsView).nsImage
                XCTAssertNotNil(accountsImg)

                let bannerView = HQPageFailureBanner(
                    message: HQPageFailure.timeout.message(l10n: .shared, hasCachedData: true),
                    retryLabel: L10n.shared.tr("Retry", "重试"),
                    onRetry: {}
                )
                .frame(width: 1100)
                .environment(\.colorScheme, scheme)
                XCTAssertNotNil(ImageRenderer(content: bannerView).nsImage)

                let usageView = HQUsageView(l10n: .shared, store: store, navigation: nav)
                    .frame(width: 720, height: 600)
                    .environment(\.colorScheme, scheme)
                XCTAssertNotNil(ImageRenderer(content: usageView).nsImage)
            }
        }
    }
}
