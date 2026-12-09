import Foundation

struct HQUsageWindowGroup: Identifiable {
    var id: String
    var name: String
    var windows: [HQUsageWindow]
}

func hqUsageShowsLead(_ windows: [HQUsageWindow]) -> Bool {
    let current = windows.filter { $0.stale != true }
    return current.count > 1 || current.contains { $0.tier == "warn" || $0.tier == "full" || $0.pctUsed >= 100 }
}

func hqUsageResetSummary(_ window: HQUsageWindow, zh: Bool, now: Date = Date()) -> String {
    guard let unix = window.resetUnix, unix > 0 else { return window.resetAt ?? "" }
    let format = DateFormatter()
    format.locale = Locale(identifier: zh ? "zh_CN" : "en_US")
    format.dateFormat = zh ? "M月d日 HH:mm" : "MMM d 'at' h:mma"
    let date = format.string(from: Date(timeIntervalSince1970: TimeInterval(unix)))
    guard Double(unix) > now.timeIntervalSince1970 else { return date }
    let minutes = Int(((Double(unix) - now.timeIntervalSince1970) / 60).rounded())
    let days = minutes / 1440
    let hours = minutes % 1440 / 60
    let duration = days > 0 ? (hours == 0 ? (zh ? "\(days) 天后重置" : "resets in \(days)d") : (zh ? "\(days) 天 \(hours) 小时后重置" : "resets in \(days)d \(hours)h"))
        : hours > 0 ? (minutes % 60 == 0 ? (zh ? "\(hours) 小时后重置" : "resets in \(hours)h") : (zh ? "\(hours) 小时 \(minutes % 60) 分钟后重置" : "resets in \(hours)h \(minutes % 60)m"))
        : (zh ? "\(minutes) 分钟后重置" : "resets in \(minutes)m")
    return duration + " · " + date
}

/// The core owns freshness. Older reports without a stale flag keep their meaning.
func hqUsageWindowGroups(_ windows: [HQUsageWindow], historical: Bool) -> [HQUsageWindowGroup] {
    var groups: [HQUsageWindowGroup] = []
    for window in windows where (window.stale == true) == historical {
        let key = window.agent ?? window.label
        if let i = groups.firstIndex(where: { $0.id == key }) {
            groups[i].windows.append(window)
        } else {
            groups.append(HQUsageWindowGroup(id: key, name: window.agentName ?? key, windows: [window]))
        }
    }
    return groups
}

func hqUsageSourceNote(_ status: String?, zh: Bool) -> String {
    switch status {
    case "signed-out": return zh ? "未登录 DeepSeek Account" : "Signed out of DeepSeek Account"
    case "unverified-account": return zh ? "原生服务未提供可核对的账户标识，暂不展示余额。" : "The native service supplied no verifiable account identity; balance is unavailable."
    case "unavailable": return zh ? "账户余额暂时无法读取。" : "Account balance is temporarily unavailable."
    default: return zh ? "尚未收到原生账户余额；API Key 和自定义 Provider 暂不支持。" : "No native account balance received; API-key and custom providers are not supported yet."
    }
}

// MARK: - Multi-agent scope, window pace, context capacity, and comparison

enum HQCompareMetric: Int, CaseIterable {
    case weekOut = 0
    case todayOut = 1
    case io = 2
    case capacity = 3
}

struct HQUsageAgentChoice: Identifiable, Equatable {
    var id: String { key }
    var key: String
    var name: String
    var account: String
    var tokens: Bool
    var hasData: Bool
    var sessions: Int
    var weekOut: Int64
    var tightestPct: Int?
    var warned: Bool
}

struct HQWindowPaceInfo: Equatable {
    var leftPct: Int
    var elapsedPct: Int?
    var aheadOfPace: Bool
    var label: String
}

struct HQContextCapacityCard: Identifiable, Equatable {
    var id: String { agent }
    var agent: String
    var name: String
    var sessions: Int
    var liveRate: Double
    var peakCtxPct: Int
    var hasWarn: Bool
    var weekOut: Int64
    var scopeNote: String
}

