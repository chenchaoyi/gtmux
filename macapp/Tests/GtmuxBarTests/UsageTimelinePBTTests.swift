import Foundation
import XCTest
@testable import GtmuxBar

final class UsageTimelinePBTTests: XCTestCase {
    private struct SeededRNG {
        var state: UInt64
        init(seed: UInt64) { self.state = seed == 0 ? 0x9E37_79B9_7F4A_7C15 : seed }
        mutating func nextUInt64() -> UInt64 {
            state &+= 0x9E37_79B9_7F4A_7C15
            var z = state
            z = (z ^ (z >> 30)) &* 0xBF58_476D_1CE4_E5B9
            z = (z ^ (z >> 27)) &* 0x94D0_49BB_1331_11EB
            return z ^ (z >> 31)
        }
        mutating func int(_ low: Int, _ high: Int) -> Int {
            guard high > low else { return low }
            let span = UInt64(high - low + 1)
            return low + Int(nextUInt64() % span)
        }
        mutating func int64(_ low: Int64, _ high: Int64) -> Int64 {
            guard high > low else { return low }
            let span = UInt64(bitPattern: high &- low) &+ 1
            return low &+ Int64(bitPattern: nextUInt64() % span)
        }
        mutating func bool(_ numerator: Int = 1, _ denominator: Int = 2) -> Bool {
            int(0, denominator - 1) < numerator
        }
        mutating func pick<T>(_ items: [T]) -> T {
            items[int(0, items.count - 1)]
        }
    }

    private func makeDayKey(_ date: Date, calendar: Calendar) -> String {
        let fmt = DateFormatter()
        fmt.dateFormat = "yyyy-MM-dd"
        fmt.locale = Locale(identifier: "en_US_POSIX")
        fmt.calendar = calendar
        fmt.timeZone = calendar.timeZone
        return fmt.string(from: date)
    }

