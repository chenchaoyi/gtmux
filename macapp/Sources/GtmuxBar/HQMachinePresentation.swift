import Foundation

enum HQMachineSortField: String, CaseIterable, Equatable {
    case rss
    case cpu
    case pane
}

struct HQMachineMetricCard: Identifiable, Equatable {
    enum Kind: String, Equatable {
        case memory
        case disk
        case load
        case battery
    }

    let kind: Kind
    let title: String
    let subtitle: String
    let tone: HQRowTone
    /// Normalized fill level in [0, 1] for the card's thin capacity bar.
    let fillRatio: Double
    /// Recent normalized points in [0, 1] for an inline trend sparkline (>= 2 points to draw).
    let trend: [Double]

    var id: String { kind.rawValue }
}

struct HQMachineSummary: Equatable {
    let tone: HQRowTone
    let text: String
}

struct HQMachinePaneRow: Identifiable, Equatable {
    let pane: String
    let name: String
    let agent: Agent?
    let rss: Int
    let cpu: Double
    let procs: Int
    let topCmd: String?
    let topRSSMB: Int
    let procSummary: String?
    /// Relative share in [0, 1] compared against the heaviest row in the table.
    let rssShare: Double
    let cpuShare: Double
    let isIdleShell: Bool

    var id: String { pane }
}

struct HQMachineTableModel: Equatable {
    let activeRows: [HQMachinePaneRow]
    let idleShellRows: [HQMachinePaneRow]
    let totalRSSMB: Int
    let totalCPU: Double
    let agentCount: Int
    let activePaneCount: Int
    let formattedTotalRSS: String
}

struct HQMachineOrphanPresentation: Identifiable, Equatable {
    let pid: Int
    let comm: String
    let kind: String?
    let kindLabel: String?
    let rssMB: Int
    let cpu: Double
    let description: String
    /// Shell command safe to copy to the pasteboard (never executed automatically).
    let command: String
    let isSuggestedCommand: Bool

    var id: Int { pid }
}

/// Pure presentation rules for `HQMachineView`.
/// Kept framework-free so every formatting, tone, sorting, and localization rule is unit-tested.
enum HQMachinePresentation {
    static func cards(
        for m: ResourceReport.Machine,
        history: [ResourceReport.Sample] = [],
        zh: Bool
    ) -> [HQMachineMetricCard] {
        var out: [HQMachineMetricCard] = []

        let memFree = clampPercent(m.memFreePct ?? 0)
        let memUsedRatio = Double(100 - memFree) / 100.0
        let memTier = m.memTier ?? ""
        let memTrend = history.map { Double(100 - clampPercent($0.memFreePct)) / 100.0 }
        out.append(
            HQMachineMetricCard(
                kind: .memory,
                title: zh ? "内存 \(memFree)% 空闲" : "Memory \(memFree)% free",
                subtitle: memTierWord(memTier, zh: zh),
                tone: memTone(memTier, warnKey: m.warnKey ?? ""),
                fillRatio: memUsedRatio,
                trend: memTrend
            )
        )

        let diskUse = clampPercent(m.diskUsePct ?? 0)
        let diskFree = max(0, m.diskFreeGB ?? 0)
        let diskTrend = history.map { Double(clampPercent($0.diskUsePct)) / 100.0 }
        out.append(
            HQMachineMetricCard(
                kind: .disk,
                title: zh ? "磁盘 \(diskUse)% 已用" : "Disk \(diskUse)% used",
                subtitle: zh ? "剩 \(diskFree) GB" : "\(diskFree) GB free",
                tone: diskTone(m),
                fillRatio: Double(diskUse) / 100.0,
                trend: diskTrend
            )
        )

        let ratio = max(0, m.loadRatio ?? 0)
        let ncpu = max(0, m.ncpu ?? 0)
        let loadPct = Int((ratio * 100.0).rounded())
        let avgLoad = ratio * Double(ncpu)
        let loadTitle: String
        let loadSub: String
        if ncpu > 0 {
            loadTitle = zh ? "负载 \(loadPct)%" : "Load \(loadPct)%"
            loadSub = zh
                ? String(format: "%d 核 · 均载 %.1f", ncpu, avgLoad)
                : String(format: "%d cores · avg %.1f", ncpu, avgLoad)
        } else {
            loadTitle = zh
                ? String(format: "负载 %.2f", ratio)
                : String(format: "Load %.2f", ratio)
            loadSub = zh ? "系统均载" : "system load"
        }
        let loadTrend = history.map { min(1.0, max(0.0, $0.loadRatio)) }
        out.append(
            HQMachineMetricCard(
                kind: .load,
                title: loadTitle,
                subtitle: loadSub,
                tone: loadTone(m),
                fillRatio: min(1.0, max(0.0, ratio)),
                trend: loadTrend
            )
        )

        if let b = m.battery, b.present {
            let pct = clampPercent(b.percent)
            out.append(
                HQMachineMetricCard(
                    kind: .battery,
                    title: zh ? "电量 \(pct)%" : "Power \(pct)%",
                    subtitle: batterySubtitle(b, zh: zh),
                    tone: batteryTone(b, warnKey: m.warnKey ?? ""),
                    fillRatio: Double(pct) / 100.0,
                    trend: []
                )
            )
        }

        return out
    }