struct HQAgentComparisonRow: Identifiable, Equatable {
    var id: String { agent }
    var agent: String
    var name: String
    var colorIndex: Int
    var todayOut: Int64
    var weekOut: Int64
    var todayIn: Int64
    var weekIn: Int64
    var dailyAvgOut: Int64
    var todayVsAvgRatio: Double
    var ioRatio: Double
    var share7dPct: Int
    var shareTodayPct: Int
    var sessions: Int
    var liveRate: Double
    var peakCtxPct: Int
    var tightestQuotaPct: Int?
    var tightestQuotaLeftPct: Int?
}

struct HQAgentComparisonView: Equatable {
    var rows: [HQAgentComparisonRow]
    var total7dOut: Int64
    var totalTodayOut: Int64
    var total7dIn: Int64
    var insights: [String]
}

let hqCompareColorsLight: [UInt32] = [0x4F46E5, 0x2563EB, 0x7C3AED, 0x0F766E, 0x64748B, 0x9333EA]
let hqCompareColorsDark: [UInt32] = [0x818CF8, 0x60A5FA, 0xA78BFA, 0x2DD4BF, 0x94A3B8, 0xC084FC]

private let hqFallbackAgentNames: [String: String] = [
    "claude": "Claude Code",
    "codex": "Codex",
    "agy": "Antigravity",
    "kimi": "Kimi Code",
    "dsh": "DeepSeek Harness",
    "gemini": "Gemini",
    "cursor": "Cursor",
    "opencode": "opencode",
    "copilot": "Copilot",
    "kiro": "Kiro",
]

func hqAgentNameMap(_ u: HQUsageReport) -> [String: String] {
    var out: [String: String] = [:]
    for s in u.sources ?? [] where !s.agent.isEmpty && !s.name.isEmpty { out[s.agent] = s.name }
    for w in u.limits?.windows ?? [] {
        if let a = w.agent, let n = w.agentName, !a.isEmpty, !n.isEmpty { out[a] = n }
    }
    for b in u.limits?.balances ?? [] where !b.agent.isEmpty && !b.agentName.isEmpty { out[b.agent] = b.agentName }
    for g in u.limits?.unknown ?? [] {
        if let n = g.agentName, !g.agent.isEmpty, !n.isEmpty { out[g.agent] = n }
    }
    for h in u.history?.byAgent ?? [] {
        if let n = h.agentName, !h.agentKey.isEmpty, !n.isEmpty { out[h.agentKey] = n }
    }
    for s in u.sessions ?? [] {
        if let n = s.agent, !s.agentKey.isEmpty, !n.isEmpty { out[s.agentKey] = n }
    }
    return out
}

func hqDiscoverUsageAgents(_ u: HQUsageReport) -> [HQUsageAgentChoice] {
    let names = hqAgentNameMap(u)
    var map: [String: HQUsageAgentChoice] = [:]
    func ensure(_ key: String, label: String? = nil) -> HQUsageAgentChoice {
        if var cur = map[key] {
            if let l = label, !l.isEmpty, cur.name == key { cur.name = l }
            return cur
        }
        return HQUsageAgentChoice(
            key: key,
            name: label ?? names[key] ?? hqFallbackAgentNames[key] ?? key,
            account: "unsupported",
            tokens: false,
            hasData: false,
            sessions: 0,
            weekOut: 0,
            tightestPct: nil,
            warned: false
        )
    }

    for src in u.sources ?? [] where !src.agent.isEmpty {
        var item = ensure(src.agent, label: src.name)
        item.account = src.account ?? item.account
        item.tokens = src.tokens ?? item.tokens
        map[src.agent] = item
    }
    for w in u.limits?.windows ?? [] {
        guard let agent = w.agent, !agent.isEmpty else { continue }
        var item = ensure(agent, label: w.agentName)
        item.hasData = true
        if item.account == "unsupported" { item.account = "quota" }
        if w.stale != true {
            if let cur = item.tightestPct {
                item.tightestPct = max(cur, w.pctUsed)
            } else {
                item.tightestPct = w.pctUsed
            }
            if w.tier == "warn" || w.tier == "full" || w.pctUsed >= 100 {
                item.warned = true
            }
        }
        map[agent] = item
    }
    for g in u.limits?.unknown ?? [] where !g.agent.isEmpty {
        var item = ensure(g.agent, label: g.agentName)
        item.hasData = true
        map[g.agent] = item
    }
    for b in u.limits?.balances ?? [] where !b.agent.isEmpty {
        var item = ensure(b.agent, label: b.agentName)
        item.hasData = true
        if item.account == "unsupported" { item.account = "balance" }
        map[b.agent] = item
    }
    for h in u.history?.byAgent ?? [] where !h.agentKey.isEmpty {
        var item = ensure(h.agentKey, label: h.agentName)
        item.tokens = true
        if h.weekOut > 0 || h.todayOut > 0 { item.hasData = true }
        item.weekOut = max(item.weekOut, h.weekOut)
        map[h.agentKey] = item
    }
    for s in u.sessions ?? [] where !s.agentKey.isEmpty {
        var item = ensure(s.agentKey, label: s.agent)
        item.tokens = true
        item.hasData = true
        item.sessions += 1
        map[s.agentKey] = item
    }

    return map.values.sorted { a, b in
        if a.hasData != b.hasData { return a.hasData && !b.hasData }
        let aCap = a.tightestPct != nil || a.account == "balance"
        let bCap = b.tightestPct != nil || b.account == "balance"
        if aCap != bCap { return aCap && !bCap }
        if a.weekOut != b.weekOut { return a.weekOut > b.weekOut }
        if a.sessions != b.sessions { return a.sessions > b.sessions }
        return a.name < b.name
    }
}