    // PBT-024: Duplicate agentKey entries, non-finite ctx/rate, and extreme token sums
    // must never trap in hqBuildAgentComparison / hqDiscoverUsageAgents / hqContextCapacityCards.
    func testPBT024_DuplicateAgentKeyNeverTrapsAndMergesDeterministically() throws {
        var rng = SeededRNG(seed: 0x2401_0001)
        let pool = ["claude", "codex", "agy", "kimi", "dsh", "gemini", ""]
        let now = Date(timeIntervalSince1970: 1_795_912_000)

        for trial in 0..<220 {
            let byAgentCount = rng.int(2, 12)
            var byAgent: [HQUsageAgentHistory] = []
            var expectedWeekByKey: [String: Int64] = [:]
            var expectedTodayByKey: [String: Int64] = [:]

            for _ in 0..<byAgentCount {
                let key = rng.pick(pool)
                let useExtreme = rng.bool(1, 10)
                let weekOut: Int64 = useExtreme ? rng.pick([Int64.max / 2, Int64.max, 0, 1]) : rng.int64(0, 5_000_000)
                let todayOut: Int64 = useExtreme ? rng.pick([Int64.max / 2, 0, 1]) : rng.int64(0, min(weekOut, 2_000_000))
                let weekIn: Int64? = rng.bool() ? rng.int64(0, 20_000_000) : nil
                let todayIn: Int64? = rng.bool() ? rng.int64(0, 5_000_000) : nil
                let name: String? = rng.bool(3, 4) ? "Name-\(key)" : nil
                byAgent.append(HQUsageAgentHistory(
                    agentKey: key, agentName: name, todayOut: todayOut, weekOut: weekOut, todayIn: todayIn, weekIn: weekIn
                ))
                if !key.isEmpty {
                    let (wSum, wOvf) = (expectedWeekByKey[key] ?? 0).addingReportingOverflow(weekOut)
                    expectedWeekByKey[key] = wOvf ? Int64.max : wSum
                    let (tSum, tOvf) = (expectedTodayByKey[key] ?? 0).addingReportingOverflow(todayOut)
                    expectedTodayByKey[key] = tOvf ? Int64.max : tSum
                }
            }

            // Guarantee at least one duplicate non-empty agentKey in every trial.
            let dupKey = rng.pick(["claude", "codex", "agy"])
            byAgent.append(HQUsageAgentHistory(agentKey: dupKey, agentName: nil, todayOut: 100, weekOut: 500, todayIn: 50, weekIn: 250))
            byAgent.append(HQUsageAgentHistory(agentKey: dupKey, agentName: "DupName", todayOut: 200, weekOut: 700, todayIn: nil, weekIn: 350))
            let (w1, wo1) = (expectedWeekByKey[dupKey] ?? 0).addingReportingOverflow(500)
            let (w2, wo2) = (wo1 ? Int64.max : w1).addingReportingOverflow(700)
            expectedWeekByKey[dupKey] = wo2 ? Int64.max : w2
            let (t1, to1) = (expectedTodayByKey[dupKey] ?? 0).addingReportingOverflow(100)
            let (t2, to2) = (to1 ? Int64.max : t1).addingReportingOverflow(200)
            expectedTodayByKey[dupKey] = to2 ? Int64.max : t2

            var sessions: [HQUsageSession] = []
            for sIdx in 0..<rng.int(0, 6) {
                let key = rng.pick(pool)
                let ctx: Double? = rng.pick([nil, 0.0, 0.5, 1.2, -0.3, Double.nan, Double.infinity, -Double.infinity, 1e30])
                let rate: Double = rng.pick([0.0, 42.5, Double.nan, Double.infinity, 1e20])
                let sessionJSON = try JSONSerialization.data(withJSONObject: [
                    "pane_id": "%\(sIdx)",
                    "loc": "s:0.\(sIdx)",
                    "agent": key,
                    "agent_key": key,
                    "tok": 1000,
                    "rate": rate.isFinite ? rate : 0.0,
                ] as [String: Any])
                var sess = try JSONDecoder().decode(HQUsageSession.self, from: sessionJSON)
                sess.ctx = ctx
                sess.rate = rate
                sessions.append(sess)
            }

            let report = HQUsageReport(
                sources: nil,
                sessions: sessions,
                types: nil,
                limits: nil,
                history: HQUsageHistory(days: nil, todayOut: nil, weekOut: nil, todayIn: nil, weekIn: nil, byAgent: byAgent, activity: nil)
            )

            let choices = hqDiscoverUsageAgents(report)
            XCTAssertEqual(Set(choices.map(\.key)).count, choices.count, "trial \(trial): unique discovered keys")

            let cards = hqContextCapacityCards(report, zh: trial % 2 == 0)
            for card in cards {
                XCTAssertGreaterThanOrEqual(card.peakCtxPct, 0)
                XCTAssertLessThanOrEqual(card.peakCtxPct, 100)
            }

            let comp = try XCTUnwrap(hqBuildAgentComparison(report, zh: trial % 2 == 0, now: now))
            XCTAssertEqual(Set(comp.rows.map(\.agent)).count, comp.rows.count, "trial \(trial): unique comparison rows")

            for row in comp.rows {
                XCTAssertGreaterThanOrEqual(row.share7dPct, 0)
                XCTAssertLessThanOrEqual(row.share7dPct, 100)
                XCTAssertGreaterThanOrEqual(row.shareTodayPct, 0)
                XCTAssertLessThanOrEqual(row.shareTodayPct, 100)
                XCTAssertGreaterThanOrEqual(row.peakCtxPct, 0)
                XCTAssertLessThanOrEqual(row.peakCtxPct, 100)
                if let expectedW = expectedWeekByKey[row.agent] {
                    XCTAssertEqual(row.weekOut, expectedW, "trial \(trial): merged weekOut for \(row.agent)")
                }
                if let expectedT = expectedTodayByKey[row.agent] {
                    XCTAssertEqual(row.todayOut, expectedT, "trial \(trial): merged todayOut for \(row.agent)")
                }
            }
        }
    }