    /// Surfaces all simultaneously active resource conditions rather than only the core's first warn.
    static func summary(for m: ResourceReport.Machine, zh: Bool) -> HQMachineSummary {
        var parts: [String] = []
        var highestTone: HQRowTone = .plain

        let dTone = diskTone(m)
        if dTone != .plain {
            highestTone = maxTone(highestTone, dTone)
            let gb = max(0, m.diskFreeGB ?? 0)
            if dTone == .red {
                parts.append(zh ? "磁盘告急（剩 \(gb) GB）" : "disk critical (\(gb) GB free)")
            } else {
                parts.append(zh ? "磁盘偏低（剩 \(gb) GB）" : "disk low (\(gb) GB free)")
            }
        }

        let mTone = memTone(m.memTier ?? "", warnKey: m.warnKey ?? "")
        if mTone != .plain {
            highestTone = maxTone(highestTone, mTone)
            let free = clampPercent(m.memFreePct ?? 0)
            if mTone == .red {
                parts.append(zh ? "内存临界（\(free)% 空闲）" : "memory critical (\(free)% free)")
            } else {
                parts.append(zh ? "内存警戒（\(free)% 空闲）" : "memory warn (\(free)% free)")
            }
        }

        let lTone = loadTone(m)
        if lTone != .plain {
            highestTone = maxTone(highestTone, lTone)
            let pct = Int((max(0, m.loadRatio ?? 0) * 100.0).rounded())
            if lTone == .red {
                parts.append(zh ? "负载过载（\(pct)%）" : "load critical (\(pct)%)")
            } else {
                parts.append(zh ? "负载偏高（\(pct)%）" : "load high (\(pct)%)")
            }
        }

        if let b = m.battery, b.present {
            let bTone = batteryTone(b, warnKey: m.warnKey ?? "")
            if bTone != .plain {
                highestTone = maxTone(highestTone, bTone)
                let pct = clampPercent(b.percent)
                if bTone == .red {
                    parts.append(zh ? "电量告急（\(pct)%）" : "battery critical (\(pct)%)")
                } else {
                    parts.append(zh ? "电量偏低（\(pct)%）" : "battery low (\(pct)%)")
                }
            }
        }

        // Fallback to core's verbatim warning if an unrecognized warn string was reported.
        if parts.isEmpty, let w = m.warn, !w.isEmpty {
            let fallbackTone: HQRowTone = (m.tier ?? "") == "red" ? .red : .amber
            let prefix = fallbackTone == .red
                ? (zh ? "资源告警：" : "Critical resource warning: ")
                : (zh ? "资源提醒：" : "Resource warning: ")
            return HQMachineSummary(tone: fallbackTone, text: prefix + w)
        }

        if parts.isEmpty {
            return HQMachineSummary(
                tone: .plain,
                text: zh ? "资源状态正常" : "No resource warnings"
            )
        }

        let coreTierTone: HQRowTone = (m.tier ?? "") == "red" ? .red : .amber
        let finalTone = maxTone(highestTone, coreTierTone)
        let prefix = finalTone == .red
            ? (zh ? "资源告警：" : "Critical: ")
            : (zh ? "资源提醒：" : "Resource notice: ")
        let joined = parts.joined(separator: " · ")
        return HQMachineSummary(tone: finalTone, text: prefix + joined)
    }

