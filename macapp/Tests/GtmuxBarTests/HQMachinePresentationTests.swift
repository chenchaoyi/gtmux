import XCTest

@testable import GtmuxBar

final class HQMachinePresentationTests: XCTestCase {
    private func decodeMachine(_ json: String) throws -> ResourceReport.Machine {
        try JSONDecoder().decode(ResourceReport.Machine.self, from: Data(json.utf8))
    }

    func testHMQ001LocaleIndependentWarnKeyAndMultiConditionSummary() throws {
        // Exact screenshot scenario: localized Chinese disk warn alongside memory warn.
        let m = try decodeMachine(
            """
            {
              "tier": "amber",
              "disk_free_gb": 18,
              "disk_use_pct": 96,
              "mem_free_pct": 39,
              "mem_tier": "warn",
              "load_ratio": 0.75,
              "ncpu": 14,
              "warn": "磁盘快满了，剩 18GB",
              "warn_key": "disk-low"
            }
            """)

        let zhCards = HQMachinePresentation.cards(for: m, zh: true)
        let memCard = try XCTUnwrap(zhCards.first { $0.kind == .memory })
        let diskCard = try XCTUnwrap(zhCards.first { $0.kind == .disk })
        let loadCard = try XCTUnwrap(zhCards.first { $0.kind == .load })

        XCTAssertEqual(memCard.tone, .amber)
        XCTAssertEqual(diskCard.tone, .amber, "disk-low warn_key must highlight amber even with Chinese warn text")
        XCTAssertEqual(loadCard.tone, .plain)

        let zhSummary = HQMachinePresentation.summary(for: m, zh: true)
        XCTAssertEqual(zhSummary.tone, .amber)
        XCTAssertTrue(zhSummary.text.contains("磁盘偏低"), "got: \(zhSummary.text)")
        XCTAssertTrue(zhSummary.text.contains("内存警戒"), "concurrent memory warn must not be hidden: \(zhSummary.text)")

        let enSummary = HQMachinePresentation.summary(for: m, zh: false)
        XCTAssertEqual(enSummary.tone, .amber)
        XCTAssertTrue(enSummary.text.contains("disk low"), "got: \(enSummary.text)")
        XCTAssertTrue(enSummary.text.contains("memory warn"), "got: \(enSummary.text)")

        // Critical disk + critical load must surface red tones.
        let critical = try decodeMachine(
            """
            {
              "tier": "red",
              "disk_free_gb": 2,
              "disk_use_pct": 99,
              "mem_free_pct": 8,
              "mem_tier": "critical",
              "load_ratio": 2.4,
              "ncpu": 8,
              "warn": "磁盘告急 · 剩 2GB",
              "warn_key": "disk-critical"
            }
            """)
        let critCards = HQMachinePresentation.cards(for: critical, zh: true)
        XCTAssertEqual(critCards.first { $0.kind == .disk }?.tone, .red)
        XCTAssertEqual(critCards.first { $0.kind == .memory }?.tone, .red)
        XCTAssertEqual(HQMachinePresentation.summary(for: critical, zh: true).tone, .red)
    }

    func testHMQ002LoadAndBatteryCardTypographyAndFillBounds() throws {
        let discharging = try decodeMachine(
            """
            {
              "mem_free_pct": 52,
              "mem_tier": "normal",
              "disk_free_gb": 80,
              "disk_use_pct": 60,
              "load_ratio": 0.75,
              "ncpu": 14,
              "battery": {
                "present": true,
                "percent": 97,
                "on_ac": false,
                "state": "discharging",
                "time_left": "10:21"
              }
            }
            """)

        let zhCards = HQMachinePresentation.cards(for: discharging, zh: true)
        let loadZh = try XCTUnwrap(zhCards.first { $0.kind == .load })
        XCTAssertEqual(loadZh.title, "负载 75%")
        XCTAssertEqual(loadZh.subtitle, "14 核 · 均载 10.5")
        XCTAssertNotEqual(loadZh.subtitle, "核")

        let battZh = try XCTUnwrap(zhCards.first { $0.kind == .battery })
        XCTAssertEqual(battZh.title, "电量 97%")
        XCTAssertEqual(battZh.subtitle, "电池 · 剩余 10:21")
        XCTAssertEqual(battZh.tone, .plain)

        let enCards = HQMachinePresentation.cards(for: discharging, zh: false)
        let loadEn = try XCTUnwrap(enCards.first { $0.kind == .load })
        XCTAssertEqual(loadEn.title, "Load 75%")
        XCTAssertEqual(loadEn.subtitle, "14 cores · avg 10.5")
        let battEn = try XCTUnwrap(enCards.first { $0.kind == .battery })
        XCTAssertEqual(battEn.subtitle, "battery · 10:21 left")

        // On AC charging vs low battery.
        let charging = try decodeMachine(
            """
            {
              "load_ratio": 1.8,
              "ncpu": 8,
              "battery": {"present": true, "percent": 65, "on_ac": true, "state": "charging", "time_left": "0:45"}
            }
            """)
        let chCards = HQMachinePresentation.cards(for: charging, zh: true)
        XCTAssertEqual(chCards.first { $0.kind == .battery }?.subtitle, "充电中 · 0:45")
        XCTAssertEqual(chCards.first { $0.kind == .battery }?.tone, .plain)
        for card in chCards {
            XCTAssertGreaterThanOrEqual(card.fillRatio, 0.0)
            XCTAssertLessThanOrEqual(card.fillRatio, 1.0)
        }
    }

