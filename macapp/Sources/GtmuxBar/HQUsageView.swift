import SwiftUI

final class HQUsageNavigation: ObservableObject {
    static let hiddenAgentsDefaultsKey = "gtmux.usage.hiddenAgents.v1"

    private let defaults: UserDefaults

    @Published var mode = 0
    @Published var picked = ""
    @Published var compareMetric: HQCompareMetric = .weekOut
    @Published var focusedAgents: Set<String> = []
    @Published var pickerOpen = false
    @Published var hiddenAgents: Set<String> {
        didSet {
            let sorted = hiddenAgents.sorted()
            if sorted.isEmpty {
                defaults.removeObject(forKey: Self.hiddenAgentsDefaultsKey)
            } else {
                defaults.set(sorted, forKey: Self.hiddenAgentsDefaultsKey)
            }
        }
    }

    init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        let saved = defaults.stringArray(forKey: Self.hiddenAgentsDefaultsKey) ?? []
        self.hiddenAgents = Set(saved)
    }

    func toggleHidden(_ key: String, allChoices: [HQUsageAgentChoice]) {
        if hiddenAgents.contains(key) {
            hiddenAgents.remove(key)
        } else {
            let remaining = allChoices.filter { !hiddenAgents.contains($0.key) && $0.key != key }
            guard !remaining.isEmpty else { return }
            hiddenAgents.insert(key)
            focusedAgents.remove(key)
        }
    }

    func toggleFocus(_ key: String) {
        if focusedAgents.contains(key) {
            focusedAgents.remove(key)
        } else {
            focusedAgents.insert(key)
        }
    }
}

func hqFormatUsageBurnRate(_ rate: Double) -> String {
    "\(hqCompactTok(Int64(rate.rounded())))/m"
}