private func hqSaturatingAdd(_ a: Int64, _ b: Int64) -> Int64 {
    let (sum, overflow) = a.addingReportingOverflow(b)
    if !overflow { return sum }
    return b >= 0 ? Int64.max : Int64.min
}

private func hqSafeCtxPct(_ ratio: Double?) -> Int {
    guard let raw = ratio, raw.isFinite else { return 0 }
    return Int(max(0.0, min(100.0, raw * 100.0)))
}

private func hqSafeSharePct(_ part: Int64, total: Int64) -> Int {
    guard total > 0, part > 0 else { return 0 }
    let pct = (Double(part) / Double(total) * 100.0).rounded()
    guard pct.isFinite else { return 0 }
    return Int(max(0.0, min(100.0, pct)))
}

/// Maximum number of calendar days walked when rebuilding filtered activity stats.
private let hqMaxActivityWindowDays = 400

func hqFilterUsageReport(_ u: HQUsageReport, allowed: Set<String>?, now: Date = Date()) -> HQUsageReport {
    guard let allowed else { return u }
    var out = u
    out.sources = u.sources?.filter { allowed.contains($0.agent) }
    out.sessions = u.sessions?.filter { allowed.contains($0.agentKey) }
    out.types = u.types?.filter { allowed.contains($0.agentKey) }
    if var lim = u.limits {
        let wins = (lim.windows ?? []).filter { w in w.agent.map { allowed.contains($0) } ?? false }
        lim.windows = wins
        lim.warn = wins.first { $0.stale != true && ($0.tier == "warn" || $0.tier == "full" || $0.pctUsed >= 100) }?.label
        lim.unknown = lim.unknown?.filter { allowed.contains($0.agent) }
        lim.balances = lim.balances?.filter { allowed.contains($0.agent) }
        if !allowed.contains("dsh") { lim.dshAccountStatus = nil }
        out.limits = lim
    }
    if var hist = u.history {
        var dayFallback: [String: [String: HQUsageCount]] = [:]
        let scopedDays: [HQUsageDay] = (hist.days ?? []).map { d in
            guard let by = d.byAgent else {
                return HQUsageDay(date: d.date, out: 0, in: 0, byAgent: [:])
            }
            dayFallback[d.date] = by
            var kept: [String: HQUsageCount] = [:]
            var sumOut: Int64 = 0
            var sumIn: Int64 = 0
            for (k, c) in by where allowed.contains(k) {
                kept[k] = c
                sumOut = hqSaturatingAdd(sumOut, c.out)
                sumIn = hqSaturatingAdd(sumIn, c.input ?? 0)
            }
            return HQUsageDay(date: d.date, out: sumOut, in: sumIn, byAgent: kept)
        }
        let scopedByAgent = (hist.byAgent ?? []).filter { allowed.contains($0.agentKey) }
        let weekOut = scopedDays.isEmpty
            ? scopedByAgent.reduce(Int64(0)) { hqSaturatingAdd($0, $1.weekOut) }
            : scopedDays.reduce(Int64(0)) { hqSaturatingAdd($0, $1.out) }
        let todayOut = scopedDays.last?.out ?? scopedByAgent.reduce(Int64(0)) { hqSaturatingAdd($0, $1.todayOut) }
        let weekIn = scopedDays.isEmpty
            ? scopedByAgent.reduce(Int64(0)) { hqSaturatingAdd($0, $1.weekIn ?? 0) }
            : scopedDays.reduce(Int64(0)) { hqSaturatingAdd($0, $1.in ?? 0) }
        let todayIn = scopedDays.last?.in ?? scopedByAgent.reduce(Int64(0)) { hqSaturatingAdd($0, $1.todayIn ?? 0) }

        var scopedActivity: HQUsageActivity? = nil
        if let act = hist.activity {
            var seriesMap: [String: HQUsageDayOut] = [:]
            for item in act.series {
                let rawSplit: [String: Int64] = item.byAgent ?? (dayFallback[item.date]?.mapValues(\.out) ?? [:])
                var daySum: Int64 = 0
                var split: [String: Int64] = [:]
                for (k, val) in rawSplit where allowed.contains(k) && val > 0 {
                    split[k] = val
                    daySum = hqSaturatingAdd(daySum, val)
                }
                if daySum > 0 {
                    if var existing = seriesMap[item.date] {
                        var mergedSplit = existing.byAgent ?? [:]
                        for (k, val) in split {
                            mergedSplit[k] = hqSaturatingAdd(mergedSplit[k] ?? 0, val)
                        }
                        existing.out = hqSaturatingAdd(existing.out, daySum)
                        existing.byAgent = mergedSplit
                        seriesMap[item.date] = existing
                    } else {
                        seriesMap[item.date] = HQUsageDayOut(date: item.date, out: daySum, byAgent: split)
                    }
                }
            }
            let cal = Calendar.current
            let fmt = DateFormatter()
            fmt.dateFormat = "yyyy-MM-dd"
            fmt.locale = Locale(identifier: "en_US_POSIX")
            fmt.calendar = cal
            fmt.timeZone = cal.timeZone

            let todayDate = cal.startOfDay(for: now)
            let todayKey = fmt.string(from: todayDate)
            let earliestAllowed = cal.date(byAdding: .day, value: -(hqMaxActivityWindowDays - 1), to: todayDate) ?? todayDate
            let latestAllowed = cal.date(byAdding: .day, value: 1, to: todayDate) ?? todayDate

            // Validate canonical yyyy-MM-dd keys and clamp to a bounded window around `now`
            // so corrupt historical/future dates (e.g. "0001-01-01", "9999-12-31", "zzzz")
            // can never freeze the main thread.
            let validDates: [(key: String, date: Date)] = seriesMap.keys.compactMap { key in
                guard key.count == 10, let d = fmt.date(from: key), fmt.string(from: d) == key else { return nil }
                let day = cal.startOfDay(for: d)
                guard day >= earliestAllowed, day <= latestAllowed else { return nil }
                return (key, day)
            }.sorted { $0.key < $1.key }

            if let first = validDates.first {
                var endKey = todayKey
                if let last = validDates.last, last.key > endKey { endKey = last.key }
                var series: [HQUsageDayOut] = []
                var allOut: Int64 = 0
                var peakOut: Int64 = 0
                var peakDate: String? = nil
                var activeDays = 0
                var daysKnown = 0
                var streak = 0
                var bestStreak = 0
                var cur = first.date
                while daysKnown <= hqMaxActivityWindowDays + 2 {
                    let k = fmt.string(from: cur)
                    if k > endKey { break }
                    daysKnown += 1
                    if let entry = seriesMap[k], entry.out > 0 {
                        series.append(entry)
                        allOut = hqSaturatingAdd(allOut, entry.out)
                        activeDays += 1
                        if entry.out > peakOut {
                            peakOut = entry.out
                            peakDate = k
                        }
                        streak += 1
                        if streak > bestStreak { bestStreak = streak }
                    } else if k != endKey {
                        streak = 0
                    }
                    guard let next = cal.date(byAdding: .day, value: 1, to: cur) else { break }
                    cur = next
                }
                scopedActivity = HQUsageActivity(
                    since: first.key, series: series, allOut: allOut, peakOut: peakOut,
                    peakDate: peakDate, streak: streak, bestStreak: bestStreak,
                    activeDays: activeDays, daysKnown: daysKnown
                )
            }
        }
        hist.days = (!scopedDays.isEmpty && weekOut > 0) ? scopedDays : []
        hist.todayOut = todayOut
        hist.weekOut = weekOut
        hist.todayIn = todayIn
        hist.weekIn = weekIn
        hist.byAgent = scopedByAgent
        hist.activity = scopedActivity
        out.history = hist
    }
    return out
}

