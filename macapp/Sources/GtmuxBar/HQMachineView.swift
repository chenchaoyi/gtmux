import AppKit
import SwiftUI

struct HQMachineView: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var store: HQResourceStore
    var onFocusPane: (String) -> Void = { pane in GtmuxCLI.spawn(["focus", pane]) }
    @Environment(\.colorScheme) private var scheme

    @State private var sortBy: HQMachineSortField = .rss
    @State private var sortAscending = false
    @State private var showIdleShells = false
    @State private var hoveredPane: String?
    @State private var copiedPID: Int?

    var body: some View { machineBody(Theme.Palette.of(scheme)) }

    // MARK: machine (menubar-hq-report)

    /// `gtmux resource`, laid out to read: the four capacity cards, multi-condition summary,
    /// sortable per-session table with click-to-focus, collapsible idle shell rows, and
    /// reclaimable orphan processes with one-click copyable commands.
    /// READING ONLY — nothing here kills a process; destructive actions stay separate.
    @ViewBuilder private func machineBody(_ p: Theme.Palette) -> some View {
        if let r = store.resource {
            let cards = HQMachinePresentation.cards(for: r.machine, history: r.history ?? [], zh: zh)
            let summary = HQMachinePresentation.summary(for: r.machine, zh: zh)
            let table = HQMachinePresentation.table(
                from: r,
                paneAgents: store.paneAgents,
                paneNames: store.paneNames,
                sortBy: sortBy,
                ascending: sortAscending,
                zh: zh
            )
            ScrollView {
                VStack(alignment: .leading, spacing: 12) {
                    readingsRow(cards, p)
                    statusBanner(summary, p)
                    Divider()
                    procSection(table, red: (r.machine.tier ?? "") == "red", p)
                    if let orphans = r.orphans, !orphans.isEmpty {
                        Divider()
                        orphanList(orphans, p)
                    }
                }
                .padding(14)
                .frame(maxWidth: 960, alignment: .leading)
                .frame(maxWidth: .infinity)
            }
        } else {
            HQResourceEmpty(l10n.tr("Reading the machine…", "正在读取机器…"), p)
        }
    }

    @ViewBuilder private func readingsRow(_ cards: [HQMachineMetricCard], _ p: Theme.Palette) -> some View {
        HStack(spacing: 8) {
            ForEach(cards) { card in
                readingCard(card, p)
            }
        }
    }

    @ViewBuilder private func readingCard(_ card: HQMachineMetricCard, _ p: Theme.Palette) -> some View {
        let accent = toneAccent(card.tone, p)
        VStack(alignment: .leading, spacing: 5) {
            HStack(alignment: .bottom, spacing: 6) {
                VStack(alignment: .leading, spacing: 3) {
                    Text(card.title)
                        .font(HQTypography.rowTitle)
                        .foregroundStyle(p.fg)
                        .lineLimit(1)
                    Text(card.subtitle)
                        .font(HQTypography.caption)
                        .foregroundStyle(card.tone == .plain ? p.fg3 : accent)
                        .lineLimit(1)
                }
                Spacer(minLength: 0)
                if card.trend.count >= 2 {
                    sparkline(card.trend, color: card.tone == .plain ? p.fg3.opacity(0.6) : accent)
                        .frame(width: 44, height: 18)
                }
            }
            GeometryReader { geo in
                ZStack(alignment: .leading) {
                    Capsule().fill(p.fg3.opacity(0.14))
                    Capsule()
                        .fill(card.tone == .plain ? p.fg3.opacity(0.45) : accent)
                        .frame(width: max(2, geo.size.width * CGFloat(card.fillRatio)))
                }
            }
            .frame(height: 3)
            .padding(.top, 1)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
        .background(
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(card.tone == .plain ? p.rowSelected.opacity(0.5) : accent.opacity(0.08))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .strokeBorder(card.tone == .plain ? p.divider : accent.opacity(0.35), lineWidth: 1)
        )
    }

    @ViewBuilder private func statusBanner(_ summary: HQMachineSummary, _ p: Theme.Palette) -> some View {
        let dotColor = summary.tone == .red
            ? Theme.Status.waiting
            : summary.tone == .amber ? Theme.Status.errored : Theme.Status.idle
        HStack(spacing: 6) {
            Circle().fill(dotColor).frame(width: 7, height: 7)
            Text(summary.text)
                .font(HQTypography.caption)
                .foregroundStyle(summary.tone == .plain ? p.fg2 : p.fg)
            Spacer()
        }
    }

    @ViewBuilder private func procSection(_ table: HQMachineTableModel, red: Bool, _ p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
                Text(l10n.tr("Session Processes", "会话进程"))
                    .font(HQTypography.rowTitle)
                    .foregroundStyle(p.fg2)
                Spacer()
                if table.activePaneCount > 0 || !table.idleShellRows.isEmpty {
                    Text(fleetSummaryText(table))
                        .font(HQTypography.caption)
                        .foregroundStyle(p.fg3)
                }
            }
            .padding(.bottom, 2)

            if table.activeRows.isEmpty && table.idleShellRows.isEmpty {
                Text(l10n.tr("No agent process to measure", "没有可测量的 agent 进程"))
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg3)
            } else {
                procHeader(p)
                ForEach(table.activeRows) { row in
                    procRow(row, hot: red && row.rssShare >= 0.99 && row.rss > 0, p)
                }
                if !table.idleShellRows.isEmpty {
                    idleShellDisclosure(table.idleShellRows, p)
                }
            }
        }
    }

    private func fleetSummaryText(_ table: HQMachineTableModel) -> String {
        let cpuStr = String(format: "%.1f%%", table.totalCPU)
        if zh {
            return "\(table.activePaneCount) 个活跃窗格合计 \(table.formattedTotalRSS) · \(cpuStr) CPU"
        }
        return "\(table.activePaneCount) active panes · \(table.formattedTotalRSS) · \(cpuStr) CPU"
    }

    @ViewBuilder private func procHeader(_ p: Theme.Palette) -> some View {
        HStack(spacing: 10) {
            sortableHeader(title: l10n.tr("PANE", "窗格"), field: .pane, alignment: .leading, p)
                .frame(width: 48, alignment: .leading)
            Text(l10n.tr("SESSION", "会话"))
                .frame(maxWidth: .infinity, alignment: .leading)
            sortableHeader(title: "RSS", field: .rss, alignment: .trailing, p)
                .frame(width: 112, alignment: .trailing)
            sortableHeader(title: "CPU", field: .cpu, alignment: .trailing, p)
                .frame(width: 82, alignment: .trailing)
        }
        .font(HQTypography.caption)
        .kerning(0.4)
        .foregroundStyle(p.fg3)
        .padding(.vertical, 2)
    }

    @ViewBuilder private func sortableHeader(
        title: String,
        field: HQMachineSortField,
        alignment: Alignment,
        _ p: Theme.Palette
    ) -> some View {
        let active = sortBy == field
        Button {
            if sortBy == field {
                sortAscending.toggle()
            } else {
                sortBy = field
                sortAscending = (field == .pane)
            }
        } label: {
            HStack(spacing: 3) {
                if alignment == .trailing, active {
                    Image(systemName: sortAscending ? "chevron.up" : "chevron.down")
                        .font(.system(size: 12, weight: .semibold))
                }
                Text(title)
                if alignment == .leading, active {
                    Image(systemName: sortAscending ? "chevron.up" : "chevron.down")
                        .font(.system(size: 12, weight: .semibold))
                }
            }
            .foregroundStyle(active ? p.fg : p.fg3)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder private func procRow(_ row: HQMachinePaneRow, hot: Bool, _ p: Theme.Palette) -> some View {
        let isHover = hoveredPane == row.pane
        Button {
            onFocusPane(row.pane)
        } label: {
            HStack(spacing: 10) {
                Text(row.pane)
                    .font(HQTypography.code)
                    .foregroundStyle(p.fg3)
                    .frame(width: 48, alignment: .leading)

                HStack(spacing: 7) {
                    rowBadge(row, p)
                    VStack(alignment: .leading, spacing: 1) {
                        HStack(spacing: 5) {
                            Text(row.name)
                                .font(HQTypography.body)
                                .foregroundStyle(row.isIdleShell ? p.fg3 : p.fg)
                                .lineLimit(1)
                            if isHover {
                                Image(systemName: "arrow.up.forward")
                                    .font(.system(size: 12, weight: .medium))
                                    .foregroundStyle(p.fg3)
                            }
                        }
                        if let procSummary = row.procSummary {
                            Text(procSummary)
                                .font(HQTypography.caption)
                                .foregroundStyle(p.fg3)
                                .lineLimit(1)
                        }
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)

                metricBarCell(
                    label: HQMachinePresentation.formatMemory(mb: row.rss),
                    share: row.rssShare,
                    hot: hot,
                    barColor: hot ? Theme.Status.waiting : p.fg3.opacity(0.45),
                    width: 112,
                    p
                )
                metricBarCell(
                    label: String(format: "%.1f%%", row.cpu),
                    share: row.cpuShare,
                    hot: row.cpu >= 50.0 || hot,
                    barColor: row.cpu >= 50.0 ? Theme.Status.errored : p.fg3.opacity(0.45),
                    width: 82,
                    p
                )
            }
            .padding(.vertical, 5)
            .padding(.horizontal, 4)
            .background(
                RoundedRectangle(cornerRadius: 6, style: .continuous)
                    .fill(isHover ? p.rowSelected.opacity(0.65) : Color.clear)
            )
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .onHover { hovering in
            hoveredPane = hovering ? row.pane : (hoveredPane == row.pane ? nil : hoveredPane)
        }
        .help(l10n.tr("Jump to pane \(row.pane)", "跳转到窗格 \(row.pane)"))
        .overlay(alignment: .top) { Divider().overlay(p.divider) }
    }

    @ViewBuilder private func rowBadge(_ row: HQMachinePaneRow, _ p: Theme.Palette) -> some View {
        if let agent = row.agent {
            ZStack(alignment: .bottomTrailing) {
                if let icon = AgentIcons.image(for: agent) {
                    Image(nsImage: icon)
                        .resizable()
                        .interpolation(.high)
                        .scaledToFit()
                        .frame(width: 18, height: 18)
                        .clipShape(RoundedRectangle(cornerRadius: 4, style: .continuous))
                } else {
                    RoundedRectangle(cornerRadius: 4, style: .continuous)
                        .fill(p.fg3.opacity(0.14))
                        .frame(width: 18, height: 18)
                        .overlay(
                            Text(agentMonogram(agent.agent))
                                .font(.system(size: 9, weight: .semibold, design: .rounded))
                                .foregroundStyle(p.fg2)
                        )
                }
                StatusBadge(status: agent.state, size: 8, errored: agent.errored, bg: agent.bg)
                    .offset(x: 2, y: 2)
            }
            .frame(width: 20, height: 20)
        } else {
            Image(systemName: "terminal")
                .font(.system(size: 12))
                .foregroundStyle(p.fg3)
                .frame(width: 20, height: 20)
        }
    }

    @ViewBuilder private func metricBarCell(
        label: String,
        share: Double,
        hot: Bool,
        barColor: Color,
        width: CGFloat,
        _ p: Theme.Palette
    ) -> some View {
        VStack(alignment: .trailing, spacing: 2) {
            Text(label)
                .font(HQTypography.code)
                .foregroundStyle(hot ? Theme.Status.waiting : p.fg2)
                .lineLimit(1)
            GeometryReader { geo in
                ZStack(alignment: .trailing) {
                    Capsule().fill(p.fg3.opacity(0.10))
                    if share > 0 {
                        Capsule()
                            .fill(barColor)
                            .frame(width: max(2, geo.size.width * CGFloat(min(1, share))))
                    }
                }
            }
            .frame(height: 2.5)
        }
        .frame(width: width, alignment: .trailing)
    }

    @ViewBuilder private func idleShellDisclosure(_ rows: [HQMachinePaneRow], _ p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            Button {
                showIdleShells.toggle()
            } label: {
                HStack(spacing: 6) {
                    Image(systemName: showIdleShells ? "chevron.down" : "chevron.right")
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(p.fg3)
                    Text(
                        zh
                            ? (showIdleShells
                                ? "收起 \(rows.count) 个空闲终端窗格（0 MB · 0.0%）"
                                : "已折叠 \(rows.count) 个空闲终端窗格（0 MB · 0.0%）")
                            : (showIdleShells
                                ? "Hide \(rows.count) idle shell panes (0 MB · 0.0%)"
                                : "\(rows.count) idle shell panes collapsed (0 MB · 0.0%)")
                    )
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg3)
                    Spacer()
                }
                .padding(.vertical, 6)
                .padding(.horizontal, 4)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .overlay(alignment: .top) { Divider().overlay(p.divider) }

            if showIdleShells {
                ForEach(rows) { row in
                    procRow(row, hot: false, p)
                }
            }
        }
    }

    @ViewBuilder private func orphanList(_ orphans: [ResourceReport.Orphan], _ p: Theme.Palette) -> some View {
        let items = orphans.map { HQMachinePresentation.orphan($0, zh: zh) }
        VStack(alignment: .leading, spacing: 6) {
            Text(l10n.tr("Processes without an active agent", "无活跃 agent 关联的进程"))
                .font(HQTypography.rowTitle)
                .foregroundStyle(p.fg2)

            ForEach(items) { item in
                VStack(alignment: .leading, spacing: 6) {
                    HStack(spacing: 8) {
                        Text("pid \(item.pid)")
                            .font(HQTypography.code)
                            .foregroundStyle(p.fg3)
                        Text(item.comm)
                            .font(HQTypography.body)
                            .foregroundStyle(p.fg)
                            .lineLimit(1)
                        if let kindLabel = item.kindLabel {
                            Text(kindLabel)
                                .font(HQTypography.caption)
                                .foregroundStyle(p.fg2)
                                .padding(.horizontal, 6)
                                .padding(.vertical, 1)
                                .background(RoundedRectangle(cornerRadius: 4).fill(p.fg3.opacity(0.14)))
                        }
                        Spacer()
                        Text("\(HQMachinePresentation.formatMemory(mb: item.rssMB)) · " + String(format: "%.1f%%", item.cpu))
                            .font(HQTypography.code)
                            .foregroundStyle(p.fg2)
                    }

                    Text(item.description)
                        .font(HQTypography.caption)
                        .foregroundStyle(p.fg3)

                    HStack(spacing: 8) {
                        Text(item.command)
                            .font(HQTypography.code)
                            .foregroundStyle(p.fg)
                            .textSelection(.enabled)
                            .lineLimit(1)
                        Spacer()
                        Button {
                            copyCommand(item.command, pid: item.pid)
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: copiedPID == item.pid ? "checkmark" : "doc.on.doc")
                                    .font(.system(size: 12))
                                Text(
                                    copiedPID == item.pid
                                        ? l10n.tr("Copied", "已复制")
                                        : l10n.tr("Copy", "复制命令")
                                )
                                .font(HQTypography.caption)
                            }
                            .foregroundStyle(copiedPID == item.pid ? Theme.Status.idle : p.fg2)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 3)
                            .background(RoundedRectangle(cornerRadius: 5).fill(p.fg3.opacity(0.12)))
                        }
                        .buttonStyle(.plain)
                    }
                    .padding(.horizontal, 8)
                    .padding(.vertical, 5)
                    .background(RoundedRectangle(cornerRadius: 6).fill(p.rowSelected.opacity(0.45)))
                }
                .padding(8)
                .background(
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .strokeBorder(p.divider, lineWidth: 1)
                )
            }
        }
    }

    private func copyCommand(_ cmd: String, pid: Int) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(cmd, forType: .string)
        copiedPID = pid
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
            if copiedPID == pid {
                copiedPID = nil
            }
        }
    }

    private var zh: Bool { l10n.lang == "zh" }

    @ViewBuilder private func sparkline(_ points: [Double], color: Color) -> some View {
        GeometryReader { geo in
            let w = geo.size.width
            let h = geo.size.height
            let minV = points.min() ?? 0
            let maxV = points.max() ?? 1
            let span = max(0.05, maxV - minV)
            Path { path in
                for (idx, val) in points.enumerated() {
                    let x = points.count > 1 ? w * CGFloat(idx) / CGFloat(points.count - 1) : 0
                    let norm = (val - minV) / span
                    let y = h - 2 - (h - 4) * CGFloat(min(1, max(0, norm)))
                    if idx == 0 {
                        path.move(to: CGPoint(x: x, y: y))
                    } else {
                        path.addLine(to: CGPoint(x: x, y: y))
                    }
                }
            }
            .stroke(color, style: StrokeStyle(lineWidth: 1.4, lineCap: .round, lineJoin: .round))
        }
    }

    private func toneAccent(_ tone: HQRowTone, _ p: Theme.Palette) -> Color {
        switch tone {
        case .red: return Theme.Status.waiting
        case .amber: return Theme.Status.errored
        case .plain: return p.fg3
        }
    }
}
