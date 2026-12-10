import SwiftUI

/// Native Session Insights dashboard hosted inside the HQ workspace.
struct HQInsightsView: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var store: HQResourceStore
    @Environment(\.colorScheme) private var scheme

    @State private var dormantExpanded = false
    @State private var hoveredDormantHeader = false

    private var zh: Bool { l10n.lang == "zh" }
    private var isRefreshing: Bool { store.refreshingPages.contains(.insights) }

    var body: some View {
        let p = Theme.Palette.of(scheme)
        if let report = store.insights {
            VStack(spacing: 0) {
                filterBar(report, p: p)
                Divider()
                GeometryReader { proxy in
                    let columnWidth = max(320, min(proxy.size.width, 1040))
                    ScrollView {
                        VStack(alignment: .leading, spacing: 16) {
                            if report.summary.sessions == 0 {
                                emptyStateCard(report, p: p)
                            } else {
                                kpiSection(report.summary, p: p)
                                activitySection(report, p: p)
                                promptStyleSection(report, p: p)
                                skillsSection(report, p: p)
                                toolsSection(report, p: p)
                                frictionSection(report, p: p)
                            }
                        }
                        .padding(.horizontal, 20)
                        .padding(.vertical, 16)
                        .frame(width: columnWidth, alignment: .leading)
                        .frame(maxWidth: .infinity, alignment: .center)
                    }
                    .frame(width: proxy.size.width, height: proxy.size.height)
                }
            }
        } else {
            HQResourceEmpty(l10n.tr("Reading session insights…", "正在读取会话洞察…"), p)
        }
    }

    // MARK: - Filter Bar

    @ViewBuilder
    private func filterBar(_ report: HQInsightsReport, p: Theme.Palette) -> some View {
        let agentOptions = mergedOptions(report.availableAgents, current: store.insightsAgent)
        let projectOptions = mergedOptions(report.availableProjects, current: store.insightsProject)

        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 12) {
                timeframeControl(p: p)
                Spacer(minLength: 8)
                Button {
                    store.refreshInsights(force: true)
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: "arrow.clockwise")
                            .font(.system(size: 14, weight: .medium))
                        Text(l10n.tr("Refresh", "刷新"))
                            .font(HQTypography.caption)
                    }
                    .foregroundStyle(isRefreshing ? p.fg3 : p.fg)
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                .disabled(isRefreshing)
                .help(l10n.tr("Force rescan of agent transcripts", "强制重新扫描会话记录"))
                .accessibilityIdentifier("hq-insights-refresh")
            }

            HStack(spacing: 12) {
                HStack(spacing: 6) {
                    Image(systemName: "cpu")
                        .font(.system(size: 14, weight: .medium))
                        .foregroundStyle(p.fg3)
                        .accessibilityHidden(true)
                    Picker(
                        l10n.tr("Agent", "Agent"),
                        selection: Binding(
                            get: { store.insightsAgent },
                            set: { store.setInsightsFilters(agent: $0) }
                        )
                    ) {
                        Text(l10n.tr("All agents", "全部 Agent")).tag("")
                        ForEach(agentOptions, id: \.self) { agent in
                            Text(Self.agentDisplayName(agent)).tag(agent)
                        }
                    }
                    .labelsHidden()
                    .pickerStyle(.menu)
                    .controlSize(.small)
                    .frame(minWidth: 96, maxWidth: 140)
                    .accessibilityIdentifier("hq-insights-agent-picker")
                }

                HStack(spacing: 6) {
                    Image(systemName: "folder")
                        .font(.system(size: 14, weight: .medium))
                        .foregroundStyle(p.fg3)
                        .accessibilityHidden(true)
                    Picker(
                        l10n.tr("Project", "项目"),
                        selection: Binding(
                            get: { store.insightsProject },
                            set: { store.setInsightsFilters(project: $0) }
                        )
                    ) {
                        Text(l10n.tr("All projects", "全部项目")).tag("")
                        ForEach(projectOptions, id: \.self) { proj in
                            Text(proj).tag(proj)
                        }
                    }
                    .labelsHidden()
                    .pickerStyle(.menu)
                    .controlSize(.small)
                    .frame(minWidth: 104, maxWidth: 156)
                    .accessibilityIdentifier("hq-insights-project-picker")
                }

                Spacer(minLength: 8)

                Text(indexFreshnessCaption(report.index))
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg3)
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .layoutPriority(-1)
            }
        }
        .padding(.horizontal, 20)
        .padding(.vertical, 12)
        .frame(maxWidth: 1040, alignment: .leading)
        .frame(maxWidth: .infinity, alignment: .center)
        .background(Color(nsColor: .windowBackgroundColor))
    }

    @ViewBuilder
    private func timeframeControl(p: Theme.Palette) -> some View {
        let options: [(Int, String)] = [
            (7, l10n.tr("7d", "7天")),
            (30, l10n.tr("30d", "30天")),
            (90, l10n.tr("90d", "90天")),
            (0, l10n.tr("All", "全部")),
        ]
        Picker(
            l10n.tr("Timeframe", "时间范围"),
            selection: Binding(
                get: { store.insightsDays },
                set: { store.setInsightsFilters(days: $0) }
            )
        ) {
            ForEach(options, id: \.0) { days, label in
                Text(label).tag(days)
            }
        }
        .labelsHidden()
        .pickerStyle(.segmented)
        .frame(maxWidth: 260)
        .accessibilityIdentifier("hq-insights-timeframe")
    }

    // MARK: - Empty State

    @ViewBuilder
    private func emptyStateCard(_ report: HQInsightsReport, p: Theme.Palette) -> some View {
        let hasActiveFilter = !store.insightsAgent.isEmpty || !store.insightsProject.isEmpty
        VStack(spacing: 12) {
            Image(systemName: "chart.xyaxis.line")
                .font(.system(size: 28, weight: .regular))
                .foregroundStyle(p.fg3)
                .accessibilityHidden(true)
            Text(l10n.tr("No sessions in this window", "当前窗口暂无会话记录"))
                .font(HQTypography.section)
                .foregroundStyle(p.fg)
            Text(
                hasActiveFilter
                    ? l10n.tr(
                        "Try broadening the timeframe or clearing the agent and project filters.",
                        "可尝试放宽时间范围，或清除 Agent 与项目筛选条件。")
                    : l10n.tr(
                        "Session metrics appear here automatically once local agent transcripts are indexed.",
                        "本地索引到 Agent 会话记录后，这里会自动展示分析指标。")
            )
            .font(HQTypography.body)
            .foregroundStyle(p.fg2)
            .multilineTextAlignment(.center)
            .frame(maxWidth: 460)

            HStack(spacing: 12) {
                if hasActiveFilter {
                    Button(l10n.tr("Clear filters", "清除筛选")) {
                        store.setInsightsFilters(agent: "", project: "")
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.regular)
                }
                Button(l10n.tr("Refresh index", "刷新索引")) {
                    store.refreshInsights(force: true)
                }
                .buttonStyle(.bordered)
                .controlSize(.regular)
                .disabled(isRefreshing)
            }
            .padding(.top, 4)
        }
        .frame(maxWidth: .infinity)
        .padding(.horizontal, 24)
        .padding(.vertical, 36)
        .background(cardSurface(p: p))
        .overlay(cardBorder(p: p))
        .accessibilityIdentifier("hq-insights-empty")
    }

    // MARK: - KPI Cards

    @ViewBuilder
    private func kpiSection(_ s: HQInsightsSummary, p: Theme.Palette) -> some View {
        let reworkAccent: Color? = {
            if s.correctionRate >= 0.30 { return Theme.Status.waiting }
            if s.correctionRate >= 0.18 { return Theme.Status.errored }
            return nil
        }()
        let frictionAccent: Color? = {
            if s.highFrictionRate >= 0.25 { return Theme.Status.waiting }
            if s.highFrictionCount > 0 { return Theme.Status.errored }
            return nil
        }()
        let avgTurnsStr = String(format: "%.1f", s.avgTurns)

        LazyVGrid(columns: [GridItem(.adaptive(minimum: 160), spacing: 12)], spacing: 12) {
            kpiCard(
                title: l10n.tr("Prompts", "真实 Prompt"),
                value: Self.formatInt(s.prompts),
                subtitle: l10n.tr(
                    "\(Self.formatInt(s.sessions)) sessions · \(avgTurnsStr) avg turns",
                    "\(Self.formatInt(s.sessions)) 会话 · 均 \(avgTurnsStr) 轮"
                ),
                symbol: "text.bubble",
                accent: nil,
                p: p
            )
            kpiCard(
                title: l10n.tr("Tokens", "Token 用量"),
                value: Self.formatCompactTokens(s.totalTokens),
                subtitle: l10n.tr(
                    "\(Self.formatPct0(s.cacheHitRate)) cache hit",
                    "缓存命中 \(Self.formatPct0(s.cacheHitRate))"
                ),
                symbol: "bolt.horizontal.circle",
                accent: nil,
                p: p
            )
            kpiCard(
                title: l10n.tr("Rework Rate", "纠偏返工率"),
                value: Self.formatPct1(s.correctionRate),
                subtitle: l10n.tr(
                    "\(Self.formatInt(s.correctionCount)) corrections",
                    "\(Self.formatInt(s.correctionCount)) 次纠偏"
                ),
                symbol: "arrow.uturn.backward.circle",
                accent: reworkAccent,
                p: p
            )
            kpiCard(
                title: l10n.tr("High Friction", "高摩擦会话"),
                value: Self.formatInt(s.highFrictionCount),
                subtitle: l10n.tr(
                    "\(Self.formatPct1(s.highFrictionRate)) of sessions",
                    "占 \(Self.formatPct1(s.highFrictionRate)) 会话"
                ),
                symbol: "exclamationmark.triangle",
                accent: frictionAccent,
                p: p
            )
        }
    }

    @ViewBuilder
    private func kpiCard(
        title: String,
        value: String,
        subtitle: String,
        symbol: String,
        accent: Color?,
        p: Theme.Palette
    ) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 6) {
                Image(systemName: symbol)
                    .font(.system(size: 14, weight: .medium))
                    .foregroundStyle(accent ?? p.fg3)
                    .accessibilityHidden(true)
                Text(title)
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg2)
                    .lineLimit(1)
                Spacer(minLength: 0)
            }
            Text(value)
                .font(.system(size: 22, weight: .semibold).monospacedDigit())
                .foregroundStyle(accent ?? p.fg)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
            Text(subtitle)
                .font(HQTypography.caption)
                .foregroundStyle(p.fg3)
                .lineLimit(1)
                .truncationMode(.tail)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .background(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .fill(accent.map { $0.opacity(0.08) } ?? p.rowSelected.opacity(0.42))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .strokeBorder(accent.map { $0.opacity(0.32) } ?? p.divider, lineWidth: 1)
        )
    }

    // MARK: - Activity Heatmap & Agent Share

    @ViewBuilder
    private func activitySection(_ report: HQInsightsReport, p: Theme.Palette) -> some View {
        let hm = report.heatmap
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Label(l10n.tr("Activity Rhythm", "活跃时段与分布"), systemImage: "calendar.badge.clock")
                    .font(HQTypography.section)
                    .foregroundStyle(p.fg)
                Spacer(minLength: 8)
                heatmapLegend(p: p)
            }

            heatmapMetadataStrip(hm, p: p)
            heatmapGrid(hm, p: p)

            if !report.agents.isEmpty {
                Divider()
                    .padding(.vertical, 4)
                agentShareBlock(report.agents, p: p)
            }
        }
        .padding(16)
        .background(cardSurface(p: p))
        .overlay(cardBorder(p: p))
    }

    @ViewBuilder
    private func heatmapMetadataStrip(_ hm: HQInsightsHeatmap, p: Theme.Palette) -> some View {
        let peakLabel: String = {
            guard hm.maxCell > 0 else { return l10n.tr("Peak: —", "高峰：—") }
            let start = String(format: "%02d:00", hm.peakHourStart)
            let end = String(format: "%02d:00", hm.peakHourEnd)
            return l10n.tr("Peak \(start)–\(end)", "高峰 \(start)–\(end)")
        }()
        let lateLabel = l10n.tr(
            "Late night \(Self.formatPct0(hm.lateNightPct))",
            "深夜 \(Self.formatPct0(hm.lateNightPct))"
        )
        let weekendLabel = l10n.tr(
            "Weekend \(Self.formatPct0(hm.weekendPct))",
            "周末 \(Self.formatPct0(hm.weekendPct))"
        )

        HStack(spacing: 8) {
            metaChip(peakLabel, symbol: "clock", p: p)
            metaChip(lateLabel, symbol: "moon", p: p)
            metaChip(weekendLabel, symbol: "calendar", p: p)
            Spacer(minLength: 0)
        }
    }

    @ViewBuilder
    private func metaChip(_ text: String, symbol: String, p: Theme.Palette) -> some View {
        HStack(spacing: 4) {
            Image(systemName: symbol)
                .font(.system(size: 14, weight: .regular))
                .foregroundStyle(p.fg3)
                .accessibilityHidden(true)
            Text(text)
                .font(HQTypography.caption.monospacedDigit())
                .foregroundStyle(p.fg2)
                .lineLimit(1)
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 4)
        .background(RoundedRectangle(cornerRadius: 6, style: .continuous).fill(p.rowSelected.opacity(0.45)))
        .overlay(RoundedRectangle(cornerRadius: 6, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
    }

    @ViewBuilder
    private func heatmapGrid(_ hm: HQInsightsHeatmap, p: Theme.Palette) -> some View {
        let dayLabels = zh
            ? ["一", "二", "三", "四", "五", "六", "日"]
            : ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"]
        let baseColor = scheme == .dark ? Theme.Quota.blueDark : Theme.Quota.blueLight

        VStack(alignment: .leading, spacing: 4) {
            ForEach(0..<7, id: \.self) { day in
                HStack(spacing: 4) {
                    Text(dayLabels[day])
                        .font(HQTypography.caption)
                        .foregroundStyle(p.fg3)
                        .frame(width: 30, alignment: .leading)
                    HStack(spacing: 2) {
                        ForEach(0..<24, id: \.self) { hour in
                            let count = hm.count(day: day, hour: hour)
                            let level = heatmapLevel(count: count, maxCell: hm.maxCell)
                            RoundedRectangle(cornerRadius: 3, style: .continuous)
                                .fill(heatmapFill(level: level, base: baseColor, p: p))
                                .frame(maxWidth: .infinity, minHeight: 14, maxHeight: 14)
                                .help(
                                    l10n.tr(
                                        "\(dayLabels[day]) \(String(format: "%02d:00", hour)) · \(count) prompts",
                                        "\(dayLabels[day]) \(String(format: "%02d:00", hour)) · \(count) 条 Prompt"
                                    )
                                )
                        }
                    }
                }
            }

            HStack(spacing: 0) {
                Spacer().frame(width: 34)
                Text("00")
                Spacer()
                Text("06")
                Spacer()
                Text("12")
                Spacer()
                Text("18")
                Spacer()
                Text("23")
            }
            .font(.system(size: 11, design: .monospaced))
            .foregroundStyle(p.fg3)
            .padding(.top, 2)
        }
    }

    @ViewBuilder
    private func heatmapLegend(p: Theme.Palette) -> some View {
        let baseColor = scheme == .dark ? Theme.Quota.blueDark : Theme.Quota.blueLight
        HStack(spacing: 4) {
            Text(l10n.tr("Less", "少"))
                .font(HQTypography.caption)
                .foregroundStyle(p.fg3)
            ForEach(0..<5, id: \.self) { level in
                RoundedRectangle(cornerRadius: 2, style: .continuous)
                    .fill(heatmapFill(level: level, base: baseColor, p: p))
                    .frame(width: 10, height: 10)
            }
            Text(l10n.tr("More", "多"))
                .font(HQTypography.caption)
                .foregroundStyle(p.fg3)
        }
    }

    @ViewBuilder
    private func agentShareBlock(_ agents: [HQInsightsAgentShare], p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text(l10n.tr("Agent Share", "Agent 占比"))
                    .font(HQTypography.rowTitle)
                    .foregroundStyle(p.fg)
                Spacer()
                Text(l10n.tr("\(agents.count) agents", "\(agents.count) 个 Agent"))
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg3)
            }

            GeometryReader { geo in
                let total = max(agents.reduce(0.0) { $0 + max(0, $1.share) }, 0.0001)
                HStack(spacing: 2) {
                    ForEach(agents) { item in
                        let fraction = max(0, item.share) / total
                        if fraction > 0 {
                            Rectangle()
                                .fill(agentColor(item.agent))
                                .frame(width: max(4, (geo.size.width - CGFloat(max(0, agents.count - 1)) * 2) * CGFloat(fraction)))
                        }
                    }
                }
                .clipShape(Capsule())
            }
            .frame(height: 10)
            .background(Capsule().fill(p.divider))

            LazyVGrid(columns: [GridItem(.adaptive(minimum: 170), spacing: 8)], alignment: .leading, spacing: 8) {
                ForEach(agents) { item in
                    HStack(spacing: 6) {
                        Circle()
                            .fill(agentColor(item.agent))
                            .frame(width: 8, height: 8)
                        Text(Self.agentDisplayName(item.agent))
                            .font(HQTypography.caption.weight(.medium))
                            .foregroundStyle(p.fg)
                            .lineLimit(1)
                        Text(Self.formatPct0(item.share))
                            .font(HQTypography.caption.monospacedDigit())
                            .foregroundStyle(p.fg2)
                        Spacer(minLength: 0)
                        Text(l10n.tr("\(item.prompts)p", "\(item.prompts)条"))
                            .font(HQTypography.caption.monospacedDigit())
                            .foregroundStyle(p.fg3)
                    }
                    .padding(.horizontal, 8)
                    .padding(.vertical, 6)
                    .background(RoundedRectangle(cornerRadius: 6, style: .continuous).fill(p.rowSelected.opacity(0.32)))
                }
            }
        }
    }

    // MARK: - Prompt Style vs Rework

    @ViewBuilder
    private func promptStyleSection(_ report: HQInsightsReport, p: Theme.Palette) -> some View {
        let orderedIDs = ["grounded", "structured", "medium", "short_vague"]
        let byID = Dictionary(uniqueKeysWithValues: report.promptBuckets.map { ($0.id, $0) })
        let buckets = orderedIDs.map { id in
            byID[id] ?? HQInsightsPromptBucket(id: id)
        }

        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Label(l10n.tr("Prompt Style vs Rework", "Prompt 风格与返工率"), systemImage: "text.alignleft")
                    .font(HQTypography.section)
                    .foregroundStyle(p.fg)
                Spacer()
                Text(l10n.tr("Rework % by input structure", "按输入清晰度统计纠偏率"))
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg3)
            }

            VStack(alignment: .leading, spacing: 10) {
                ForEach(buckets) { bucket in
                    promptBucketRow(bucket, p: p)
                }
            }

            if !report.promptFinding.isEmpty {
                HStack(alignment: .top, spacing: 10) {
                    Image(systemName: "lightbulb")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(Theme.Status.working)
                        .padding(.top, 1)
                        .accessibilityHidden(true)
                    Text(report.promptFinding)
                        .font(HQTypography.caption)
                        .foregroundStyle(p.fg)
                        .fixedSize(horizontal: false, vertical: true)
                    Spacer(minLength: 0)
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 10)
                .background(
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .fill(Theme.Status.working.opacity(0.08))
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .strokeBorder(Theme.Status.working.opacity(0.28), lineWidth: 1)
                )
            }
        }
        .padding(16)
        .background(cardSurface(p: p))
        .overlay(cardBorder(p: p))
    }

    @ViewBuilder
    private func promptBucketRow(_ bucket: HQInsightsPromptBucket, p: Theme.Palette) -> some View {
        let barColor: Color = {
            if bucket.prompts == 0 { return p.fg3.opacity(0.3) }
            if bucket.correctionRate >= 0.30 { return Theme.Status.waiting }
            if bucket.correctionRate >= 0.18 { return Theme.Status.errored }
            return Theme.Status.idle
        }()
        let turnsStr = String(format: "%.1f", bucket.avgTurns)

        VStack(alignment: .leading, spacing: 4) {
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Text(promptBucketTitle(bucket.id))
                    .font(HQTypography.body)
                    .foregroundStyle(bucket.prompts == 0 ? p.fg3 : p.fg)
                    .lineLimit(1)
                Spacer(minLength: 8)
                Text(
                    bucket.prompts == 0
                        ? l10n.tr("0 prompts", "0 条")
                        : l10n.tr(
                            "\(Self.formatPct1(bucket.correctionRate)) rework · \(bucket.prompts) prompts · \(turnsStr) turns",
                            "返工 \(Self.formatPct1(bucket.correctionRate)) · \(bucket.prompts) 条 · 均 \(turnsStr) 轮"
                        )
                )
                .font(HQTypography.caption.monospacedDigit())
                .foregroundStyle(bucket.prompts == 0 ? p.fg3 : p.fg2)
                .lineLimit(1)
            }

            GeometryReader { geo in
                ZStack(alignment: .leading) {
                    Capsule().fill(p.divider)
                    if bucket.prompts > 0 {
                        let ratio = min(1, max(0, bucket.correctionRate))
                        Capsule()
                            .fill(barColor)
                            .frame(width: max(ratio > 0 ? 6 : 0, geo.size.width * CGFloat(ratio)))
                    }
                }
            }
            .frame(height: 6)
        }
    }

    // MARK: - Skills & Dormant Skills

    @ViewBuilder
    private func skillsSection(_ report: HQInsightsReport, p: Theme.Palette) -> some View {
        let maxInvocations = max(report.skills.map(\.invocations).max() ?? 1, 1)

        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Label(l10n.tr("Skills & Commands", "Skills 与命令使用"), systemImage: "sparkles")
                    .font(HQTypography.section)
                    .foregroundStyle(p.fg)
                Spacer()
                if report.installedSkillsCount > 0 {
                    Text(
                        l10n.tr(
                            "\(report.skills.count) active · \(report.installedSkillsCount) installed",
                            "活跃 \(report.skills.count) · 已安装 \(report.installedSkillsCount)"
                        )
                    )
                    .font(HQTypography.caption.monospacedDigit())
                    .foregroundStyle(p.fg3)
                }
            }

            if report.skills.isEmpty {
                Text(l10n.tr("No skill or slash command invocations recorded in this window.", "当前窗口内暂无 Skill 或斜杠命令调用记录。"))
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg3)
            } else {
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(report.skills.prefix(10)) { skill in
                        skillRow(skill, maxInvocations: maxInvocations, p: p)
                    }
                }
            }

            if !report.dormantSkills.isEmpty {
                Divider()
                    .padding(.vertical, 4)
                dormantSkillsDisclosure(report.dormantSkills, p: p)
            }
        }
        .padding(16)
        .background(cardSurface(p: p))
        .overlay(cardBorder(p: p))
    }

    @ViewBuilder
    private func skillRow(_ skill: HQInsightsSkillStat, maxInvocations: Int, p: Theme.Palette) -> some View {
        let barTint = scheme == .dark ? Theme.Quota.blueDark : Theme.Quota.blueLight
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
                Text(skill.name)
                    .font(Theme.Font.mono)
                    .foregroundStyle(p.fg)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(RoundedRectangle(cornerRadius: 5, style: .continuous).fill(p.rowSelected.opacity(0.55)))
                    .overlay(RoundedRectangle(cornerRadius: 5, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
                    .lineLimit(1)
                Spacer(minLength: 8)
                Text(
                    l10n.tr(
                        "\(skill.invocations) calls · \(skill.sessions) sessions",
                        "\(skill.invocations) 次 · \(skill.sessions) 会话"
                    )
                )
                .font(HQTypography.caption.monospacedDigit())
                .foregroundStyle(p.fg2)
            }
            GeometryReader { geo in
                ZStack(alignment: .leading) {
                    Capsule().fill(p.divider)
                    Capsule()
                        .fill(barTint)
                        .frame(width: max(6, geo.size.width * CGFloat(Double(skill.invocations) / Double(maxInvocations))))
                }
            }
            .frame(height: 4)
        }
    }

    @ViewBuilder
    private func dormantSkillsDisclosure(_ dormant: [HQInsightsDormantSkill], p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Button {
                withAnimation(.easeInOut(duration: 0.16)) {
                    dormantExpanded.toggle()
                }
            } label: {
                HStack(spacing: 8) {
                    Image(systemName: "chevron.right")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(p.fg2)
                        .rotationEffect(.degrees(dormantExpanded ? 90 : 0))
                        .frame(width: 16, height: 16)
                    Text(
                        l10n.tr(
                            "Dormant installed skills (\(dormant.count) with 0 calls)",
                            "沉睡已装 Skill（\(dormant.count) 个 0 次调用）"
                        )
                    )
                    .font(HQTypography.rowTitle)
                    .foregroundStyle(p.fg2)
                    Spacer(minLength: 0)
                }
                .padding(.horizontal, 8)
                .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                .background(
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .fill(hoveredDormantHeader ? p.rowSelected.opacity(0.5) : .clear)
                )
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .onHover { hoveredDormantHeader = $0 }
            .accessibilityIdentifier("hq-insights-dormant-toggle")

            if dormantExpanded {
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 150), spacing: 8)], alignment: .leading, spacing: 8) {
                    ForEach(dormant) { item in
                        Text(item.name)
                            .font(Theme.Font.mono)
                            .foregroundStyle(p.fg2)
                            .lineLimit(1)
                            .truncationMode(.middle)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 4)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(RoundedRectangle(cornerRadius: 6, style: .continuous).fill(p.rowSelected.opacity(0.35)))
                            .overlay(RoundedRectangle(cornerRadius: 6, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
                    }
                }
                .padding(.top, 4)
            }
        }
    }

    // MARK: - Tools Reliability & Failure Loops

    @ViewBuilder
    private func toolsSection(_ report: HQInsightsReport, p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Label(l10n.tr("Tools Reliability & Failure Loops", "工具可靠性与连续失败循环"), systemImage: "wrench.and.screwdriver")
                    .font(HQTypography.section)
                    .foregroundStyle(p.fg)
                Spacer()
                Text(l10n.tr("Loops = 3+ consecutive failures", "循环 = 连续失败 3 次及以上"))
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg3)
            }

            if report.tools.isEmpty {
                Text(l10n.tr("No tool invocations recorded in this window.", "当前窗口内暂无工具调用记录。"))
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg3)
                    .padding(.top, 4)
            } else {
                HStack(spacing: 10) {
                    Text(l10n.tr("TOOL", "工具"))
                        .frame(maxWidth: .infinity, alignment: .leading)
                    Text(l10n.tr("CALLS", "调用"))
                        .frame(width: 68, alignment: .trailing)
                    Text(l10n.tr("FAIL %", "失败率"))
                        .frame(width: 72, alignment: .trailing)
                    Text(l10n.tr("LOOPS", "循环"))
                        .frame(width: 64, alignment: .trailing)
                }
                .font(HQTypography.caption)
                .foregroundStyle(p.fg3)
                .padding(.vertical, 8)

                Divider()

                VStack(spacing: 0) {
                    ForEach(Array(report.tools.prefix(12).enumerated()), id: \.element.id) { idx, tool in
                        toolRow(tool, p: p)
                        if idx + 1 < min(report.tools.count, 12) {
                            Divider()
                        }
                    }
                }
            }
        }
        .padding(16)
        .background(cardSurface(p: p))
        .overlay(cardBorder(p: p))
    }

    @ViewBuilder
    private func toolRow(_ tool: HQInsightsToolStat, p: Theme.Palette) -> some View {
        let failColor: Color = {
            if tool.failureRate >= 0.25 { return Theme.Status.waiting }
            if tool.failureRate >= 0.10 { return Theme.Status.errored }
            return p.fg2
        }()

        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 10) {
                Text(tool.tool)
                    .font(Theme.Font.mono)
                    .foregroundStyle(p.fg)
                    .lineLimit(1)
                    .frame(maxWidth: .infinity, alignment: .leading)
                Text(Self.formatInt(tool.calls))
                    .font(HQTypography.caption.monospacedDigit())
                    .foregroundStyle(p.fg2)
                    .frame(width: 68, alignment: .trailing)
                Text(Self.formatPct1(tool.failureRate))
                    .font(HQTypography.caption.monospacedDigit())
                    .foregroundStyle(failColor)
                    .frame(width: 72, alignment: .trailing)
                Group {
                    if tool.loops > 0 {
                        Text("\(tool.loops)")
                            .font(HQTypography.caption.weight(.semibold).monospacedDigit())
                            .foregroundStyle(Theme.Status.waiting)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 2)
                            .background(Capsule().fill(Theme.Status.waiting.opacity(0.14)))
                    } else {
                        Text("0")
                            .font(HQTypography.caption.monospacedDigit())
                            .foregroundStyle(p.fg3)
                    }
                }
                .frame(width: 64, alignment: .trailing)
            }
            if !tool.topError.isEmpty {
                Text(tool.topError)
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg3)
                    .lineLimit(2)
                    .truncationMode(.tail)
            }
        }
        .padding(.vertical, 10)
    }

    // MARK: - High-Friction Sessions

    @ViewBuilder
    private func frictionSection(_ report: HQInsightsReport, p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Label(l10n.tr("High-Friction Sessions", "高摩擦会话"), systemImage: "flame")
                    .font(HQTypography.section)
                    .foregroundStyle(p.fg)
                Spacer()
                Text(l10n.tr("Score >= 25 · ranked by severity", "摩擦分 >= 25 · 按严重度排序"))
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg3)
            }

            if report.frictionSessions.isEmpty {
                HStack(spacing: 8) {
                    Image(systemName: "checkmark.circle")
                        .font(.system(size: 14, weight: .medium))
                        .foregroundStyle(Theme.Status.idle)
                        .accessibilityHidden(true)
                    Text(l10n.tr("No high-friction sessions in this window.", "当前窗口内没有高摩擦会话。"))
                        .font(HQTypography.caption)
                        .foregroundStyle(p.fg2)
                }
                .padding(.vertical, 4)
            } else {
                VStack(spacing: 10) {
                    ForEach(report.frictionSessions) { session in
                        frictionSessionRow(session, p: p)
                    }
                }
            }
        }
        .padding(16)
        .background(cardSurface(p: p))
        .overlay(cardBorder(p: p))
    }

    @ViewBuilder
    private func frictionSessionRow(_ session: HQInsightsFrictionSession, p: Theme.Palette) -> some View {
        let severityColor = session.frictionScore >= 50 ? Theme.Status.waiting : Theme.Status.errored

        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .center, spacing: 8) {
                Text("\(session.frictionScore)")
                    .font(HQTypography.caption.weight(.bold).monospacedDigit())
                    .foregroundStyle(severityColor)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 3)
                    .background(Capsule().fill(severityColor.opacity(0.14)))
                    .overlay(Capsule().strokeBorder(severityColor.opacity(0.35), lineWidth: 1))

                Text(Self.agentDisplayName(session.agent))
                    .font(HQTypography.caption.weight(.medium))
                    .foregroundStyle(p.fg)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(RoundedRectangle(cornerRadius: 5, style: .continuous).fill(p.rowSelected.opacity(0.6)))

                if !session.project.isEmpty {
                    Text(session.project)
                        .font(HQTypography.rowTitle)
                        .foregroundStyle(p.fg)
                        .lineLimit(1)
                        .truncationMode(.middle)
                } else {
                    Text(session.sessionId)
                        .font(Theme.Font.mono)
                        .foregroundStyle(p.fg2)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }

                Spacer(minLength: 8)

                if session.lastAt > 0 {
                    Text(Self.relativeTime(unixSeconds: session.lastAt, zh: zh))
                        .font(HQTypography.caption)
                        .foregroundStyle(p.fg3)
                        .lineLimit(1)
                }
            }

            Text(
                l10n.tr(
                    "\(session.prompts) prompts · \(session.turns) turns · \(session.corrections) corrections · \(session.toolErrors) tool errors · \(session.toolLoops) loops",
                    "\(session.prompts) 条 Prompt · \(session.turns) 轮 · \(session.corrections) 次纠偏 · \(session.toolErrors) 次工具报错 · \(session.toolLoops) 次循环"
                )
            )
            .font(HQTypography.caption.monospacedDigit())
            .foregroundStyle(p.fg2)

            if !session.frictionReasons.isEmpty {
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 130), spacing: 6)], alignment: .leading, spacing: 6) {
                    ForEach(session.frictionReasons, id: \.self) { reason in
                        Text(formatFrictionReason(reason))
                            .font(HQTypography.caption)
                            .foregroundStyle(severityColor)
                            .lineLimit(1)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 3)
                            .background(
                                RoundedRectangle(cornerRadius: 5, style: .continuous)
                                    .fill(severityColor.opacity(0.10))
                            )
                    }
                }
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: 8, style: .continuous).fill(p.rowSelected.opacity(0.32)))
        .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
    }

    // MARK: - Helpers & Formatting

    private func cardSurface(p: Theme.Palette) -> some View {
        RoundedRectangle(cornerRadius: 10, style: .continuous)
            .fill(p.rowSelected.opacity(0.24))
    }

    private func cardBorder(p: Theme.Palette) -> some View {
        RoundedRectangle(cornerRadius: 10, style: .continuous)
            .strokeBorder(p.divider, lineWidth: 1)
    }

    private func mergedOptions(_ values: [String], current: String) -> [String] {
        var result = values
        if !current.isEmpty, !result.contains(where: { $0.caseInsensitiveCompare(current) == .orderedSame }) {
            result.append(current)
            result.sort()
        }
        return result
    }

    private func indexFreshnessCaption(_ meta: HQInsightsIndexMeta) -> String {
        guard meta.lastSyncAt > 0 else {
            return l10n.tr("Not synced yet", "尚未同步")
        }
        let age = Self.relativeTime(unixSeconds: meta.lastSyncAt, zh: zh)
        let size = Self.formatBytes(meta.indexBytes)
        return l10n.tr(
            "\(meta.trackedFiles) files · \(size) · \(age)",
            "\(meta.trackedFiles) 文件 · \(size) · \(age)"
        )
    }

    private func heatmapLevel(count: Int, maxCell: Int) -> Int {
        guard count > 0, maxCell > 0 else { return 0 }
        let ratio = Double(count) / Double(maxCell)
        if ratio >= 0.75 { return 4 }
        if ratio >= 0.50 { return 3 }
        if ratio >= 0.25 { return 2 }
        return 1
    }

    private func heatmapFill(level: Int, base: Color, p: Theme.Palette) -> Color {
        switch level {
        case 0: return p.rowSelected.opacity(0.55)
        case 1: return base.opacity(0.24)
        case 2: return base.opacity(0.46)
        case 3: return base.opacity(0.72)
        default: return base
        }
    }

    private func agentColor(_ agent: String) -> Color {
        switch agent.lowercased() {
        case "claude": return Color(hex: 0xD97757)
        case "codex": return scheme == .dark ? Theme.Quota.blueDark : Theme.Quota.blueLight
        case "agy": return Theme.Status.working
        case "kimi": return Color(hex: 0x8B5CF6)
        case "opencode": return Theme.Status.idle
        case "dsh": return Theme.Status.errored
        default: return Theme.Status.none
        }
    }

    private func promptBucketTitle(_ id: String) -> String {
        switch id {
        case "grounded":
            return l10n.tr("Grounded (files / logs / images)", "有据（文件 / 日志 / 截图）")
        case "structured":
            return l10n.tr("Structured (detailed / multi-line)", "结构化（长文 / 多行）")
        case "medium":
            return l10n.tr("Medium", "中等长度")
        case "short_vague":
            return l10n.tr("Short & vague", "简短模糊")
        default:
            return id
        }
    }

    private func formatFrictionReason(_ reason: String) -> String {
        if reason.hasPrefix("tool_loop:") {
            let value = String(reason.dropFirst("tool_loop:".count))
            return l10n.tr("\(value) tool loop(s)", "\(value) 次工具循环")
        }
        if reason.hasPrefix("high_rework:") {
            let value = String(reason.dropFirst("high_rework:".count))
            return l10n.tr("\(value) rework", "\(value) 返工")
        }
        if reason.hasPrefix("tool_errors:") {
            let value = String(reason.dropFirst("tool_errors:".count))
            return l10n.tr("\(value) tool errors", "\(value) 次工具报错")
        }
        if reason == "long_rework_session" {
            return l10n.tr("Long rework session", "长轮次返工")
        }
        return reason
    }

    static func agentDisplayName(_ raw: String) -> String {
        switch raw.lowercased() {
        case "claude": return "Claude Code"
        case "codex": return "Codex"
        case "agy": return "Antigravity"
        case "kimi": return "Kimi Code"
        case "opencode": return "OpenCode"
        case "dsh": return "DeepSeek"
        default: return raw.isEmpty ? "Unknown" : raw
        }
    }

    static func formatInt(_ n: Int) -> String {
        NumberFormatter.localizedString(from: NSNumber(value: n), number: .decimal)
    }

    static func formatCompactTokens(_ n: Int64) -> String {
        switch n {
        case 1_000_000_000...:
            return String(format: "%.1fB", Double(n) / 1e9)
        case 1_000_000...:
            return String(format: "%.1fM", Double(n) / 1e6)
        case 1_000...:
            return String(format: "%.1fK", Double(n) / 1e3)
        default:
            return "\(n)"
        }
    }

    static func formatPct0(_ rate: Double) -> String {
        String(format: "%.0f%%", max(0, min(1, rate)) * 100)
    }

    static func formatPct1(_ rate: Double) -> String {
        String(format: "%.1f%%", max(0, min(1, rate)) * 100)
    }

    static func formatBytes(_ bytes: Int64) -> String {
        if bytes >= 1_048_576 {
            return String(format: "%.1f MB", Double(bytes) / 1_048_576.0)
        }
        if bytes >= 1024 {
            return String(format: "%.0f KB", Double(bytes) / 1024.0)
        }
        return "\(max(0, bytes)) B"
    }

    static func relativeTime(unixSeconds: Int64, now: Date = Date(), zh: Bool) -> String {
        let delta = max(0, Int(now.timeIntervalSince1970) - Int(unixSeconds))
        if delta < 60 {
            return zh ? "刚刚" : "just now"
        }
        let minutes = delta / 60
        if minutes < 60 {
            return zh ? "\(minutes) 分钟前" : "\(minutes)m ago"
        }
        let hours = minutes / 60
        if hours < 24 {
            return zh ? "\(hours) 小时前" : "\(hours)h ago"
        }
        let days = hours / 24
        return zh ? "\(days) 天前" : "\(days)d ago"
    }
}