    static func table(
        from report: ResourceReport,
        paneAgents: [String: Agent],
        paneNames: [String: String],
        sortBy: HQMachineSortField,
        ascending: Bool,
        zh: Bool
    ) -> HQMachineTableModel {
        let entries = report.agents ?? [:]
        var maxRSS = 0
        var maxCPU = 0.0
        var totalRSS = 0
        var totalCPU = 0.0
        var agentCount = 0

        struct RawRow {
            let pane: String
            let name: String
            let agent: Agent?
            let rss: Int
            let cpu: Double
            let procs: Int
            let topCmd: String?
            let topRSSMB: Int
            let isIdleShell: Bool
        }

        var rawActive: [RawRow] = []
        var rawIdleShell: [RawRow] = []

        for (pane, use) in entries {
            let matchedAgent = paneAgents[pane]
            let rss = max(0, use.rssMB)
            let cpu = max(0, use.cpu)
            let procs = max(0, use.procs ?? 0)
            let topCmd = use.topCmd?.trimmingCharacters(in: .whitespacesAndNewlines)
            let topRSSMB = max(0, use.topRSSMB ?? 0)
            totalRSS += rss
            totalCPU += cpu
            if rss > maxRSS { maxRSS = rss }
            if cpu > maxCPU { maxCPU = cpu }
            if matchedAgent != nil { agentCount += 1 }

            let fallbackName = paneNames[pane] ?? ""
            let resolvedName: String
            if let a = matchedAgent, !a.primary.isEmpty {
                resolvedName = a.primary
            } else if !fallbackName.isEmpty {
                resolvedName = fallbackName
            } else {
                resolvedName = zh ? "空闲终端" : "Idle shell"
            }

            let isIdleShell = (matchedAgent == nil && fallbackName.isEmpty && rss == 0 && cpu < 0.05)
            let row = RawRow(
                pane: pane,
                name: resolvedName,
                agent: matchedAgent,
                rss: rss,
                cpu: cpu,
                procs: procs,
                topCmd: (topCmd?.isEmpty == false) ? topCmd : nil,
                topRSSMB: topRSSMB,
                isIdleShell: isIdleShell
            )
            if isIdleShell {
                rawIdleShell.append(row)
            } else {
                rawActive.append(row)
            }
        }

        func toRow(_ r: RawRow) -> HQMachinePaneRow {
            HQMachinePaneRow(
                pane: r.pane,
                name: r.name,
                agent: r.agent,
                rss: r.rss,
                cpu: r.cpu,
                procs: r.procs,
                topCmd: r.topCmd,
                topRSSMB: r.topRSSMB,
                procSummary: formatProcSummary(procs: r.procs, topCmd: r.topCmd, topRSSMB: r.topRSSMB, zh: zh),
                rssShare: maxRSS > 0 ? Double(r.rss) / Double(maxRSS) : 0,
                cpuShare: maxCPU > 0 ? r.cpu / maxCPU : 0,
                isIdleShell: r.isIdleShell
            )
        }

        func sortRows(_ rows: [HQMachinePaneRow]) -> [HQMachinePaneRow] {
            rows.sorted { lhs, rhs in
                let cmp: Int
                switch sortBy {
                case .rss:
                    cmp = compare(lhs.rss, rhs.rss)
                case .cpu:
                    cmp = compare(lhs.cpu, rhs.cpu)
                case .pane:
                    cmp = comparePaneID(lhs.pane, rhs.pane)
                }
                if cmp != 0 {
                    return ascending ? (cmp < 0) : (cmp > 0)
                }
                if lhs.rss != rhs.rss { return lhs.rss > rhs.rss }
                return comparePaneID(lhs.pane, rhs.pane) < 0
            }
        }

        let activeRows = sortRows(rawActive.map(toRow))
        let idleShellRows = rawIdleShell.map(toRow).sorted { comparePaneID($0.pane, $1.pane) < 0 }

        return HQMachineTableModel(
            activeRows: activeRows,
            idleShellRows: idleShellRows,
            totalRSSMB: totalRSS,
            totalCPU: totalCPU,
            agentCount: agentCount,
            activePaneCount: activeRows.count,
            formattedTotalRSS: formatMemory(mb: totalRSS)
        )
    }