    // PBT-024: hqFilterUsageReport must bound corrupt date ranges (e.g. "0001-01-01",
    // "9999-12-31", "zzzz") and conserve filtered sums across disjoint agent sets.
    func testPBT024_FilterUsageReportBoundsCorruptDatesAndConservesSums() {
        var rng = SeededRNG(seed: 0x2402_0002)
        let agents = ["claude", "codex", "agy", "kimi", "dsh"]
        let cal = Calendar.current
        let now = Date(timeIntervalSince1970: 1_795_912_000)
        let today = cal.startOfDay(for: now)
        let corruptDates = ["0001-01-01", "1900-01-01", "1970-01-01", "9999-12-31", "zzzz", "!", "2026-02-31", ""]

        // Direct regression: corrupt "0001-01-01" and "zzzz" must terminate rapidly and keep valid data.
        let validKey = makeDayKey(today, calendar: cal)
        let corruptReport = HQUsageReport(
            sources: nil,
            sessions: nil,
            types: nil,
            limits: nil,
            history: HQUsageHistory(
                days: nil,
                todayOut: 500,
                weekOut: 500,
                byAgent: [HQUsageAgentHistory(agentKey: "codex", agentName: "Codex", todayOut: 500, weekOut: 500)],
                activity: HQUsageActivity(
                    since: "0001-01-01",
                    series: [
                        HQUsageDayOut(date: "0001-01-01", out: 999, byAgent: ["codex": 999]),
                        HQUsageDayOut(date: "9999-12-31", out: 888, byAgent: ["codex": 888]),
                        HQUsageDayOut(date: "zzzz", out: 777, byAgent: ["codex": 777]),
                        HQUsageDayOut(date: "!", out: 666, byAgent: ["codex": 666]),
                        HQUsageDayOut(date: validKey, out: 500, byAgent: ["codex": 500]),
                    ],
                    allOut: 3830,
                    peakOut: 999,
                    peakDate: "0001-01-01",
                    streak: 1,
                    bestStreak: 1,
                    activeDays: 5,
                    daysKnown: 5
                )
            )
        )
        let startReg = Date()
        let filteredCorrupt = hqFilterUsageReport(corruptReport, allowed: ["codex"], now: now)
        XCTAssertLessThan(Date().timeIntervalSince(startReg), 1.0, "corrupt date range must not freeze")
        XCTAssertEqual(filteredCorrupt.history?.activity?.allOut, 500)
        XCTAssertEqual(filteredCorrupt.history?.activity?.daysKnown, 1)

        // 220 randomized trials verifying bounded execution and filtered sum conservation.
        let startAll = Date()
        for trial in 0..<220 {
            var days: [HQUsageDay] = []
            var series: [HQUsageDayOut] = []

            let dayCount = rng.int(1, 7)
            for offset in stride(from: dayCount - 1, through: 0, by: -1) {
                let d = cal.date(byAdding: .day, value: -offset, to: today)!
                let k = makeDayKey(d, calendar: cal)
                var by: [String: HQUsageCount] = [:]
                var split: [String: Int64] = [:]
                var totalOut: Int64 = 0
                var totalIn: Int64 = 0
                for ag in agents where rng.bool(3, 5) {
                    let o = rng.int64(1, 50_000)
                    let i = rng.int64(0, 100_000)
                    by[ag] = HQUsageCount(out: o, input: i)
                    split[ag] = o
                    totalOut += o
                    totalIn += i
                }
                days.append(HQUsageDay(date: k, out: totalOut, in: totalIn, byAgent: by))
                if totalOut > 0 {
                    series.append(HQUsageDayOut(date: k, out: totalOut, byAgent: split))
                }
            }

            // Inject older valid activity days within the 400-day window.
            for _ in 0..<rng.int(0, 5) {
                let offset = rng.int(8, 350)
                let d = cal.date(byAdding: .day, value: -offset, to: today)!
                let k = makeDayKey(d, calendar: cal)
                var split: [String: Int64] = [:]
                var totalOut: Int64 = 0
                for ag in agents where rng.bool(2, 5) {
                    let o = rng.int64(1, 30_000)
                    split[ag] = o
                    totalOut += o
                }
                if totalOut > 0 {
                    series.append(HQUsageDayOut(date: k, out: totalOut, byAgent: split))
                }
            }

            // Inject corrupt dates on half the trials.
            if rng.bool(1, 2) {
                let bad = rng.pick(corruptDates)
                series.append(HQUsageDayOut(date: bad, out: 1234, byAgent: [rng.pick(agents): 1234]))
            }

            let byAgent: [HQUsageAgentHistory] = agents.map { ag in
                HQUsageAgentHistory(agentKey: ag, agentName: ag, todayOut: rng.int64(0, 10_000), weekOut: rng.int64(0, 100_000))
            }
            let report = HQUsageReport(
                sources: agents.map { HQUsageSource(agent: $0, name: $0) },
                sessions: nil,
                types: nil,
                limits: nil,
                history: HQUsageHistory(
                    days: days,
                    todayOut: days.last?.out ?? 0,
                    weekOut: days.reduce(0) { $0 + $1.out },
                    byAgent: byAgent,
                    activity: HQUsageActivity(
                        since: series.first?.date ?? validKey,
                        series: series,
                        allOut: series.reduce(0) { $0 + $1.out },
                        peakOut: series.map(\.out).max() ?? 0,
                        peakDate: series.first?.date,
                        streak: 1,
                        bestStreak: 1,
                        activeDays: series.count,
                        daysKnown: series.count
                    )
                )
            )

            // Partition agents into two disjoint subsets A and B.
            var setA = Set<String>()
            var setB = Set<String>()
            for ag in agents {
                if rng.bool() { setA.insert(ag) } else { setB.insert(ag) }
            }
            let unionAB = setA.union(setB)

            let fA = hqFilterUsageReport(report, allowed: setA, now: now)
            let fB = hqFilterUsageReport(report, allowed: setB, now: now)
            let fUnion = hqFilterUsageReport(report, allowed: unionAB, now: now)

            // Bounded activity window invariant.
            if let act = fUnion.history?.activity {
                XCTAssertLessThanOrEqual(act.daysKnown, 402, "trial \(trial): daysKnown must stay bounded")
                XCTAssertEqual(act.allOut, act.series.reduce(0) { $0 + $1.out }, "trial \(trial): activity sum conservation")
                XCTAssertEqual(act.activeDays, act.series.count, "trial \(trial): activeDays == series.count")
                for item in act.series {
                    for key in item.byAgent?.keys ?? [:].keys {
                        XCTAssertTrue(unionAB.contains(key), "trial \(trial): disallowed agent leaked into activity")
                    }
                }
            }

            // Disjoint sum conservation for weekOut, weekIn, todayOut, and activity.allOut.
            XCTAssertEqual(
                (fA.history?.weekOut ?? 0) + (fB.history?.weekOut ?? 0),
                fUnion.history?.weekOut ?? 0,
                "trial \(trial): weekOut additive conservation"
            )
            XCTAssertEqual(
                (fA.history?.weekIn ?? 0) + (fB.history?.weekIn ?? 0),
                fUnion.history?.weekIn ?? 0,
                "trial \(trial): weekIn additive conservation"
            )
            XCTAssertEqual(
                (fA.history?.todayOut ?? 0) + (fB.history?.todayOut ?? 0),
                fUnion.history?.todayOut ?? 0,
                "trial \(trial): todayOut additive conservation"
            )
            XCTAssertEqual(
                (fA.history?.activity?.allOut ?? 0) + (fB.history?.activity?.allOut ?? 0),
                fUnion.history?.activity?.allOut ?? 0,
                "trial \(trial): activity.allOut additive conservation"
            )

            for src in fA.sources ?? [] {
                XCTAssertTrue(setA.contains(src.agent), "trial \(trial): source leak")
            }
            for ag in fA.history?.byAgent ?? [] {
                XCTAssertTrue(setA.contains(ag.agentKey), "trial \(trial): byAgent leak")
            }
        }
        XCTAssertLessThan(Date().timeIntervalSince(startAll), 5.0, "220 trials must complete quickly")
    }