    func testHMQ003TablePartitioningTotalsAndSorting() throws {
        let report = try JSONDecoder().decode(
            ResourceReport.self,
            from: Data(
                """
                {
                  "machine": {"tier": "amber", "disk_free_gb": 18, "disk_use_pct": 96},
                  "agents": {
                    "%7": {"rss_mb": 1276, "cpu": 2.7},
                    "%33": {"rss_mb": 368, "cpu": 33.0},
                    "%42": {"rss_mb": 256, "cpu": 12.6},
                    "%11": {"rss_mb": 0, "cpu": 0.0},
                    "%4": {"rss_mb": 0, "cpu": 0.0}
                  }
                }
                """.utf8))

        let a7 = Agent(paneID: "%7", session: "repo-setup", agent: "Claude Code", status: "idle")
        let a33 = Agent(paneID: "%33", session: "hq", agent: "Codex", status: "working", role: "supervisor")
        let a42 = Agent(paneID: "%42", session: "review", agent: "Antigravity", status: "waiting")
        let paneAgents = ["%7": a7, "%33": a33, "%42": a42]
        let paneNames = ["%7": "Repository Analysis", "%33": "gtmux HQ", "%42": "Code Review"]

        let byRSS = HQMachinePresentation.table(
            from: report, paneAgents: paneAgents, paneNames: paneNames,
            sortBy: .rss, ascending: false, zh: true)
        XCTAssertEqual(byRSS.activeRows.map(\.pane), ["%7", "%33", "%42"])
        XCTAssertEqual(byRSS.idleShellRows.map(\.pane), ["%4", "%11"])
        XCTAssertEqual(byRSS.idleShellRows.first?.name, "空闲终端")
        XCTAssertEqual(byRSS.totalRSSMB, 1900)
        XCTAssertEqual(byRSS.totalCPU, 48.3, accuracy: 0.01)
        XCTAssertEqual(byRSS.formattedTotalRSS, "1.86 GB")
        XCTAssertEqual(byRSS.agentCount, 3)
        XCTAssertEqual(byRSS.activeRows.first?.rssShare ?? 0, 1.0, accuracy: 0.001)
        XCTAssertEqual(byRSS.activeRows.first?.agent?.agent, "Claude Code")

        let byCPU = HQMachinePresentation.table(
            from: report, paneAgents: paneAgents, paneNames: paneNames,
            sortBy: .cpu, ascending: false, zh: false)
        XCTAssertEqual(byCPU.activeRows.map(\.pane), ["%33", "%42", "%7"])
        XCTAssertEqual(byCPU.idleShellRows.first?.name, "Idle shell")

        let byPaneAsc = HQMachinePresentation.table(
            from: report, paneAgents: paneAgents, paneNames: paneNames,
            sortBy: .pane, ascending: true, zh: true)
        XCTAssertEqual(byPaneAsc.activeRows.map(\.pane), ["%7", "%33", "%42"])
    }