    static func orphan(_ o: ResourceReport.Orphan, zh: Bool) -> HQMachineOrphanPresentation {
        let rawHint = (o.hint ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let extractedCmd = extractBacktickCommand(from: rawHint)
        let command = extractedCmd ?? "kill \(o.pid)"
        let kind = o.kind?.trimmingCharacters(in: .whitespacesAndNewlines)
        let kindLabel = localizedKindLabel(kind, zh: zh)
        let description = localizedOrphanDescription(kind: kind, rawHint: rawHint, zh: zh)

        return HQMachineOrphanPresentation(
            pid: o.pid,
            comm: o.comm,
            kind: kind,
            kindLabel: kindLabel,
            rssMB: max(0, o.rssMB),
            cpu: max(0, o.cpu),
            description: description,
            command: command,
            isSuggestedCommand: extractedCmd != nil
        )
    }

    static func formatProcSummary(procs: Int, topCmd: String?, topRSSMB: Int, zh: Bool) -> String? {
        guard procs > 1 else { return nil }
        let countText = zh ? "\(procs) 个进程" : "\(procs) procs"
        guard let cmd = topCmd, !cmd.isEmpty else { return countText }
        if topRSSMB > 0 {
            return "\(countText) · \(cmd) \(formatMemory(mb: topRSSMB))"
        }
        return "\(countText) · \(cmd)"
    }

    static func formatMemory(mb: Int) -> String {
        let clamped = max(0, mb)
        if clamped >= 1024 {
            return String(format: "%.2f GB", Double(clamped) / 1024.0)
        }
        return "\(clamped) MB"
    }

    static func formatAge(since date: Date?, now: Date = Date(), zh: Bool) -> String? {
        guard let date else { return nil }
        let sec = max(0, Int(now.timeIntervalSince(date)))
        if sec < 5 {
            return zh ? "刚刚更新" : "Updated just now"
        }
        if sec < 60 {
            return zh ? "\(sec)秒前更新" : "Updated \(sec)s ago"
        }
        let min = sec / 60
        return zh ? "\(min)分钟前更新" : "Updated \(min)m ago"
    }

    // MARK: - Helpers

    private static func clampPercent(_ v: Int) -> Int {
        min(100, max(0, v))
    }

    private static func maxTone(_ a: HQRowTone, _ b: HQRowTone) -> HQRowTone {
        if a == .red || b == .red { return .red }
        if a == .amber || b == .amber { return .amber }
        return .plain
    }

    private static func memTierWord(_ tier: String, zh: Bool) -> String {
        switch tier {
        case "critical": return zh ? "压力：临界" : "pressure: critical"
        case "warn": return zh ? "压力：警戒" : "pressure: warn"
        default: return zh ? "压力：正常" : "pressure: normal"
        }
    }

    private static func memTone(_ memTier: String, warnKey: String) -> HQRowTone {
        if memTier == "critical" || warnKey == "memory-critical" { return .red }
        if memTier == "warn" || warnKey == "memory-warn" { return .amber }
        return .plain
    }

    private static func diskTone(_ m: ResourceReport.Machine) -> HQRowTone {
        let key = m.warnKey ?? ""
        if key == "disk-critical" { return .red }
        if key == "disk-low" { return .amber }
        // Fallback for older serve builds that omit warn_key.
        let warn = (m.warn ?? "").lowercased()
        if warn.hasPrefix("disk") || warn.hasPrefix("磁盘") {
            return (m.tier ?? "") == "red" ? .red : .amber
        }
        return .plain
    }

    private static func loadTone(_ m: ResourceReport.Machine) -> HQRowTone {
        let key = m.warnKey ?? ""
        if key == "load-critical" { return .red }
        if key == "load-high" { return .amber }
        let warn = (m.warn ?? "").lowercased()
        if warn.hasPrefix("load") || warn.hasPrefix("负载") {
            return (m.tier ?? "") == "red" ? .red : .amber
        }
        return .plain
    }

    private static func batteryTone(_ b: ResourceReport.Battery, warnKey: String) -> HQRowTone {
        if warnKey == "battery-critical" { return .red }
        if warnKey == "battery-low" { return .amber }
        if !b.onAC {
            if b.percent <= 10 { return .red }
            if b.percent <= 20 { return .amber }
        }
        return .plain
    }

    private static func batterySubtitle(_ b: ResourceReport.Battery, zh: Bool) -> String {
        let state = (b.state ?? "").lowercased()
        let timeLeft = (b.timeLeft ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        if b.onAC {
            if state.contains("charged") || b.percent >= 100 {
                return zh ? "电源 · 已充满" : "AC · charged"
            }
            if !timeLeft.isEmpty {
                return zh ? "充电中 · \(timeLeft)" : "charging · \(timeLeft)"
            }
            return zh ? "电源供电" : "AC power"
        }
        if !timeLeft.isEmpty {
            return zh ? "电池 · 剩余 \(timeLeft)" : "battery · \(timeLeft) left"
        }
        return zh ? "电池供电" : "on battery"
    }

    private static func localizedKindLabel(_ kind: String?, zh: Bool) -> String? {
        guard let kind, !kind.isEmpty else { return nil }
        switch kind {
        case "simulator": return zh ? "模拟器" : "simulator"
        case "dev-server": return zh ? "开发服务" : "dev-server"
        default: return kind
        }
    }

    private static func localizedOrphanDescription(kind: String?, rawHint: String, zh: Bool) -> String {
        switch kind {
        case "simulator":
            return zh ? "残留的 iOS 模拟器运行时，可安全关闭释放资源" : "Leftover iOS Simulator runtime; safe to shut down"
        case "dev-server":
            return zh ? "无关联会话的后台开发服务进程" : "Orphaned dev-server process with no live session"
        default:
            if rawHint.isEmpty {
                return zh ? "无活跃会话关联的高占用进程" : "Process not owned by any live agent pane"
            }
            return stripBackticksAndCommandTail(rawHint)
        }
    }

    private static func extractBacktickCommand(from text: String) -> String? {
        guard let first = text.firstIndex(of: "`") else { return nil }
        let afterFirst = text.index(after: first)
        guard let second = text[afterFirst...].firstIndex(of: "`") else { return nil }
        let cmd = text[afterFirst..<second].trimmingCharacters(in: .whitespacesAndNewlines)
        return cmd.isEmpty ? nil : cmd
    }

    private static func stripBackticksAndCommandTail(_ text: String) -> String {
        if let dashRange = text.range(of: " — `") ?? text.range(of: " - `") {
            let head = text[..<dashRange.lowerBound].trimmingCharacters(in: .whitespacesAndNewlines)
            if !head.isEmpty { return head }
        }
        return text.replacingOccurrences(of: "`", with: "")
    }

    private static func compare<T: Comparable>(_ a: T, _ b: T) -> Int {
        if a < b { return -1 }
        if a > b { return 1 }
        return 0
    }

    private static func comparePaneID(_ a: String, _ b: String) -> Int {
        let na = Int(a.dropFirst())
        let nb = Int(b.dropFirst())
        if let na, let nb, na != nb {
            return na < nb ? -1 : 1
        }
        return compare(a, b)
    }
}