    // PBT-024: HQActivityTimeline must never trap on extreme Int64 timestamps and must never
    // merge out-of-order jumps or exceed the 5-minute episode window.
    func testPBT024_ActivityTimelineOverflowSafetyAndOrderInvariants() {
        var rng = SeededRNG(seed: 0x2403_0003)
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = TimeZone(secondsFromGMT: 0)!

        // Direct regressions: extreme Int64 values and out-of-order upward jump (1000 -> 5000).
        let unsorted: [HQActivityItem] = [
            HQActivityItem(id: "w1", at: 1_700_001_000, sequence: 1, source: .workspace, kind: "update", contextID: "m1"),
            HQActivityItem(id: "w2", at: 1_700_005_000, sequence: 2, source: .workspace, kind: "update", contextID: "m1"),
        ]
        let unsortedEpisodes = HQActivityTimeline.days(unsorted, calendar: cal).flatMap(\.episodes)
        XCTAssertEqual(unsortedEpisodes.count, 2, "out-of-order upward jump must never merge into one episode")

        let extremes: [HQActivityItem] = [
            HQActivityItem(id: "e1", at: Int64.min, sequence: 1, source: .workspace, kind: "update", contextID: "m1"),
            HQActivityItem(id: "e2", at: Int64.max, sequence: 2, source: .workspace, kind: "update", contextID: "m1"),
            HQActivityItem(id: "e3", at: Int64.min + 1, sequence: 3, source: .workspace, kind: "update", contextID: "m1"),
            HQActivityItem(id: "e4", at: 1, sequence: 4, source: .workspace, kind: "update", contextID: "m1"),
            HQActivityItem(id: "e5", at: 253_402_300_799, sequence: 5, source: .workspace, kind: "update", contextID: "m1"),
            HQActivityItem(id: "e6", at: 253_402_300_800, sequence: 6, source: .workspace, kind: "update", contextID: "m1"),
        ]
        let extremeDays = HQActivityTimeline.days(extremes, calendar: cal)
        XCTAssertEqual(extremeDays.flatMap(\.episodes).flatMap(\.items).map(\.id), extremes.map(\.id))
        XCTAssertEqual(HQActivityTimeline.clock(Int64.min, timeZone: cal.timeZone), "—")
        XCTAssertEqual(HQActivityTimeline.clock(Int64.max, timeZone: cal.timeZone), "—")
        XCTAssertEqual(HQActivityTimeline.dateLabel(Int64.max, zh: false, timeZone: cal.timeZone), "Unknown time")
        XCTAssertEqual(HQActivityTimeline.dateLabel(Int64.min, zh: true, timeZone: cal.timeZone), "时间未知")

        let baseTs: Int64 = 1_792_100_000
        let matters: [String?] = ["m1", "m2", "m3", nil]
        let kinds = ["update", "associate", "hq-progress", "hq-result", "future-event"]

        for trial in 0..<250 {
            let count = rng.int(1, 24)
            var rawItems: [HQActivityItem] = []
            for idx in 0..<count {
                let ts: Int64
                switch rng.int(0, 9) {
                case 0: ts = Int64.min
                case 1: ts = Int64.max
                case 2: ts = rng.pick([-1000, -1, 0, 1, 253_402_300_800])
                default: ts = baseTs + rng.int64(0, 172_800)
                }
                let src: HQActivityItem.Source = rng.bool(3, 4) ? .workspace : .journal
                let ctx = src == .workspace ? rng.pick(matters) : nil
                rawItems.append(HQActivityItem(
                    id: "item-\(trial)-\(idx)",
                    at: ts,
                    sequence: UInt64(idx),
                    source: src,
                    kind: rng.pick(kinds),
                    contextID: ctx
                ))
            }

            // Test both raw (possibly unsorted) items and canonically sorted detail items.
            let daysRaw = HQActivityTimeline.days(rawItems, calendar: cal)
            let flattenedRaw = daysRaw.flatMap(\.episodes).flatMap(\.items)
            XCTAssertEqual(flattenedRaw.map(\.id), rawItems.map(\.id), "trial \(trial): days preserves item order and count")

            for day in daysRaw {
                for ep in day.episodes where ep.items.count > 1 {
                    let ctx = ep.items[0].contextID
                    XCTAssertNotNil(ctx, "trial \(trial): merged episode must have contextID")
                    let firstAt = ep.items[0].at
                    let lastAt = ep.items[ep.items.count - 1].at
                    XCTAssertGreaterThan(firstAt, 0)
                    XCTAssertGreaterThan(lastAt, 0)
                    XCTAssertGreaterThanOrEqual(firstAt, lastAt)
                    XCTAssertLessThanOrEqual(firstAt - lastAt, 300, "trial \(trial): episode span <= 300s")
                    for i in 0..<ep.items.count {
                        XCTAssertEqual(ep.items[i].source, .workspace)
                        XCTAssertEqual(ep.items[i].contextID, ctx)
                        if i > 0 {
                            XCTAssertGreaterThanOrEqual(ep.items[i - 1].at, ep.items[i].at, "trial \(trial): episode timestamps non-increasing")
                        }
                    }
                }
            }

            // Also exercise HQActivityTimeline.items(_:) sorting stability + clock/dateLabel safety.
            var changes: [HQWorkspaceChange] = []
            var events: [HQWorkspaceEvent] = []
            for (idx, item) in rawItems.enumerated() {
                if item.source == .workspace {
                    changes.append(HQWorkspaceChange(seq: UInt64(idx + 1), at: item.at, kind: item.kind, matter: item.contextID))
                } else {
                    events.append(HQWorkspaceEvent(ts: item.at, seq: UInt64(idx + 1), event: item.kind))
                }
                _ = HQActivityTimeline.clock(item.at, seconds: idx % 2 == 0, timeZone: cal.timeZone)
                _ = HQActivityTimeline.dateLabel(item.at, zh: idx % 2 == 0, timeZone: cal.timeZone)
            }
            let detail = HQWorkspaceDetail(
                matterTitles: ["m1": "M1", "m2": "M2", "m3": "M3"],
                schema: 1,
                messages: [],
                turns: [],
                earlierAvailable: false,
                changes: changes,
                events: events,
                warnings: []
            )
            let sorted = HQActivityTimeline.items(detail)
            XCTAssertEqual(sorted.count, rawItems.count)
            for i in 1..<sorted.count {
                XCTAssertGreaterThanOrEqual(sorted[i - 1].at, sorted[i].at, "trial \(trial): items() must be descending by timestamp")
            }
            let sortedDays = HQActivityTimeline.days(sorted, calendar: cal)
            XCTAssertEqual(sortedDays.flatMap(\.episodes).flatMap(\.items).map(\.id), sorted.map(\.id))
        }
    }