func hqWindowPace(_ w: HQUsageWindow, zh: Bool, now: Date = Date()) -> HQWindowPaceInfo {
    let clamped = max(0, min(100, w.pctUsed))
    let leftPct = max(0, 100 - clamped)
    let span: Double = {
        switch w.kind {
        case "hour": return 3600
        case "session", "session-model": return 5 * 3600
        case "day": return 86400
        case "week", "week-all", "week-model": return 7 * 86400
        case "month": return 30 * 86400
        default:
            let n = w.label.lowercased()
            if n.contains("session") || n.contains("5h") { return 5 * 3600 }
            if n.contains("week") { return 7 * 86400 }
            return 0
        }
    }()
    guard span > 0, let unix = w.resetUnix, Double(unix) > now.timeIntervalSince1970 else {
        return HQWindowPaceInfo(leftPct: leftPct, elapsedPct: nil, aheadOfPace: false, label: "")
    }
    let rem = Double(unix) - now.timeIntervalSince1970
    guard rem <= span else {
        return HQWindowPaceInfo(leftPct: leftPct, elapsedPct: nil, aheadOfPace: false, label: "")
    }
    let elapsed = Int(max(0, min(100, ((span - rem) / span * 100).rounded())))
    let delta = clamped - elapsed
    let ahead = delta >= 15
    let verdict: String
    if ahead {
        verdict = zh ? "消耗快于时间进度" : "ahead of reset pace"
    } else if delta <= -10 {
        verdict = zh ? "余量充裕" : "comfortable headroom"
    } else {
        verdict = zh ? "节奏均衡" : "on pace"
    }
    let label = zh ? "周期已过 \(elapsed)% · \(verdict)" : "\(elapsed)% of window elapsed · \(verdict)"
    return HQWindowPaceInfo(leftPct: leftPct, elapsedPct: elapsed, aheadOfPace: ahead, label: label)
}