    func testHMQ004OrphanLocalizationAndCommandExtraction() throws {
        let sim = try JSONDecoder().decode(
            ResourceReport.Orphan.self,
            from: Data(
                """
                {
                  "pid": 3310,
                  "rss_mb": 4,
                  "cpu": 0.0,
                  "comm": "iOS Simulator runtime (3 procs)",
                  "kind": "simulator",
                  "hint": "leftover iOS Simulator runtime — `xcrun simctl shutdown all`"
                }
                """.utf8))

        let zhSim = HQMachinePresentation.orphan(sim, zh: true)
        XCTAssertEqual(zhSim.kindLabel, "模拟器")
        XCTAssertEqual(zhSim.command, "xcrun simctl shutdown all")
        XCTAssertTrue(zhSim.isSuggestedCommand)
        XCTAssertFalse(zhSim.description.contains("`"), "description must never expose raw markdown backticks")
        XCTAssertTrue(zhSim.description.contains("模拟器"))

        let enSim = HQMachinePresentation.orphan(sim, zh: false)
        XCTAssertEqual(enSim.kindLabel, "simulator")
        XCTAssertEqual(enSim.command, "xcrun simctl shutdown all")
        XCTAssertFalse(enSim.description.contains("`"))

        let generic = try JSONDecoder().decode(
            ResourceReport.Orphan.self,
            from: Data(#"{"pid": 9912, "rss_mb": 512, "cpu": 12.5, "comm": "node"}"#.utf8))
        let zhGeneric = HQMachinePresentation.orphan(generic, zh: true)
        XCTAssertEqual(zhGeneric.command, "kill 9912")
        XCTAssertFalse(zhGeneric.isSuggestedCommand)
        XCTAssertNil(zhGeneric.kindLabel)
    }

    func testMDX003SubprocessDrilldownAndTrendSparklines() throws {
        let report = try JSONDecoder().decode(
            ResourceReport.self,
            from: Data(
                """
                {
                  "machine": {
                    "tier": "amber",
                    "disk_free_gb": 18,
                    "disk_use_pct": 96,
                    "mem_free_pct": 39,
                    "mem_tier": "warn",
                    "load_ratio": 0.75,
                    "ncpu": 14,
                    "warn_key": "disk-low"
                  },
                  "agents": {
                    "%7": {"rss_mb": 1276, "cpu": 12.4, "procs": 4, "top_cmd": "node", "top_rss_mb": 812},
                    "%9": {"rss_mb": 42, "cpu": 0.2, "procs": 1, "top_cmd": "python3", "top_rss_mb": 42}
                  },
                  "history": [
                    {"at": 1000, "mem_free_pct": 45, "disk_use_pct": 94, "load_ratio": 0.50},
                    {"at": 1020, "mem_free_pct": 42, "disk_use_pct": 95, "load_ratio": 0.65},
                    {"at": 1040, "mem_free_pct": 39, "disk_use_pct": 96, "load_ratio": 0.75}
                  ]
                }
                """.utf8))

        let zhCards = HQMachinePresentation.cards(for: report.machine, history: report.history ?? [], zh: true)
        let memCard = try XCTUnwrap(zhCards.first { $0.kind == .memory })
        let diskCard = try XCTUnwrap(zhCards.first { $0.kind == .disk })
        let loadCard = try XCTUnwrap(zhCards.first { $0.kind == .load })
        XCTAssertEqual(memCard.trend.count, 3)
        XCTAssertEqual(memCard.trend[0], 0.55, accuracy: 0.001)
        XCTAssertEqual(memCard.trend[2], 0.61, accuracy: 0.001)
        XCTAssertEqual(diskCard.trend, [0.94, 0.95, 0.96])
        XCTAssertEqual(loadCard.trend, [0.50, 0.65, 0.75])

        let zhTable = HQMachinePresentation.table(
            from: report, paneAgents: [:], paneNames: ["%7": "Build", "%9": "Script"],
            sortBy: .rss, ascending: false, zh: true)
        XCTAssertEqual(zhTable.activeRows.first?.procSummary, "4 个进程 · node 812 MB")
        XCTAssertNil(zhTable.activeRows.last?.procSummary, "single-process row omits redundant proc summary")

        let enTable = HQMachinePresentation.table(
            from: report, paneAgents: [:], paneNames: ["%7": "Build", "%9": "Script"],
            sortBy: .rss, ascending: false, zh: false)
        XCTAssertEqual(enTable.activeRows.first?.procSummary, "4 procs · node 812 MB")
    }
}