    // PBT-024: DesktopChatStep.action must maintain cross-surface web tool parity
    // (websearch, search_web, web.run, web__run, fetchurl) without false positives.
    func testPBT024_DesktopChatStepWebActionParity() throws {
        var rng = SeededRNG(seed: 0x2404_0004)
        let webTitles = [
            "WebSearch", "websearch", "web_search", "search_web",
            "web.run", "web__run", "WEB.RUN", "WEB__RUN",
            "functions.web.run", "tools__web__run", "functions.WebSearch",
            "mcp__browser__fetchurl", "open_url", "webfetch", "web_fetch",
        ]
        for title in webTitles {
            let data = try JSONSerialization.data(withJSONObject: ["title": title])
            let step = try JSONDecoder().decode(DesktopChatStep.self, from: data)
            XCTAssertEqual(step.action, "web", "title=\(title) should map to web")
            XCTAssertEqual(step.symbol, "globe", "title=\(title) symbol should be globe")
        }

        // Unrelated ".run" tools must not be misclassified as web.
        for nonWeb in ["cargo.run", "runner__run", "custom_run", "vendor_tool"] {
            let data = try JSONSerialization.data(withJSONObject: ["title": nonWeb])
            let step = try JSONDecoder().decode(DesktopChatStep.self, from: data)
            XCTAssertEqual(step.action, "tool", "title=\(nonWeb) should stay tool")
        }

        // 200 randomized casing + namespace prefix trials.
        let bases = ["websearch", "web_search", "search_web", "web.run", "web__run", "fetchurl"]
        let prefixes = ["", "functions.", "tools__", "mcp__search__"]
        for _ in 0..<200 {
            let base = rng.pick(bases)
            let prefix = rng.pick(prefixes)
            let mixed = String((prefix + base).map { ch in
                rng.bool() ? Character(ch.uppercased()) : Character(ch.lowercased())
            })
            let data = try JSONSerialization.data(withJSONObject: ["title": mixed])
            let step = try JSONDecoder().decode(DesktopChatStep.self, from: data)
            XCTAssertEqual(step.action, "web", "mixed title=\(mixed) should map to web")
        }
    }
}