func hqContextCapacityCards(_ u: HQUsageReport, zh: Bool) -> [HQContextCapacityCard] {
    let names = hqAgentNameMap(u)
    var covered: Set<String> = ["claude", "codex", "dsh"]
    for src in u.sources ?? [] where (src.account ?? "unsupported") != "unsupported" {
        covered.insert(src.agent)
    }
    for w in u.limits?.windows ?? [] where w.stale != true {
        if let a = w.agent { covered.insert(a) }
    }
    for b in u.limits?.balances ?? [] { covered.insert(b.agent) }
    for g in u.limits?.unknown ?? [] { covered.insert(g.agent) }

    struct Acc { var sessions = 0; var rate = 0.0; var peakCtx = 0; var warn = false; var weekOut: Int64 = 0 }
    var byAgent: [String: Acc] = [:]
    for s in u.sessions ?? [] where !s.agentKey.isEmpty && !covered.contains(s.agentKey) {
        var cur = byAgent[s.agentKey] ?? Acc()
        cur.sessions += 1
        if s.rate.isFinite { cur.rate += s.rate }
        let c = hqSafeCtxPct(s.ctx)
        if c > cur.peakCtx { cur.peakCtx = c }
        if !(s.usageWarn ?? "").isEmpty { cur.warn = true }
        byAgent[s.agentKey] = cur
    }
    for h in u.history?.byAgent ?? [] where !h.agentKey.isEmpty && !covered.contains(h.agentKey) {
        if var cur = byAgent[h.agentKey] {
            cur.weekOut = h.weekOut
            byAgent[h.agentKey] = cur
        } else if h.weekOut > 0 {
            byAgent[h.agentKey] = Acc(weekOut: h.weekOut)
        }
    }
    let note = zh ? "上下文窗口容量 · 本地无订阅额度接口" : "Session context limit · no local account quota"
    return byAgent.map { key, d in
        HQContextCapacityCard(
            agent: key,
            name: names[key] ?? hqFallbackAgentNames[key] ?? key,
            sessions: d.sessions,
            liveRate: d.rate,
            peakCtxPct: d.peakCtx,
            hasWarn: d.warn,
            weekOut: d.weekOut,
            scopeNote: note
        )
    }.sorted { a, b in
        if a.sessions != b.sessions { return a.sessions > b.sessions }
        if a.weekOut != b.weekOut { return a.weekOut > b.weekOut }
        return a.name < b.name
    }
}