struct HQUsageView: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var store: HQResourceStore
    @ObservedObject var navigation: HQUsageNavigation
    @Environment(\.colorScheme) private var scheme
    private var zh: Bool { l10n.lang == "zh" }
    var body: some View { usageBody(Theme.Palette.of(scheme)) }

    @ViewBuilder private func usageBody(_ p: Theme.Palette) -> some View {
        if let raw = store.usage {
            let allChoices = hqDiscoverUsageAgents(raw)
            let visibleChoices = allChoices.filter { !navigation.hiddenAgents.contains($0.key) }
            let activeFocus = navigation.focusedAgents.filter { key in
                !navigation.hiddenAgents.contains(key) && allChoices.contains(where: { $0.key == key })
            }
            let allowed: Set<String>? = {
                if !activeFocus.isEmpty { return activeFocus }
                if !navigation.hiddenAgents.isEmpty && !allChoices.isEmpty {
                    return Set(visibleChoices.map(\.key))
                }
                return nil
            }()
            let u = hqFilterUsageReport(raw, allowed: allowed)
            let comparison = hqBuildAgentComparison(u, zh: zh)

            ScrollView {
                VStack(alignment: .leading, spacing: 12) {
                    if allChoices.count >= 2 || !navigation.hiddenAgents.isEmpty {
                        scopeHeader(allChoices: allChoices, visibleChoices: visibleChoices, activeFocus: activeFocus, p: p)
                    }
                    HQUsageAccounts(l10n: l10n, report: u)
                    if let h = u.history, let days = h.days, !days.isEmpty {
                        Divider()
                        Text(l10n.tr("Output tokens", "输出 Token")).font(HQTypography.rowTitle).foregroundStyle(p.fg)
                        usageTokens(h, days, comparison: comparison, p: p)
                    } else if let comp = comparison, comp.rows.count > 1 {
                        Divider()
                        usageComparisonCard(comp, p: p)
                    }
                    usageBurn(u, p)
                }
                .padding(14)
                .frame(maxWidth: 960, alignment: .leading)
                .frame(maxWidth: .infinity)
            }
        } else {
            HQResourceEmpty(l10n.tr("Reading usage…", "正在读取用量…"), p)
        }
    }

    @ViewBuilder private func scopeHeader(
        allChoices: [HQUsageAgentChoice],
        visibleChoices: [HQUsageAgentChoice],
        activeFocus: Set<String>,
        p: Theme.Palette
    ) -> some View {
        let chipPool: [HQUsageAgentChoice] = {
            let withData = visibleChoices.filter(\.hasData)
            return withData.isEmpty ? visibleChoices : withData
        }()

        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 6) {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        scopePill(
                            agentKey: nil,
                            label: l10n.tr("All", "全部"),
                            meta: nil,
                            warned: false,
                            selected: activeFocus.isEmpty,
                            p: p
                        ) {
                            navigation.focusedAgents.removeAll()
                        }
                        ForEach(chipPool) { choice in
                            scopePill(
                                agentKey: choice.key,
                                label: choice.name,
                                meta: choice.tightestPct.map { "\($0)%" },
                                warned: choice.warned,
                                selected: activeFocus.contains(choice.key),
                                p: p
                            ) {
                                navigation.toggleFocus(choice.key)
                            }
                        }
                    }
                }
                Spacer(minLength: 4)
                Button {
                    navigation.pickerOpen.toggle()
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "slider.horizontal.3")
                            .font(.system(size: 12, weight: .medium))
                        Text(navigation.hiddenAgents.isEmpty
                             ? l10n.tr("Agents", "选择 Agent")
                             : l10n.tr("Agents (\(visibleChoices.count)/\(allChoices.count))", "筛选 (\(visibleChoices.count)/\(allChoices.count))"))
                            .font(HQTypography.caption)
                    }
                    .padding(.horizontal, 10).padding(.vertical, 5)
                    .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(navigation.pickerOpen ? p.rowSelected : p.rowSelected.opacity(0.35)))
                    .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("usage-agent-picker-toggle")
            }

            if navigation.pickerOpen {
                let accentBlue = scheme == .dark ? Theme.Quota.blueDark : Theme.Quota.blueLight
                VStack(alignment: .leading, spacing: 6) {
                    HStack(spacing: 10) {
                        Text(l10n.tr("Displayed agents", "选择展示的 Agent"))
                            .font(HQTypography.rowTitle).foregroundStyle(p.fg)
                        Spacer()
                        Button(l10n.tr("With data", "仅选有数据")) {
                            let withoutData = allChoices.filter { !$0.hasData }.map(\.key)
                            if withoutData.count < allChoices.count {
                                navigation.hiddenAgents = Set(withoutData)
                                navigation.focusedAgents.removeAll()
                            }
                        }
                        .buttonStyle(.plain)
                        .font(HQTypography.caption)
                        .foregroundStyle(accentBlue)

                        Button(l10n.tr("All", "全选")) {
                            navigation.hiddenAgents.removeAll()
                            navigation.focusedAgents.removeAll()
                        }
                        .buttonStyle(.plain)
                        .font(HQTypography.caption)
                        .foregroundStyle(accentBlue)
                    }

                    VStack(spacing: 0) {
                        ForEach(Array(allChoices.enumerated()), id: \.element.id) { idx, c in
                            let checked = !navigation.hiddenAgents.contains(c.key)
                            Button {
                                navigation.toggleHidden(c.key, allChoices: allChoices)
                            } label: {
                                HStack(spacing: 8) {
                                    Image(systemName: checked ? "checkmark.square.fill" : "square")
                                        .font(.system(size: 14, weight: .medium))
                                        .foregroundStyle(checked ? accentBlue : p.fg3)
                                    HQUsageAgentIcon(agentKey: c.key, name: c.name, size: 16)
                                    Text(c.name).font(HQTypography.body).foregroundStyle(p.fg)
                                    Spacer()
                                    if c.weekOut > 0 {
                                        Text(hqCompactTok(c.weekOut)).font(HQTypography.code).foregroundStyle(p.fg2)
                                    } else if let pct = c.tightestPct {
                                        Text("\(pct)%").font(HQTypography.code).foregroundStyle(p.fg2)
                                    }
                                }
                                .padding(.vertical, 6)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            .overlay(alignment: .top) {
                                if idx > 0 { Divider().overlay(p.divider) }
                            }
                        }
                    }
                }
                .padding(12)
                .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(p.rowSelected.opacity(0.3)))
                .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
            }
        }
    }

    private func scopePill(agentKey: String?, label: String, meta: String?, warned: Bool, selected: Bool, p: Theme.Palette, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 5) {
                if let agentKey {
                    HQUsageAgentIcon(agentKey: agentKey, name: label, size: 16)
                }
                Text(label).font(HQTypography.caption).foregroundStyle(selected ? p.fg : p.fg2)
                if let meta {
                    Text(meta).font(HQTypography.code).foregroundStyle(warned ? Theme.Status.errored : p.fg3)
                }
            }
            .padding(.horizontal, 10).padding(.vertical, 5)
            .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(selected ? p.rowSelected : p.rowSelected.opacity(0.28)))
            .overlay(RoundedRectangle(cornerRadius: 14, style: .continuous).strokeBorder(selected ? p.fg3 : p.divider, lineWidth: 1))
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder private func usageTokens(
        _ h: HQUsageHistory, _ days: [HQUsageDay], comparison: HQAgentComparisonView?, p: Theme.Palette
    ) -> some View {
        if let grid = hqActivity(h, weeks: 44, today: Date(), zh: zh) {
            usageActivity(h, grid, comparison: comparison, p: p)
        } else {
            usageDayBars(h, days, comparison: comparison, p: p)
        }
    }

    @ViewBuilder private func usageActivity(
        _ h: HQUsageHistory, _ grid: HQActivityGrid, comparison: HQAgentComparisonView?, p: Theme.Palette
    ) -> some View {
        let ramp = (scheme == .dark ? hqActivityRampDark : hqActivityRampLight).map {
            Color(hex: $0)
        }
        let todayKey = grid.rows.flatMap { $0 }.first { $0.today }?.date ?? ""
        let readout = hqDayReadout(
            h, date: navigation.picked.isEmpty ? todayKey : navigation.picked, zh: zh)
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline, spacing: 18) {
                ForEach(Array(grid.figs.enumerated()), id: \.offset) { _, f in
                    VStack(alignment: .leading, spacing: 1) {
                        Text(f.0).font(HQTypography.title).foregroundStyle(p.fg)
                        Text(f.1).font(HQTypography.caption).foregroundStyle(p.fg3)
                    }
                }
                Spacer()
                Picker("", selection: $navigation.mode) {
                    Text(l10n.tr("daily", "按天")).tag(0)
                    Text(l10n.tr("weekly", "按周")).tag(1)
                    Text(l10n.tr("cumulative", "累计")).tag(2)
                }
                .pickerStyle(.segmented).labelsHidden().frame(width: 200)
            }
            HStack(spacing: 12) {
                ForEach(grid.stats, id: \.self) { s in
                    Text(s).font(HQTypography.caption).foregroundStyle(p.fg2)
                }
                Spacer()
                Text(grid.range).font(HQTypography.caption).foregroundStyle(p.fg3)
            }
            if navigation.mode == 0 {
                VStack(alignment: .leading, spacing: 3) {
                    ScrollView(.horizontal, showsIndicators: true) {
                        VStack(alignment: .leading, spacing: 3) {
                            ZStack(alignment: .topLeading) {
                                ForEach(Array(grid.months.enumerated()), id: \.offset) { _, m in
                                    Text(m.1).font(HQTypography.caption).foregroundStyle(p.fg3).offset(
                                        x: CGFloat(26 + m.0 * 14))
                                }
                            }
                            .frame(height: 13, alignment: .topLeading)
                            ForEach(Array(grid.rows.enumerated()), id: \.offset) { ri, row in
                                HStack(spacing: 3) {
                                    Text(grid.rowLabels[ri]).font(HQTypography.caption).foregroundStyle(p.fg3)
                                        .lineLimit(1).minimumScaleFactor(0.75).frame(
                                        width: 23, alignment: .trailing)
                                    ForEach(Array(row.enumerated()), id: \.offset) { _, c in
                                        if c.level < 0 {
                                            Color.clear.frame(width: 11, height: 11)
                                        } else {
                                            let ringed = navigation.picked.isEmpty ? c.today : navigation.picked == c.date
                                            RoundedRectangle(cornerRadius: 2.5, style: .continuous)
                                                .fill(ramp[c.level])
                                                .overlay(
                                                    RoundedRectangle(cornerRadius: 2.5, style: .continuous)
                                                        .strokeBorder(ringed ? (scheme == .dark ? Color.black : Color.white) : .clear, lineWidth: 1.75)
                                                )
                                                .overlay(
                                                    RoundedRectangle(cornerRadius: 2.5, style: .continuous).stroke(
                                                        ringed ? p.fg : .clear,
                                                        lineWidth: 1.5
                                                    )
                                                )
                                                .frame(width: 11, height: 11)
                                                .help("\(c.date) · \(hqCompactTok(c.out))")
                                                .onTapGesture { navigation.picked = c.date }
                                        }
                                    }
                                }
                            }
                        }
                        .padding(.bottom, 2)
                    }
                    HStack(spacing: 4) {
                        ForEach(ramp.indices, id: \.self) { i in
                            VStack(spacing: 4) {
                                RoundedRectangle(cornerRadius: 2).fill(ramp[i]).frame(height: 6)
                                Text(hqActivityLabels[i]).font(HQTypography.caption).foregroundStyle(p.fg2)
                            }
                        }
                    }
                    .frame(maxWidth: CGFloat(grid.rows[0].count * 14 - 3))
                    .padding(.top, 4).padding(.leading, 26)
                    Text(readout).font(HQTypography.code).foregroundStyle(p.fg2)
                        .fixedSize(horizontal: false, vertical: true).padding(.top, 4).padding(.leading, 26)
                }
            } else if navigation.mode == 1 {
                VStack(alignment: .leading, spacing: 3) {
                    HStack(alignment: .bottom, spacing: 3) {
                        ForEach(Array(grid.weekBars.enumerated()), id: \.offset) { _, b in
                            RoundedRectangle(cornerRadius: 2, style: .continuous)
                                .fill(ramp[b.level])
                                .overlay(
                                    RoundedRectangle(cornerRadius: 2, style: .continuous).stroke(
                                        b.current ? p.fg2 : .clear, lineWidth: 1.5)
                                )
                                .frame(height: max(2, 60 * b.frac))
                                .frame(maxWidth: .infinity)
                                .help("\(b.start) · \(hqCompactTok(b.out))")
                        }
                    }
                    .frame(height: 64)
                    HStack(spacing: 3) {
                        ForEach(Array(grid.weekBars.enumerated()), id: \.offset) { _, b in
                            Text(b.month.isEmpty ? " " : b.month).font(.system(size: 9)).foregroundStyle(p.fg3)
                                .lineLimit(1).frame(maxWidth: .infinity)
                        }
                    }
                    if let top = grid.weekBars.max(by: { $0.out < $1.out }) {
                        Text(
                            l10n.tr(
                                "the week of \(top.start) was the highest · \(hqCompactTok(top.out)) · the ringed bar is this week, still running",
                                "\(top.start) 那周最高 · \(hqCompactTok(top.out)) · 描边的是本周，还没过完")
                        )
                        .font(HQTypography.caption).foregroundStyle(p.fg2).lineLimit(1).padding(.top, 4)
                    }
                }
            } else {
                VStack(alignment: .leading, spacing: 4) {
                    GeometryReader { g in
                        Path { path in
                            let n = grid.cumulative.count
                            guard n > 1 else { return }
                            for (i, v) in grid.cumulative.enumerated() {
                                let pt = CGPoint(
                                    x: g.size.width * CGFloat(i) / CGFloat(n - 1), y: g.size.height * (1 - CGFloat(v))
                                )
                                if i == 0 { path.move(to: pt) } else { path.addLine(to: pt) }
                            }
                        }
                        .stroke(ramp[4], style: StrokeStyle(lineWidth: 2, lineCap: .round, lineJoin: .round))
                    }
                    .frame(height: 64)
                    HStack {
                        Text(grid.range).font(HQTypography.caption).foregroundStyle(p.fg3)
                        Spacer()
                        Text(grid.cumulativeLabel).font(HQTypography.rowTitle).foregroundStyle(
                            p.fg)
                    }
                }
            }
            if let comparison {
                usageComparisonCard(comparison, p: p)
            }
        }
    }

    @ViewBuilder private func usageComparisonCard(_ comp: HQAgentComparisonView, p: Theme.Palette) -> some View {
        let paletteHex = scheme == .dark ? hqCompareColorsDark : hqCompareColorsLight
        let metric = navigation.compareMetric
        let valueOf: (HQAgentComparisonRow) -> Double = { r in
            switch metric {
            case .todayOut: return Double(r.todayOut)
            case .io: return Double(r.weekIn)
            case .capacity:
                return Double(min(100, max(0, r.tightestQuotaPct ?? r.peakCtxPct)))
            case .weekOut: return Double(r.weekOut)
            }
        }
        let sorted = comp.rows.sorted { a, b in
            let va = valueOf(a), vb = valueOf(b)
            if va != vb { return va > vb }
            return a.name < b.name
        }
        let maxVal = sorted.map(valueOf).max() ?? 0
        let sumShare: Double = {
            switch metric {
            case .todayOut: return Double(comp.totalTodayOut)
            case .io: return Double(comp.total7dIn)
            default: return Double(comp.total7dOut)
            }
        }()

        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .center) {
                Text(l10n.tr("Agent comparison", "Agent 横向对比"))
                    .font(HQTypography.rowTitle).foregroundStyle(p.fg)
                Spacer()
                Picker("", selection: $navigation.compareMetric) {
                    Text(l10n.tr("7d output", "近 7 天")).tag(HQCompareMetric.weekOut)
                    Text(l10n.tr("Today", "今日")).tag(HQCompareMetric.todayOut)
                    Text(l10n.tr("Input / I-O", "输入比")).tag(HQCompareMetric.io)
                    Text(l10n.tr("Limits & ctx", "额度与上下文")).tag(HQCompareMetric.capacity)
                }
                .pickerStyle(.segmented).labelsHidden().frame(width: 300)
            }

            if metric != .capacity, sumShare > 0, sorted.count > 1 {
                GeometryReader { g in
                    let segments = sorted.filter { valueOf($0) > 0 }
                    let available = max(0, g.size.width - CGFloat(max(0, segments.count - 1)) * 2)
                    HStack(spacing: 2) {
                        ForEach(segments) { r in
                            let frac = valueOf(r) / sumShare
                            RoundedRectangle(cornerRadius: 2, style: .continuous)
                                .fill(Color(hex: paletteHex[r.colorIndex % paletteHex.count]))
                                .frame(width: available * CGFloat(frac))
                        }
                    }
                }
                .frame(height: 8)
            }

            HStack {
                Text(l10n.tr("By agent", "按 Agent 统计"))
                Spacer()
                Text(metric == .io ? l10n.tr("Today in", "今日输入") : l10n.tr("Today", "今天"))
                    .frame(width: 96, alignment: .trailing)
                Text(metric == .io ? l10n.tr("7d in", "近 7 天输入") : l10n.tr("Last 7 days", "近 7 天"))
                    .frame(width: 104, alignment: .trailing)
            }
            .font(HQTypography.caption).foregroundStyle(p.fg3)

            ForEach(sorted) { r in
                let barColor = Color(hex: paletteHex[r.colorIndex % paletteHex.count])
                let val = valueOf(r)
                let barFrac = metric == .capacity ? min(1.0, val / 100.0) : (maxVal > 0 ? min(1.0, val / maxVal) : 0)
                let sharePct: Int = {
                    if metric == .todayOut { return r.shareTodayPct }
                    if metric == .io, comp.total7dIn > 0 {
                        return Int((Double(r.weekIn) / Double(comp.total7dIn) * 100).rounded())
                    }
                    return r.share7dPct
                }()

                VStack(alignment: .leading, spacing: 4) {
                    HStack(spacing: 6) {
                        Circle().fill(barColor).frame(width: 7, height: 7)
                        HQUsageAgentIcon(agentKey: r.agent, name: r.name, size: 16)
                        Text(r.name).font(HQTypography.caption).foregroundStyle(p.fg)
                        if metric != .capacity, sumShare > 0, sorted.count > 1 {
                            Text("\(sharePct)%").font(HQTypography.code).foregroundStyle(p.fg3)
                        }
                        Spacer()
                        Text(hqCompactTok(metric == .io ? r.todayIn : r.todayOut))
                            .font(HQTypography.code).foregroundStyle(p.fg2)
                            .frame(width: 96, alignment: .trailing)
                        Text(hqCompactTok(metric == .io ? r.weekIn : r.weekOut))
                            .font(HQTypography.code).foregroundStyle(p.fg)
                            .frame(width: 104, alignment: .trailing)
                    }
                    GeometryReader { g in
                        ZStack(alignment: .leading) {
                            Capsule().fill(p.divider)
                            if barFrac > 0 {
                                Capsule().fill(barColor)
                                    .frame(width: g.size.width * CGFloat(barFrac))
                            }
                        }
                    }.frame(height: 5)
                    let meta = comparisonMeta(r, metric: metric)
                    if !meta.isEmpty {
                        Text(meta).font(HQTypography.caption).foregroundStyle(p.fg3)
                    }
                }
                .padding(.vertical, 2)
            }

            if !comp.insights.isEmpty {
                VStack(alignment: .leading, spacing: 4) {
                    Text(l10n.tr("Comparative takeaways", "对比分析摘要"))
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(p.fg2)
                    ForEach(Array(comp.insights.enumerated()), id: \.offset) { _, item in
                        HStack(alignment: .top, spacing: 6) {
                            Text("•").foregroundStyle(p.fg3)
                            Text(item).foregroundStyle(p.fg2)
                        }
                        .font(HQTypography.caption)
                    }
                }
                .padding(10)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(RoundedRectangle(cornerRadius: 8, style: .continuous).fill(p.rowSelected.opacity(0.45)))
                .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).strokeBorder(p.divider, lineWidth: 0.5))
            }
        }
        .padding(12)
        .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(p.rowSelected.opacity(0.24)))
        .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
        .padding(.top, 6)
    }

    private func comparisonMeta(_ r: HQAgentComparisonRow, metric: HQCompareMetric) -> String {
        var parts: [String] = []
        switch metric {
        case .io:
            parts.append("\(l10n.tr("7d in", "7日输入")) \(hqCompactTok(r.weekIn))")
            if r.ioRatio > 0 {
                parts.append(String(format: "%.1f× %@", r.ioRatio, l10n.tr("in/out", "输入/输出")))
            }
        case .capacity:
            if let q = r.tightestQuotaPct, let left = r.tightestQuotaLeftPct {
                parts.append(l10n.tr("Quota \(q)% used (\(left)% left)", "额度已用 \(q)%（剩 \(left)%）"))
            } else {
                parts.append(l10n.tr("No local quota API", "无本地订阅额度"))
            }
            if r.peakCtxPct > 0 { parts.append("\(l10n.tr("Peak ctx", "峰值上下文")) \(r.peakCtxPct)%") }
            if r.liveRate > 0 { parts.append("\(hqCompactTok(Int64(r.liveRate.rounded())))/m") }
        default:
            if r.dailyAvgOut > 0 {
                parts.append("\(l10n.tr("Avg", "日均")) \(hqCompactTok(r.dailyAvgOut))/\(l10n.tr("d", "天"))")
            }
            if r.todayVsAvgRatio >= 1.25 {
                parts.append(String(format: "%.1f× %@", r.todayVsAvgRatio, l10n.tr("7d avg", "高于日均")))
            }
            if let left = r.tightestQuotaLeftPct {
                parts.append(l10n.tr("Quota \(left)% left", "额度剩 \(left)%"))
            } else if r.peakCtxPct > 0 {
                parts.append("\(l10n.tr("Peak ctx", "峰值上下文")) \(r.peakCtxPct)%")
            }
        }
        return parts.joined(separator: " · ")
    }

    @ViewBuilder private func usageDayBars(
        _ h: HQUsageHistory, _ days: [HQUsageDay], comparison: HQAgentComparisonView?, p: Theme.Palette
    ) -> some View {
        let bars = hqDayBars(days, zh: zh)
        let today = h.todayOut ?? days.last?.out ?? 0
        let week = h.weekOut ?? days.reduce(0) { $0 + $1.out }
        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .firstTextBaseline, spacing: 18) {
                VStack(alignment: .leading, spacing: 1) {
                    Text(hqCompactTok(today)).font(HQTypography.title).foregroundStyle(p.fg)
                    Text(l10n.tr("today", "今天")).font(HQTypography.caption).foregroundStyle(p.fg3)
                }
                VStack(alignment: .leading, spacing: 1) {
                    Text(hqCompactTok(week)).font(HQTypography.title).foregroundStyle(p.fg)
                    Text(l10n.tr("last 7 days", "近 7 天")).font(HQTypography.caption).foregroundStyle(p.fg3)
                }
                Spacer()
                Text(l10n.tr("Output tokens", "输出 Token"))
                    .font(HQTypography.caption).foregroundStyle(p.fg3)
            }
            HStack(alignment: .bottom, spacing: 8) {
                ForEach(Array(bars.enumerated()), id: \.offset) { _, b in
                    VStack(spacing: 3) {
                        Text(b.labelled ? hqCompactTok(b.out) : " ")
                            .font(HQTypography.code).foregroundStyle(b.today ? p.fg : p.fg2)
                        RoundedRectangle(cornerRadius: 2, style: .continuous)
                            .fill(b.today ? p.fg2 : p.fg3.opacity(0.55))
                            .frame(height: max(2, 56 * b.frac))
                            .frame(maxWidth: .infinity)
                            .help("\(b.date) · \(hqCompactTok(b.out))")
                        Text(b.weekday).font(HQTypography.caption).foregroundStyle(b.today ? p.fg : p.fg3)
                    }
                }
            }
            .frame(height: 84)
            if let comparison {
                usageComparisonCard(comparison, p: p)
            }
        }
    }

    @ViewBuilder private func usageBurn(_ u: HQUsageReport, _ p: Theme.Palette) -> some View {
        Divider()
        let ranked = (u.sessions ?? []).sorted { a, b in
            let aw = (a.usageWarn ?? "").isEmpty ? 0 : 1
            let bw = (b.usageWarn ?? "").isEmpty ? 0 : 1
            if aw != bw { return aw > bw }
            if a.rate != b.rate { return a.rate > b.rate }
            if (a.ctx ?? 0) != (b.ctx ?? 0) { return (a.ctx ?? 0) > (b.ctx ?? 0) }
            return a.identity < b.identity
        }
        let shown = ranked.filter { !($0.usageWarn ?? "").isEmpty || $0.rate > 0 }
        let rest = ranked.filter { ($0.usageWarn ?? "").isEmpty && $0.rate <= 0 }
        if !shown.isEmpty {
            VStack(alignment: .leading, spacing: 0) {
                ForEach(shown, id: \.identity) { s in
                    HStack(spacing: 10) {
                        HQUsageAgentIcon(agentKey: s.agentKey, name: s.agent ?? s.agentKey, size: 18)
                        Text(s.paneID ?? "—").font(HQTypography.code).foregroundStyle(p.fg3).frame(
                            width: 44, alignment: .leading)
                        VStack(alignment: .leading, spacing: 1) {
                            Text(s.displayLocation).font(HQTypography.caption).foregroundStyle(p.fg).lineLimit(1)
                            if let w = s.usageWarn, !w.isEmpty {
                                Text(w).font(HQTypography.caption).foregroundStyle(Theme.Status.errored).lineLimit(1)
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        Text(hqCompactTok(s.tok)).font(HQTypography.code).foregroundStyle(p.fg2).frame(
                            width: 60, alignment: .trailing)
                        Text("\(hqCompactTok(Int64(s.rate.rounded())))/m").font(HQTypography.code).foregroundStyle(p.fg3)
                            .lineLimit(1).frame(width: 68, alignment: .trailing)
                        Text("ctx \(Int(((s.ctx ?? 0) * 100).rounded()))%").font(HQTypography.code)
                            .foregroundStyle(p.fg3).frame(width: 64, alignment: .trailing)
                    }
                    .padding(.vertical, 4)
                    .overlay(alignment: .top) { Divider().overlay(p.divider) }
                }
            }
        }
        if !rest.isEmpty {
            Text(
                l10n.tr(
                    "\(rest.count) parked sessions · \(hqCompactTok(rest.reduce(0) { $0 + $1.tok })) so far",
                    "\(rest.count) 个停着的会话 · 累计 \(hqCompactTok(rest.reduce(0) { $0 + $1.tok }))")
            )
            .font(HQTypography.caption).foregroundStyle(p.fg3)
        }
    }
}
