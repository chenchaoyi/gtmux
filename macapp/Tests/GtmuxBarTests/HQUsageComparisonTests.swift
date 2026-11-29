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
}