func hqBuildAgentComparison(_ u: HQUsageReport, zh: Bool, now: Date = Date()) -> HQAgentComparisonView? {
    let names = hqAgentNameMap(u)
    var keys = Set<String>()
    for h in u.history?.byAgent ?? [] where !h.agentKey.isEmpty { keys.insert(h.agentKey) }
    for w in u.limits?.windows ?? [] where w.stale != true {
        if let a = w.agent, !a.isEmpty { keys.insert(a) }
    }
    for s in u.sessions ?? [] where !s.agentKey.isEmpty { keys.insert(s.agentKey) }
    guard !keys.isEmpty else { return nil }

    let histBy: [String: HQUsageAgentHistory] = Dictionary(
        (u.history?.byAgent ?? [])
            .filter { !$0.agentKey.isEmpty }
            .map { ($0.agentKey, $0) },
        uniquingKeysWith: { lhs, rhs in
            let todayIn: Int64? = (lhs.todayIn != nil || rhs.todayIn != nil)
                ? hqSaturatingAdd(lhs.todayIn ?? 0, rhs.todayIn ?? 0)
                : nil
            let weekIn: Int64? = (lhs.weekIn != nil || rhs.weekIn != nil)
                ? hqSaturatingAdd(lhs.weekIn ?? 0, rhs.weekIn ?? 0)
                : nil
            let name = (lhs.agentName?.isEmpty == false) ? lhs.agentName : rhs.agentName
            return HQUsageAgentHistory(
                agentKey: lhs.agentKey,
                agentName: name,
                todayOut: hqSaturatingAdd(lhs.todayOut, rhs.todayOut),
                weekOut: hqSaturatingAdd(lhs.weekOut, rhs.weekOut),
                todayIn: todayIn,
                weekIn: weekIn
            )
        }
    )
    struct SessAcc { var count = 0; var rate = 0.0; var peakCtx = 0 }
    var sessBy: [String: SessAcc] = [:]
    for s in u.sessions ?? [] where !s.agentKey.isEmpty {
        var cur = sessBy[s.agentKey] ?? SessAcc()
        cur.count += 1
        if s.rate.isFinite { cur.rate += s.rate }
        let c = hqSafeCtxPct(s.ctx)
        if c > cur.peakCtx { cur.peakCtx = c }
        sessBy[s.agentKey] = cur
    }

    var quotaBy: [String: HQUsageWindow] = [:]
    for w in u.limits?.windows ?? [] where w.stale != true {
        guard let a = w.agent, !a.isEmpty else { continue }
        if let cur = quotaBy[a] {
            let isSess = hqIsSessionWindowKind(w.kind)
            let curIsSess = hqIsSessionWindowKind(cur.kind)
            if (!isSess && curIsSess) || (isSess == curIsSess && w.pctUsed > cur.pctUsed) {
                quotaBy[a] = w
            }
        } else {
            quotaBy[a] = w
        }
    }

    struct Raw {
        var agent: String
        var name: String
        var todayOut: Int64
        var weekOut: Int64
        var todayIn: Int64
        var weekIn: Int64
        var dailyAvgOut: Int64
        var todayVsAvgRatio: Double
        var ioRatio: Double
        var sessions: Int
        var liveRate: Double
        var peakCtxPct: Int
        var tightestQuotaPct: Int?
        var tightestQuotaLeftPct: Int?
        var window: HQUsageWindow?
    }

    var raws: [Raw] = keys.map { agent in
        let h = histBy[agent]
        let ss = sessBy[agent]
        let q = quotaBy[agent]
        let tOut = h?.todayOut ?? 0
        let wOut = h?.weekOut ?? 0
        let tIn = h?.todayIn ?? 0
        let wIn = h?.weekIn ?? 0
        let avg = Int64((Double(wOut) / 7.0).rounded())
        let ratio = avg > 0 ? Double(tOut) / Double(avg) : 0
        let io = (wOut > 0 && wIn > 0) ? Double(wIn) / Double(wOut) : 0
        return Raw(
            agent: agent,
            name: h?.agentName ?? names[agent] ?? hqFallbackAgentNames[agent] ?? agent,
            todayOut: tOut,
            weekOut: wOut,
            todayIn: tIn,
            weekIn: wIn,
            dailyAvgOut: avg,
            todayVsAvgRatio: ratio,
            ioRatio: io,
            sessions: ss?.count ?? 0,
            liveRate: ss?.rate ?? 0,
            peakCtxPct: ss?.peakCtx ?? 0,
            tightestQuotaPct: q?.pctUsed,
            tightestQuotaLeftPct: q.map { max(0, 100 - min(100, $0.pctUsed)) },
            window: q
        )
    }

    raws.sort { a, b in
        if a.weekOut != b.weekOut { return a.weekOut > b.weekOut }
        if a.todayOut != b.todayOut { return a.todayOut > b.todayOut }
        if (a.tightestQuotaPct ?? -1) != (b.tightestQuotaPct ?? -1) {
            return (a.tightestQuotaPct ?? -1) > (b.tightestQuotaPct ?? -1)
        }
        if a.sessions != b.sessions { return a.sessions > b.sessions }
        return a.name < b.name
    }

    let total7dOut = raws.reduce(Int64(0)) { hqSaturatingAdd($0, $1.weekOut) }
    let totalTodayOut = raws.reduce(Int64(0)) { hqSaturatingAdd($0, $1.todayOut) }
    let total7dIn = raws.reduce(Int64(0)) { hqSaturatingAdd($0, $1.weekIn) }

    let rows: [HQAgentComparisonRow] = raws.enumerated().map { idx, r in
        HQAgentComparisonRow(
            agent: r.agent,
            name: r.name,
            colorIndex: idx % hqCompareColorsLight.count,
            todayOut: r.todayOut,
            weekOut: r.weekOut,
            todayIn: r.todayIn,
            weekIn: r.weekIn,
            dailyAvgOut: r.dailyAvgOut,
            todayVsAvgRatio: r.todayVsAvgRatio,
            ioRatio: r.ioRatio,
            share7dPct: hqSafeSharePct(r.weekOut, total: total7dOut),
            shareTodayPct: hqSafeSharePct(r.todayOut, total: totalTodayOut),
            sessions: r.sessions,
            liveRate: r.liveRate,
            peakCtxPct: r.peakCtxPct,
            tightestQuotaPct: r.tightestQuotaPct,
            tightestQuotaLeftPct: r.tightestQuotaLeftPct
        )
    }

    var insights: [String] = []
    let with7d = rows.filter { $0.weekOut > 0 }
    let withToday = rows.filter { $0.todayOut > 0 }.sorted { $0.todayOut > $1.todayOut }
    if with7d.count >= 2 {
        let top7d = with7d[0]
        if let topToday = withToday.first, topToday.agent != top7d.agent {
            insights.append(
                zh
                    ? "主力切换：近 7 天 \(top7d.name) 占输出 \(top7d.share7dPct)%（\(hqCompactTok(top7d.weekOut))），今日主要由 \(topToday.name) 承担（\(topToday.shareTodayPct)% · \(hqCompactTok(topToday.todayOut))）。"
                    : "Workload shift: \(top7d.name) produced \(top7d.share7dPct)% of 7d output (\(hqCompactTok(top7d.weekOut))), while \(topToday.name) leads today (\(topToday.shareTodayPct)% · \(hqCompactTok(topToday.todayOut)))."
            )
        } else {
            let runner = with7d[1]
            insights.append(
                zh
                    ? "输出分布：\(top7d.name) 占近 7 天输出的 \(top7d.share7dPct)%（\(hqCompactTok(top7d.weekOut))），其次为 \(runner.name)（\(runner.share7dPct)% · \(hqCompactTok(runner.weekOut))）。"
                    : "Output split: \(top7d.name) accounts for \(top7d.share7dPct)% of 7d output (\(hqCompactTok(top7d.weekOut))), followed by \(runner.name) (\(runner.share7dPct)% · \(hqCompactTok(runner.weekOut)))."
            )
        }
    } else if with7d.count == 1, with7d[0].todayVsAvgRatio >= 1.35 {
        let solo = with7d[0]
        let mult = String(format: "%.1f", solo.todayVsAvgRatio)
        insights.append(
            zh
                ? "今日活跃度高于日均：\(solo.name) 今日输出 \(hqCompactTok(solo.todayOut))，约为近 7 日均值（\(hqCompactTok(solo.dailyAvgOut))/天）的 \(mult) 倍。"
                : "Above daily pace: \(solo.name) generated \(hqCompactTok(solo.todayOut)) today, \(mult)× its 7d daily average (\(hqCompactTok(solo.dailyAvgOut))/d)."
        )
    }

    let quotaRaws = raws.filter { $0.tightestQuotaPct != nil }
    if quotaRaws.count >= 2 {
        let byUsed = quotaRaws.sorted { ($0.tightestQuotaPct ?? 0) > ($1.tightestQuotaPct ?? 0) }
        if let tightest = byUsed.first, let roomiest = byUsed.last, tightest.agent != roomiest.agent {
            insights.append(
                zh
                    ? "额度余量对比：\(roomiest.name) 余量最充足（剩 \(roomiest.tightestQuotaLeftPct ?? 0)%），\(tightest.name) 当前已用 \(tightest.tightestQuotaPct ?? 0)%。"
                    : "Headroom comparison: \(roomiest.name) has the most quota remaining (\(roomiest.tightestQuotaLeftPct ?? 0)% left), while \(tightest.name) is at \(tightest.tightestQuotaPct ?? 0)% used."
            )
        }
    } else if let qRow = quotaRaws.first, let win = qRow.window {
        let pace = hqWindowPace(win, zh: zh, now: now)
        if !pace.label.isEmpty {
            insights.append(
                zh
                    ? "额度节奏：\(qRow.name) 剩余 \(pace.leftPct)%（\(pace.label)）。"
                    : "Quota pace: \(qRow.name) has \(pace.leftPct)% left (\(pace.label))."
            )
        }
    }

    let ctxSorted = rows.filter { $0.peakCtxPct > 0 || $0.liveRate > 0 }.sorted {
        if $0.peakCtxPct != $1.peakCtxPct { return $0.peakCtxPct > $1.peakCtxPct }
        return $0.liveRate > $1.liveRate
    }
    if let topCtx = ctxSorted.first, rows.count >= 2 || topCtx.peakCtxPct >= 60 {
        var parts: [String] = []
        if topCtx.peakCtxPct > 0 {
            parts.append(zh ? "\(topCtx.name) 峰值上下文最高（\(topCtx.peakCtxPct)%）" : "\(topCtx.name) holds the fullest session context (\(topCtx.peakCtxPct)%)")
        }
        if let fast = rows.filter({ $0.liveRate.isFinite && $0.liveRate > 0 }).max(by: { $0.liveRate < $1.liveRate }) {
            let clampedRate = Int64(min(Double(Int64.max / 2), fast.liveRate.rounded()))
            parts.append(zh ? "当前生成最快为 \(fast.name)（\(hqCompactTok(clampedRate))/m）" : "\(fast.name) is generating fastest (\(hqCompactTok(clampedRate))/m)")
        }
        if !parts.isEmpty {
            insights.append(zh ? "实时负载：\(parts.joined(separator: "；"))。" : "Live load: \(parts.joined(separator: "; ")).")
        }
    }

    return HQAgentComparisonView(
        rows: rows,
        total7dOut: total7dOut,
        totalTodayOut: totalTodayOut,
        total7dIn: total7dIn,
        insights: Array(insights.prefix(3))
    )
}
