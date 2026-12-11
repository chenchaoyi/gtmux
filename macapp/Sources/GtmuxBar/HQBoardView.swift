import AppKit
import SwiftUI

/// View mode toggle for the Situation Board.
enum HQBoardViewMode: String, CaseIterable, Identifiable {
    case briefing
    case raw

    var id: String { rawValue }

    func title(_ l10n: L10n) -> String {
        switch self {
        case .briefing: return l10n.tr("Briefing", "态势")
        case .raw: return l10n.tr("Raw", "原文")
        }
    }
}

/// Quick filter pills for slicing the executive Situation Board.
enum HQBoardFilter: String, CaseIterable, Identifiable {
    case all
    case attention
    case active
    case idle
    case handoffs

    var id: String { rawValue }

    func title(_ l10n: L10n) -> String {
        switch self {
        case .all: return l10n.tr("All", "全部")
        case .attention: return l10n.tr("Attention", "待处理")
        case .active: return l10n.tr("Active", "运行中")
        case .idle: return l10n.tr("Idle", "空闲")
        case .handoffs: return l10n.tr("Handoffs", "交接")
        }
    }
}

/// Pure sorting and filtering helpers for the structured Situation Board.
enum HQBoardPresentation {
    /// Priority rank for live fleet panes: Attention -> Active -> Supervisor -> Idle -> Gone.
    static func categoryRank(_ category: String) -> Int {
        switch category {
        case "attention": return 0
        case "active": return 1
        case "supervisor": return 2
        case "idle": return 3
        case "gone": return 4
        case "shell": return 5
        case "reaped": return 6
        default: return 3
        }
    }

    static func primaryPanes(from structured: BoardStructured, filter: HQBoardFilter, query: String) -> [BoardPaneItem] {
        let base = structured.panes.filter { pane in
            guard !pane.isReaped, pane.category != "shell", pane.category != "reaped" else { return false }
            switch filter {
            case .all: return true
            case .attention: return pane.category == "attention" || pane.liveStatus == "waiting" || !pane.liveError.isEmpty || !pane.yourCall.isEmpty
            case .active: return pane.category == "active" || pane.liveStatus == "working"
            case .idle: return pane.category == "idle" || pane.category == "supervisor"
            case .handoffs: return false
            }
        }
        let searched = base.filter { matches(pane: $0, query: query) }
        return searched.enumerated()
            .sorted { lhs, rhs in
                let rl = categoryRank(lhs.element.category)
                let rr = categoryRank(rhs.element.category)
                if rl != rr { return rl < rr }
                return lhs.offset < rhs.offset
            }
            .map(\.element)
    }

    static func shellPanes(from structured: BoardStructured, filter: HQBoardFilter, query: String) -> [BoardPaneItem] {
        guard filter == .all || filter == .idle else { return [] }
        return structured.panes.filter { !$0.isReaped && $0.category == "shell" && matches(pane: $0, query: query) }
    }

    static func reapedPanes(from structured: BoardStructured, filter: HQBoardFilter, query: String) -> [BoardPaneItem] {
        guard filter == .all else { return [] }
        let combined = structured.reaped + structured.panes.filter { $0.isReaped || $0.category == "reaped" }
        var seen: Set<String> = []
        return combined.filter { pane in
            guard seen.insert(pane.id).inserted else { return false }
            return matches(pane: pane, query: query)
        }
    }

    static func untrackedPanes(from structured: BoardStructured, filter: HQBoardFilter, query: String) -> [BoardUntrackedPane] {
        guard filter != .handoffs else { return [] }
        return structured.untrackedPanes.filter { pane in
            switch filter {
            case .all: break
            case .attention: if pane.status != "waiting" && pane.status != "errored" { return false }
            case .active: if pane.status != "working" { return false }
            case .idle: if pane.status != "idle" && !pane.status.isEmpty { return false }
            case .handoffs: return false
            }
            return matchesQuery([pane.paneId, pane.loc, pane.agent, pane.status, pane.role, pane.task], query: query)
        }
    }

    static func decisions(from structured: BoardStructured, filter: HQBoardFilter, query: String) -> [BoardDecision] {
        guard filter == .all || filter == .attention else { return [] }
        return structured.decisions.filter { d in
            matchesQuery(["#\(d.number)", d.group, d.headline, d.detail, d.matterId], query: query)
        }
    }

    static func handoffs(from structured: BoardStructured, filter: HQBoardFilter, query: String) -> [BoardHandoffGroup] {
        guard filter == .all || filter == .handoffs else { return [] }
        let trimmed = query.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty { return structured.handoffs }
        return structured.handoffs.compactMap { group in
            if matchesQuery([group.date, group.title, group.body], query: trimmed) {
                return group
            }
            let matchingEntries = group.entries.filter { entry in
                matchesQuery([entry.time, entry.headline, entry.body] + entry.panes, query: trimmed)
            }
            guard !matchingEntries.isEmpty else { return nil }
            return BoardHandoffGroup(id: group.id, date: group.date, title: group.title, entries: matchingEntries, body: "")
        }
    }

    static func standing(from structured: BoardStructured, filter: HQBoardFilter, query: String) -> [BoardStandingItem] {
        guard filter == .all else { return [] }
        return structured.standing.filter { matchesQuery([$0.label, $0.body], query: query) }
    }

    static func extraSections(from structured: BoardStructured, filter: HQBoardFilter, query: String) -> [BoardExtraSection] {
        guard filter == .all else { return [] }
        return structured.extraSections.filter { matchesQuery([$0.title, $0.body], query: query) }
    }

    static func needsYouCount(_ structured: BoardStructured) -> Int {
        max(structured.fleet.decisions, structured.decisions.count) + structured.fleet.waiting + structured.fleet.errored
    }

    private static func matches(pane: BoardPaneItem, query: String) -> Bool {
        matchesQuery(
            [pane.paneId, pane.loc, pane.doing, pane.dispatchedBy, pane.priority, pane.state, pane.headline, pane.yourCall, pane.lesson, pane.liveAgent, pane.liveStatus, pane.liveError] + pane.paneIds,
            query: query
        )
    }

    private static func matchesQuery(_ fields: [String], query: String) -> Bool {
        let terms = query.lowercased().split(whereSeparator: { $0.isWhitespace }).map(String.init)
        guard !terms.isEmpty else { return true }
        let hay = fields.joined(separator: " ").lowercased()
        return terms.allSatisfy { hay.contains($0) }
    }
}

/// Executive Situation Board view with live fleet correlation, priority posture,
/// chronological handoffs, standing context, and a raw outline fallback.
struct HQBoardView: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var store: HQResourceStore
    var onAskHQ: ((String) -> Void)? = nil
    var onFocusPane: ((String, @escaping (String?) -> Void) -> Void)? = nil
    @Environment(\.colorScheme) private var scheme

    @State private var mode: HQBoardViewMode = .briefing
    @State private var filter: HQBoardFilter = .all
    @State private var searchQuery = ""
    @State private var expandedPaneIDs: Set<String> = []
    @State private var showShellPanes = false
    @State private var showReapedPanes = false
    @State private var openHandoffGroupIDs: Set<String> = []
    @State private var seededHandoffGroups = false
    @State private var expandedHandoffEntryIDs: Set<String> = []
    @State private var openStanding = false
    @State private var openExtraSectionIDs: Set<String> = []
    @State private var openingPane: String? = nil
    @State private var focusError: String? = nil
    @State private var copiedDecisionID: String? = nil

    private var zh: Bool { l10n.lang == "zh" }

    var body: some View {
        let p = Theme.Palette.of(scheme)
        Group {
            if let board = store.board, board.exists {
                if let structured = board.structured {
                    structuredView(board: board, structured: structured, p: p)
                } else if let text = board.text, !text.isEmpty {
                    legacyFallbackView(board: board, text: text, p: p)
                } else {
                    HQResourceEmpty(l10n.tr("No situation board yet.", "尚无态势板内容。"), p)
                }
            } else {
                HQResourceEmpty(l10n.tr("No situation board yet.", "尚无态势板内容。"), p)
            }
        }
        .environment(\.openURL, OpenURLAction { url in
            guard let pane = BoardPaneReference.target(url) else { return .systemAction }
            focus(pane)
            return .handled
        })
        .alert(l10n.tr("Unable to open pane", "无法打开窗格"), isPresented: Binding(
            get: { focusError != nil }, set: { if !$0 { focusError = nil } }
        )) {
            Button(l10n.tr("OK", "好"), role: .cancel) { focusError = nil }
        } message: {
            Text(focusError ?? "")
        }
    }

    // MARK: - Structured executive view

    @ViewBuilder
    private func structuredView(board: BoardDoc, structured: BoardStructured, p: Theme.Palette) -> some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                commandHeader(freshness: structured.freshness, showModePicker: !(board.text ?? "").isEmpty, p: p)

                if mode == .raw, let text = board.text, !text.isEmpty {
                    BoardOutlineView(
                        markdown: text,
                        p: p,
                        l10n: l10n,
                        snapshot: false,
                        embedded: true,
                        onFocusPane: { focus($0) }
                    )
                } else {
                    kpiStrip(structured: structured, p: p)
                    searchAndFilters(structured: structured, p: p)
                    briefingZones(structured: structured, p: p)
                }
            }
            .frame(maxWidth: 920, alignment: .leading)
            .padding(.horizontal, 20)
            .padding(.vertical, 16)
            .frame(maxWidth: .infinity)
        }
        .onAppear {
            seedHandoffsIfNeeded(structured)
        }
        .onChange(of: structured.handoffs.first?.id) { _, _ in
            seedHandoffsIfNeeded(structured)
        }
    }

    @ViewBuilder
    private func legacyFallbackView(board: BoardDoc, text: String, p: Theme.Palette) -> some View {
        let now = Int64(Date().timeIntervalSince1970)
        let age = board.updatedAt.map { max(0, now - $0) } ?? 0
        let freshness = BoardFreshness(
            updatedAt: board.updatedAt ?? 0,
            ageSec: age,
            stale: age > 6 * 3600,
            bytes: text.utf8.count,
            lines: text.components(separatedBy: "\n").count,
            oversize: false
        )
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                commandHeader(freshness: freshness, showModePicker: false, p: p)
                BoardOutlineView(
                    markdown: text,
                    p: p,
                    l10n: l10n,
                    snapshot: false,
                    embedded: true,
                    onFocusPane: { focus($0) }
                )
            }
            .frame(maxWidth: 920, alignment: .leading)
            .padding(.horizontal, 20)
            .padding(.vertical, 16)
            .frame(maxWidth: .infinity)
        }
    }

    // MARK: - Command header

    @ViewBuilder
    private func commandHeader(freshness: BoardFreshness, showModePicker: Bool, p: Theme.Palette) -> some View {
        let refreshing = store.refreshingPages.contains(.board)
        let warnFreshness = freshness.stale || freshness.oversize
        let dotColor = warnFreshness ? Theme.Status.errored : Theme.Status.idle
        let ageLabel = freshness.updatedAt > 0
            ? boardAgeText(max(0, freshness.ageSec), zh: zh)
            : l10n.tr("Live snapshot", "实时态势")

        HStack(alignment: .center, spacing: 10) {
            HStack(spacing: 6) {
                Circle()
                    .fill(dotColor)
                    .frame(width: 7, height: 7)
                Text(ageLabel)
                    .font(HQTypography.caption.weight(.medium))
                    .foregroundStyle(warnFreshness ? Theme.Status.errored : p.fg2)
                    .lineLimit(1)
                if freshness.stale {
                    Text(l10n.tr("Stale", "已过期"))
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(Theme.Status.errored)
                } else if freshness.oversize {
                    Text(l10n.tr("Oversize", "偏大"))
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(Theme.Status.errored)
                }
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 5)
            .background(
                Capsule().fill(warnFreshness ? Theme.Status.errored.opacity(0.10) : p.rowSelected.opacity(0.55))
            )
            .overlay(
                Capsule().strokeBorder(warnFreshness ? Theme.Status.errored.opacity(0.32) : p.divider, lineWidth: 1)
            )
            .accessibilityIdentifier("hq-board-freshness-pill")

            if freshness.lines > 0 {
                Text(l10n.tr("\(freshness.lines) lines", "\(freshness.lines) 行"))
                    .font(HQTypography.caption.monospacedDigit())
                    .foregroundStyle(p.fg3)
                    .lineLimit(1)
            }

            Spacer(minLength: 8)

            if showModePicker {
                Picker("", selection: $mode) {
                    ForEach(HQBoardViewMode.allCases) { m in
                        Text(m.title(l10n)).tag(m)
                    }
                }
                .labelsHidden()
                .pickerStyle(.segmented)
                .frame(width: 156)
                .accessibilityIdentifier("hq-board-mode-picker")
            }

            Button {
                store.refresh()
            } label: {
                HStack(spacing: 5) {
                    Image(systemName: "arrow.clockwise")
                        .font(.system(size: 12, weight: .medium))
                    Text(l10n.tr("Refresh", "刷新"))
                        .font(HQTypography.caption)
                }
                .foregroundStyle(refreshing ? p.fg3 : p.fg2)
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
            .disabled(refreshing)
            .help(l10n.tr("Refresh Situation Board", "立即刷新态势板"))
            .accessibilityIdentifier("hq-board-refresh")
        }
    }

    // MARK: - 4-Card KPI strip

    @ViewBuilder
    private func kpiStrip(structured: BoardStructured, p: Theme.Palette) -> some View {
        let fleet = structured.fleet
        let needsCount = HQBoardPresentation.needsYouCount(structured)
        let decisionCount = max(fleet.decisions, structured.decisions.count)
        let needsSub: String = {
            if needsCount == 0 { return l10n.tr("All clear", "无需介入") }
            var parts: [String] = []
            if decisionCount > 0 { parts.append(l10n.tr("\(decisionCount) decisions", "\(decisionCount) 项决策")) }
            if fleet.waiting > 0 { parts.append(l10n.tr("\(fleet.waiting) waiting", "\(fleet.waiting) 待输入")) }
            if fleet.errored > 0 { parts.append(l10n.tr("\(fleet.errored) errored", "\(fleet.errored) 异常")) }
            return parts.joined(separator: " · ")
        }()

        let healthTint: Color = {
            switch fleet.resourceTier.lowercased() {
            case "red", "critical": return Theme.Status.waiting
            case "amber", "warn", "yellow": return Theme.Status.errored
            default: return Theme.Status.idle
            }
        }()
        let healthValue: String = {
            switch fleet.resourceTier.lowercased() {
            case "red", "critical": return l10n.tr("Critical", "告警")
            case "amber", "warn", "yellow": return l10n.tr("Watch", "注意")
            default: return l10n.tr("Healthy", "正常")
            }
        }()
        let healthIsAlert = Self.isResourceTierAlert(fleet.resourceTier)
            || fleet.resourceTier.lowercased() == "critical"
            || fleet.resourceTier.lowercased() == "amber"
            || fleet.resourceTier.lowercased() == "warn"
        let healthSub = fleet.resourceSummary.isEmpty ? l10n.tr("Resources nominal", "资源状态正常") : fleet.resourceSummary

        LazyVGrid(columns: [GridItem(.adaptive(minimum: 135), spacing: 10)], spacing: 10) {
            kpiCard(
                label: l10n.tr("Needs You", "待你处理"),
                value: "\(needsCount)",
                subtitle: needsSub,
                accent: needsCount > 0 ? Theme.Status.waiting : p.fg2,
                highlighted: needsCount > 0,
                selected: filter == .attention,
                p: p
            ) {
                filter = filter == .attention ? .all : .attention
            }

            kpiCard(
                label: l10n.tr("Active", "运行中"),
                value: "\(fleet.working)",
                subtitle: l10n.tr("of \(fleet.totalLive) live", "共 \(fleet.totalLive) 个在线"),
                accent: fleet.working > 0 ? Theme.Status.working : p.fg2,
                highlighted: fleet.working > 0,
                selected: filter == .active,
                p: p
            ) {
                filter = filter == .active ? .all : .active
            }

            kpiCard(
                label: l10n.tr("Idle", "空闲"),
                value: "\(fleet.idle)",
                subtitle: l10n.tr("\(fleet.trackedPanes) tracked", "记录 \(fleet.trackedPanes) 个"),
                accent: Theme.Status.idle,
                highlighted: false,
                selected: filter == .idle,
                p: p
            ) {
                filter = filter == .idle ? .all : .idle
            }

            kpiCard(
                label: l10n.tr("System Health", "系统健康"),
                value: healthValue,
                subtitle: healthSub,
                accent: healthTint,
                highlighted: healthIsAlert,
                selected: false,
                p: p,
                action: nil
            )
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("hq-board-kpi-strip")
    }

    @ViewBuilder
    private func kpiCard(
        label: String,
        value: String,
        subtitle: String,
        accent: Color,
        highlighted: Bool,
        selected: Bool,
        p: Theme.Palette,
        action: (() -> Void)?
    ) -> some View {
        let content = VStack(alignment: .leading, spacing: 4) {
            Text(label)
                .font(.system(size: 11.5, weight: .semibold))
                .foregroundStyle(highlighted ? accent : p.fg3)
                .lineLimit(1)
            Text(value)
                .font(.system(size: 20, weight: .bold).monospacedDigit())
                .foregroundStyle(highlighted ? accent : p.fg)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
            Text(subtitle)
                .font(.system(size: 11.5))
                .foregroundStyle(highlighted ? accent.opacity(0.9) : p.fg2)
                .lineLimit(1)
                .truncationMode(.tail)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .fill(highlighted ? accent.opacity(0.08) : p.rowSelected.opacity(0.42))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .strokeBorder(
                    selected ? Color.accentColor : (highlighted ? accent.opacity(0.32) : p.divider),
                    lineWidth: selected ? 1.5 : 1
                )
        )

        if let action {
            Button(action: action) { content }
                .buttonStyle(.plain)
                .modifier(BoardHoverChrome(hoverFill: p.rowSelected.opacity(0.45), cornerRadius: 10))
        } else {
            content
        }
    }

    // MARK: - Search & quick filter pills

    @ViewBuilder
    private func searchAndFilters(structured: BoardStructured, p: Theme.Palette) -> some View {
        let attentionCount = HQBoardPresentation.decisions(from: structured, filter: .attention, query: "").count
            + HQBoardPresentation.primaryPanes(from: structured, filter: .attention, query: "").count
        let activeCount = HQBoardPresentation.primaryPanes(from: structured, filter: .active, query: "").count
        let idleCount = HQBoardPresentation.primaryPanes(from: structured, filter: .idle, query: "").count
        let handoffCount = structured.handoffs.count

        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Image(systemName: "magnifyingglass")
                    .font(.system(size: 14, weight: .medium))
                    .foregroundStyle(p.fg3)
                TextField(
                    l10n.tr("Filter panes, decisions, handoffs…", "搜索窗格、决策或交接记录…"),
                    text: $searchQuery
                )
                .textFieldStyle(.plain)
                .font(HQTypography.body)
                if !searchQuery.isEmpty {
                    Button {
                        searchQuery = ""
                    } label: {
                        Image(systemName: "xmark.circle.fill")
                            .font(.system(size: 14))
                            .foregroundStyle(p.fg3)
                    }
                    .buttonStyle(.plain)
                    .help(l10n.tr("Clear search", "清空搜索"))
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(RoundedRectangle(cornerRadius: 8, style: .continuous).fill(p.rowSelected.opacity(0.42)))
            .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).strokeBorder(p.divider, lineWidth: 1))

            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 6) {
                    filterPill(.all, count: nil, p: p)
                    filterPill(.attention, count: attentionCount, tint: attentionCount > 0 ? Theme.Status.waiting : nil, p: p)
                    filterPill(.active, count: activeCount, tint: activeCount > 0 ? Theme.Status.working : nil, p: p)
                    filterPill(.idle, count: idleCount, p: p)
                    filterPill(.handoffs, count: handoffCount, p: p)
                }
            }
        }
    }

    @ViewBuilder
    private func filterPill(_ item: HQBoardFilter, count: Int?, tint: Color? = nil, p: Theme.Palette) -> some View {
        let selected = filter == item
        let fg: Color = selected ? .white : (tint ?? p.fg2)
        let bg: Color = selected ? Color.accentColor : p.rowSelected.opacity(0.45)
        let border: Color = selected ? Color.accentColor : p.divider

        Button {
            filter = item
        } label: {
            HStack(spacing: 5) {
                Text(item.title(l10n))
                    .font(.system(size: 12.5, weight: selected ? .semibold : .medium))
                if let count {
                    Text("\(count)")
                        .font(.system(size: 11, weight: .semibold).monospacedDigit())
                        .opacity(selected ? 0.92 : 0.8)
                }
            }
            .foregroundStyle(fg)
            .padding(.horizontal, 11)
            .padding(.vertical, 6)
            .background(Capsule().fill(bg))
            .overlay(Capsule().strokeBorder(border, lineWidth: 1))
        }
        .buttonStyle(.plain)
        .modifier(BoardHoverChrome(hoverFill: selected ? Color.clear : p.rowSelected.opacity(0.65), cornerRadius: 14))
        .accessibilityAddTraits(selected ? .isSelected : [])
    }

    // MARK: - Briefing zones

    @ViewBuilder
    private func briefingZones(structured: BoardStructured, p: Theme.Palette) -> some View {
        let decisions = HQBoardPresentation.decisions(from: structured, filter: filter, query: searchQuery)
        let primaryPanes = HQBoardPresentation.primaryPanes(from: structured, filter: filter, query: searchQuery)
        let untracked = HQBoardPresentation.untrackedPanes(from: structured, filter: filter, query: searchQuery)
        let shellPanes = HQBoardPresentation.shellPanes(from: structured, filter: filter, query: searchQuery)
        let reapedPanes = HQBoardPresentation.reapedPanes(from: structured, filter: filter, query: searchQuery)
        let handoffs = HQBoardPresentation.handoffs(from: structured, filter: filter, query: searchQuery)
        let standing = HQBoardPresentation.standing(from: structured, filter: filter, query: searchQuery)
        let extras = HQBoardPresentation.extraSections(from: structured, filter: filter, query: searchQuery)

        let nothingVisible = decisions.isEmpty && primaryPanes.isEmpty && untracked.isEmpty
            && shellPanes.isEmpty && reapedPanes.isEmpty && handoffs.isEmpty
            && standing.isEmpty && extras.isEmpty

        if nothingVisible {
            VStack(spacing: 10) {
                Text(l10n.tr("No matching items on the Situation Board.", "态势板中没有匹配的内容。"))
                    .font(HQTypography.body)
                    .foregroundStyle(p.fg2)
                if filter != .all || !searchQuery.isEmpty {
                    Button(l10n.tr("Clear filters", "清除筛选")) {
                        filter = .all
                        searchQuery = ""
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                }
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 36)
        } else {
            if !decisions.isEmpty {
                zoneADecisions(decisions, p: p)
            }

            if !primaryPanes.isEmpty || !untracked.isEmpty || !shellPanes.isEmpty || !reapedPanes.isEmpty {
                zoneBFleet(
                    panes: primaryPanes,
                    untracked: untracked,
                    shells: shellPanes,
                    reaped: reapedPanes,
                    p: p
                )
            }

            if !handoffs.isEmpty {
                zoneCHandoffs(handoffs, p: p)
            }

            if !standing.isEmpty || !extras.isEmpty {
                zoneDStanding(standing: standing, extras: extras, p: p)
            }
        }
    }

    // MARK: - Zone A: Needs Your Decision

    @ViewBuilder
    private func zoneADecisions(_ decisions: [BoardDecision], p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Image(systemName: "exclamationmark.circle.fill")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(Theme.Status.waiting)
                Text(l10n.tr("Needs Your Decision", "需要你拍板"))
                    .font(HQTypography.section)
                    .foregroundStyle(Theme.Status.waiting)
                countBadge(decisions.count, tint: Theme.Status.waiting, p: p)
                Spacer(minLength: 0)
            }

            VStack(alignment: .leading, spacing: 8) {
                ForEach(decisions) { item in
                    decisionCard(item, p: p)
                }
            }
        }
        .padding(14)
        .background(RoundedRectangle(cornerRadius: 12, style: .continuous).fill(Theme.Status.waiting.opacity(0.06)))
        .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).strokeBorder(Theme.Status.waiting.opacity(0.28), lineWidth: 1))
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("hq-board-zone-decisions")
    }

    static func decisionCopyText(number: Int, headline: String) -> String {
        number > 0 ? "#\(number) \(headline)" : headline
    }

    @ViewBuilder
    private func decisionCard(_ item: BoardDecision, p: Theme.Palette) -> some View {
        let replyPrompt = HQPromptBuilder.boardDecisionReply(
            number: item.number,
            headline: item.headline,
            lang: l10n.lang
        )
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .top, spacing: 8) {
                if item.number > 0 {
                    Text("#\(item.number)")
                        .font(.system(size: 11.5, weight: .bold, design: .monospaced))
                        .foregroundStyle(Theme.Status.waiting)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 2)
                        .background(Theme.Status.waiting.opacity(0.14), in: RoundedRectangle(cornerRadius: 5, style: .continuous))
                }
                if !item.group.isEmpty {
                    Text(item.group)
                        .font(.system(size: 11, weight: .medium))
                        .foregroundStyle(p.fg2)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2)
                        .background(p.rowSelected.opacity(0.7), in: RoundedRectangle(cornerRadius: 5, style: .continuous))
                }
                mdSpansText(Markdown.parseInline(item.headline), size: HQTypography.Role.rowTitle.size, weight: .semibold, p: p, paneLinks: true)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }

            if !item.detail.isEmpty {
                MarkdownBlocks(blocks: Markdown.parseBlocks(item.detail), p: p, spacing: 6, paneLinks: true)
                    .padding(.leading, item.number > 0 ? 4 : 0)
            }

            HStack(spacing: 8) {
                if let onAskHQ {
                    Button {
                        onAskHQ(replyPrompt)
                    } label: {
                        HStack(spacing: 5) {
                            Image(systemName: "bubble.left")
                                .font(.system(size: 12, weight: .medium))
                            Text(l10n.tr("Reply in HQ", "回复 HQ"))
                                .font(.system(size: 12, weight: .medium))
                        }
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.small)
                }

                Button {
                    NSPasteboard.general.clearContents()
                    NSPasteboard.general.setString(Self.decisionCopyText(number: item.number, headline: item.headline), forType: .string)
                    copiedDecisionID = item.id
                    DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                        if copiedDecisionID == item.id { copiedDecisionID = nil }
                    }
                } label: {
                    HStack(spacing: 5) {
                        Image(systemName: copiedDecisionID == item.id ? "checkmark" : "doc.on.doc")
                            .font(.system(size: 12, weight: .medium))
                        Text(copiedDecisionID == item.id ? l10n.tr("Copied", "已复制") : l10n.tr("Copy", "复制"))
                            .font(.system(size: 12, weight: .medium))
                    }
                }
                .buttonStyle(.bordered)
                .controlSize(.small)

                Spacer(minLength: 0)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: 9, style: .continuous).fill(Color(nsColor: .controlBackgroundColor).opacity(0.85)))
        .overlay(RoundedRectangle(cornerRadius: 9, style: .continuous).strokeBorder(Theme.Status.waiting.opacity(0.18), lineWidth: 1))
    }

    // MARK: - Zone B: Live Fleet Posture

    @ViewBuilder
    private func zoneBFleet(
        panes: [BoardPaneItem],
        untracked: [BoardUntrackedPane],
        shells: [BoardPaneItem],
        reaped: [BoardPaneItem],
        p: Theme.Palette
    ) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Image(systemName: "rectangle.stack")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(p.fg2)
                Text(l10n.tr("Live Fleet Posture", "实时舰队态势"))
                    .font(HQTypography.section)
                    .foregroundStyle(p.fg)
                countBadge(panes.count, p: p)
                Spacer(minLength: 0)
            }

            if !untracked.isEmpty {
                untrackedStrip(untracked, p: p)
            }

            if !panes.isEmpty {
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(panes) { pane in
                        paneCard(pane, p: p)
                    }
                }
            }

            if !shells.isEmpty {
                collapsiblePaneDrawer(
                    title: l10n.tr("Shell panes", "终端 Shell"),
                    count: shells.count,
                    isOpen: $showShellPanes,
                    panes: shells,
                    p: p
                )
            }

            if !reaped.isEmpty {
                collapsiblePaneDrawer(
                    title: l10n.tr("Reaped & completed", "已回收与完成"),
                    count: reaped.count,
                    isOpen: $showReapedPanes,
                    panes: reaped,
                    p: p
                )
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("hq-board-zone-fleet")
    }

    @ViewBuilder
    private func paneCard(_ pane: BoardPaneItem, p: Theme.Palette) -> some View {
        let isExpanded = expandedPaneIDs.contains(pane.id)
        let dotColor = statusColor(for: pane)
        let title = !pane.doing.isEmpty ? pane.doing : (!pane.loc.isEmpty ? pane.loc : pane.paneId)
        let showLoc = !pane.loc.isEmpty && pane.loc != title
        let isAttention = pane.category == "attention" || pane.liveStatus == "waiting" || !pane.yourCall.isEmpty
        let canJump = !pane.paneId.isEmpty && pane.category != "gone" && !pane.isReaped

        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .center, spacing: 8) {
                Button {
                    toggleSet(&expandedPaneIDs, id: pane.id)
                } label: {
                    VStack(alignment: .leading, spacing: 4) {
                        HStack(alignment: .center, spacing: 8) {
                            Circle()
                                .fill(dotColor)
                                .frame(width: 8, height: 8)
                            if !pane.paneId.isEmpty {
                                monoPill(pane.paneId, p: p)
                            }
                            Text(title)
                                .font(HQTypography.rowTitle)
                                .foregroundStyle(p.fg)
                                .lineLimit(1)
                                .truncationMode(.tail)
                            if showLoc {
                                Text(pane.loc)
                                    .font(.system(size: 11.5, design: .monospaced))
                                    .foregroundStyle(p.fg3)
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                            if !pane.liveAgent.isEmpty {
                                agentBadge(pane.liveAgent, supervisor: pane.category == "supervisor" || pane.liveRole == "supervisor", p: p)
                            } else if pane.category == "supervisor" || pane.liveRole == "supervisor" {
                                agentBadge("HQ", supervisor: true, p: p)
                            }
                            Spacer(minLength: 4)
                        }

                        if !pane.headline.isEmpty {
                            mdSpansText(Markdown.parseInline(pane.headline), size: HQTypography.Role.caption.size, weight: .regular, p: p, paneLinks: false)
                                .foregroundStyle(p.fg2)
                                .lineLimit(isExpanded ? nil : 2)
                                .multilineTextAlignment(.leading)
                                .fixedSize(horizontal: false, vertical: true)
                                .padding(.leading, 16)
                        }
                    }
                    .padding(.horizontal, 12)
                    .padding(.vertical, 10)
                    .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .modifier(BoardHoverChrome(hoverFill: p.rowSelected.opacity(0.55), cornerRadius: 9))
                .accessibilityValue(l10n.tr(isExpanded ? "Expanded" : "Collapsed", isExpanded ? "已展开" : "已收起"))

                if canJump {
                    openPaneButton(pane.paneId, p: p)
                }

                Button {
                    toggleSet(&expandedPaneIDs, id: pane.id)
                } label: {
                    BoardDisclosureGlyph(expanded: isExpanded, p: p)
                }
                .buttonStyle(.plain)
                .padding(.trailing, 8)
                .accessibilityLabel(l10n.tr(isExpanded ? "Collapse details" : "Expand details", isExpanded ? "收起详情" : "展开详情"))
            }

            if isExpanded {
                Divider().overlay(p.divider)
                VStack(alignment: .leading, spacing: 8) {
                    if !pane.liveError.isEmpty {
                        HStack(alignment: .top, spacing: 6) {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .font(.system(size: 13))
                                .foregroundStyle(Theme.Status.errored)
                            Text(pane.liveError)
                                .font(HQTypography.caption)
                                .foregroundStyle(Theme.Status.errored)
                                .textSelection(.enabled)
                        }
                        .padding(8)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Theme.Status.errored.opacity(0.08), in: RoundedRectangle(cornerRadius: 6, style: .continuous))
                    }

                    if !pane.yourCall.isEmpty {
                        HStack(alignment: .top, spacing: 6) {
                            Image(systemName: "hand.raised.fill")
                                .font(.system(size: 13))
                                .foregroundStyle(Theme.Status.waiting)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(l10n.tr("Your call", "等你定"))
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundStyle(Theme.Status.waiting)
                                mdSpansText(Markdown.parseInline(pane.yourCall), size: HQTypography.Role.caption.size, weight: .regular, p: p, paneLinks: true)
                                    .textSelection(.enabled)
                            }
                        }
                        .padding(8)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Theme.Status.waiting.opacity(0.07), in: RoundedRectangle(cornerRadius: 6, style: .continuous))
                    }

                    if !pane.state.isEmpty {
                        MarkdownBlocks(blocks: Markdown.parseBlocks(pane.state), p: p, spacing: 6, paneLinks: true)
                    }

                    if !pane.lesson.isEmpty {
                        HStack(alignment: .top, spacing: 8) {
                            Text(l10n.tr("Lesson", "经验"))
                                .font(.system(size: 11.5, weight: .semibold))
                                .foregroundStyle(p.fg3)
                                .frame(minWidth: 72, alignment: .leading)
                            mdSpansText(Markdown.parseInline(pane.lesson), size: HQTypography.Role.caption.size, weight: .regular, p: p, paneLinks: true)
                        }
                    }

                    let meta = paneMetadataParts(pane)
                    if !meta.isEmpty {
                        Text(meta.joined(separator: " · "))
                            .font(.system(size: 11.5))
                            .foregroundStyle(p.fg3)
                            .textSelection(.enabled)
                    }
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
            }
        }
        .background(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .fill(isAttention ? Theme.Status.waiting.opacity(0.05) : p.rowSelected.opacity(0.32))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .strokeBorder(isAttention ? Theme.Status.waiting.opacity(0.28) : p.divider, lineWidth: 1)
        )
    }

    @ViewBuilder
    private func untrackedStrip(_ untracked: [BoardUntrackedPane], p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 6) {
                Image(systemName: "sparkle.magnifyingglass")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(Theme.Status.errored)
                Text(l10n.tr("Not yet on board", "尚未记入态势板"))
                    .font(.system(size: 12.5, weight: .semibold))
                    .foregroundStyle(Theme.Status.errored)
                countBadge(untracked.count, tint: Theme.Status.errored, p: p)
                Spacer(minLength: 0)
            }
            ForEach(untracked) { item in
                HStack(spacing: 8) {
                    Circle()
                        .fill(statusColor(rawStatus: item.status))
                        .frame(width: 7, height: 7)
                    monoPill(item.paneId, p: p)
                    if !item.agent.isEmpty {
                        agentBadge(item.agent, supervisor: item.role == "supervisor", p: p)
                    }
                    Text(item.task.isEmpty ? item.loc : item.task)
                        .font(HQTypography.caption)
                        .foregroundStyle(p.fg)
                        .lineLimit(1)
                        .truncationMode(.tail)
                    Spacer(minLength: 4)
                    openPaneButton(item.paneId, p: p)
                }
                .padding(.vertical, 3)
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(Theme.Status.errored.opacity(0.07)))
        .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).strokeBorder(Theme.Status.errored.opacity(0.25), lineWidth: 1))
    }

    @ViewBuilder
    private func collapsiblePaneDrawer(
        title: String,
        count: Int,
        isOpen: Binding<Bool>,
        panes: [BoardPaneItem],
        p: Theme.Palette
    ) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            Button {
                isOpen.wrappedValue.toggle()
            } label: {
                HStack(spacing: 8) {
                    BoardDisclosureGlyph(expanded: isOpen.wrappedValue, p: p)
                    Text(title)
                        .font(HQTypography.rowTitle)
                        .foregroundStyle(p.fg2)
                    countBadge(count, p: p)
                    Spacer(minLength: 0)
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 8)
                .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .modifier(BoardHoverChrome(hoverFill: p.rowSelected.opacity(0.5), cornerRadius: 9))
            .accessibilityValue(l10n.tr(isOpen.wrappedValue ? "Expanded" : "Collapsed", isOpen.wrappedValue ? "已展开" : "已收起"))

            if isOpen.wrappedValue {
                Divider().overlay(p.divider)
                VStack(alignment: .leading, spacing: 6) {
                    ForEach(panes) { pane in
                        HStack(spacing: 8) {
                            Circle()
                                .fill(statusColor(for: pane))
                                .frame(width: 7, height: 7)
                            if !pane.paneId.isEmpty {
                                monoPill(pane.paneId, p: p)
                            }
                            Text(!pane.doing.isEmpty ? pane.doing : pane.loc)
                                .font(HQTypography.caption.weight(.medium))
                                .foregroundStyle(p.fg)
                                .lineLimit(1)
                            if !pane.headline.isEmpty {
                                mdSpansText(Markdown.parseInline(pane.headline), size: 12, weight: .regular, p: p, paneLinks: false)
                                    .foregroundStyle(p.fg3)
                                    .lineLimit(1)
                            }
                            Spacer(minLength: 4)
                            if !pane.paneId.isEmpty && pane.livePresent && !pane.isReaped {
                                openPaneButton(pane.paneId, p: p)
                            }
                        }
                        .padding(.vertical, 4)
                    }
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 8)
            }
        }
        .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(p.rowSelected.opacity(0.24)))
        .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
    }

    // MARK: - Zone C: Recent Handoffs

    @ViewBuilder
    private func zoneCHandoffs(_ handoffs: [BoardHandoffGroup], p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Image(systemName: "clock.arrow.circlepath")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(p.fg2)
                Text(l10n.tr("Recent Handoffs", "近期交接记录"))
                    .font(HQTypography.section)
                    .foregroundStyle(p.fg)
                countBadge(handoffs.count, p: p)
                Spacer(minLength: 0)
            }

            VStack(alignment: .leading, spacing: 8) {
                ForEach(handoffs) { group in
                    handoffGroupCard(group, p: p)
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("hq-board-zone-handoffs")
    }

    @ViewBuilder
    private func handoffGroupCard(_ group: BoardHandoffGroup, p: Theme.Palette) -> some View {
        let isOpen = openHandoffGroupIDs.contains(group.id)
        VStack(alignment: .leading, spacing: 0) {
            Button {
                toggleSet(&openHandoffGroupIDs, id: group.id)
            } label: {
                HStack(spacing: 8) {
                    BoardDisclosureGlyph(expanded: isOpen, p: p)
                    if !group.date.isEmpty {
                        monoPill(group.date, p: p)
                    }
                    Text(group.title.isEmpty ? group.date : group.title)
                        .font(HQTypography.rowTitle)
                        .foregroundStyle(p.fg)
                        .lineLimit(2)
                        .multilineTextAlignment(.leading)
                    Spacer(minLength: 8)
                    if !group.entries.isEmpty {
                        countBadge(group.entries.count, p: p)
                    }
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 8)
                .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .modifier(BoardHoverChrome(hoverFill: p.rowSelected.opacity(0.55), cornerRadius: 9))
            .accessibilityValue(l10n.tr(isOpen ? "Expanded" : "Collapsed", isOpen ? "已展开" : "已收起"))

            if isOpen {
                Divider().overlay(p.divider)
                if !group.entries.isEmpty {
                    VStack(alignment: .leading, spacing: 6) {
                        ForEach(group.entries) { entry in
                            handoffEntryRow(entry, p: p)
                        }
                    }
                    .padding(10)
                } else if !group.body.isEmpty {
                    MarkdownBlocks(blocks: Markdown.parseBlocks(group.body), p: p, spacing: 8, clampProse: true, paneLinks: true)
                        .padding(12)
                }
            }
        }
        .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(p.rowSelected.opacity(0.28)))
        .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
    }

    @ViewBuilder
    private func handoffEntryRow(_ entry: BoardHandoffEntry, p: Theme.Palette) -> some View {
        let hasBody = !entry.body.isEmpty
        let isExpanded = expandedHandoffEntryIDs.contains(entry.id)

        VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .top, spacing: 8) {
                Button {
                    if hasBody { toggleSet(&expandedHandoffEntryIDs, id: entry.id) }
                } label: {
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        if !entry.time.isEmpty {
                            Text(entry.time)
                                .font(.system(size: 11, weight: .bold, design: .monospaced))
                                .foregroundStyle(p.fg)
                                .padding(.horizontal, 6)
                                .padding(.vertical, 2)
                                .background(p.rowSelected.opacity(0.7), in: RoundedRectangle(cornerRadius: 5, style: .continuous))
                        }
                        mdSpansText(Markdown.parseInline(entry.headline), size: HQTypography.Role.body.size - 1, weight: .medium, p: p, paneLinks: false)
                            .lineLimit(isExpanded ? nil : 2)
                            .multilineTextAlignment(.leading)
                            .fixedSize(horizontal: false, vertical: true)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .padding(.vertical, 4)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .disabled(!hasBody)

                if !entry.panes.isEmpty {
                    HStack(spacing: 4) {
                        ForEach(entry.panes.prefix(4), id: \.self) { paneID in
                            Button {
                                focus(paneID)
                            } label: {
                                Text(paneID)
                                    .font(.system(size: 11, weight: .medium, design: .monospaced))
                                    .foregroundStyle(Color.accentColor)
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 2)
                                    .background(Color.accentColor.opacity(0.10), in: RoundedRectangle(cornerRadius: 5, style: .continuous))
                                    .overlay(RoundedRectangle(cornerRadius: 5, style: .continuous).strokeBorder(Color.accentColor.opacity(0.25), lineWidth: 1))
                            }
                            .buttonStyle(.plain)
                            .modifier(BoardHoverChrome(hoverFill: Color.accentColor.opacity(0.12), cornerRadius: 5))
                            .help(l10n.tr("Open pane \(paneID)", "跳转到窗格 \(paneID)"))
                        }
                    }
                }

                if hasBody {
                    Button {
                        toggleSet(&expandedHandoffEntryIDs, id: entry.id)
                    } label: {
                        BoardDisclosureGlyph(expanded: isExpanded, p: p)
                    }
                    .buttonStyle(.plain)
                }
            }

            if isExpanded, hasBody {
                MarkdownBlocks(blocks: Markdown.parseBlocks(entry.body), p: p, spacing: 6, paneLinks: true)
                    .padding(.leading, entry.time.isEmpty ? 4 : 52)
                    .padding(.top, 2)
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 6)
        .background(RoundedRectangle(cornerRadius: 8, style: .continuous).fill(Color(nsColor: .controlBackgroundColor).opacity(0.55)))
        .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
    }

    // MARK: - Zone D: Standing Context & Extra Sections

    @ViewBuilder
    private func zoneDStanding(standing: [BoardStandingItem], extras: [BoardExtraSection], p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            if !standing.isEmpty {
                VStack(alignment: .leading, spacing: 0) {
                    Button {
                        openStanding.toggle()
                    } label: {
                        HStack(spacing: 8) {
                            BoardDisclosureGlyph(expanded: openStanding, p: p)
                            Image(systemName: "shield.lefthalf.filled")
                                .font(.system(size: 14, weight: .semibold))
                                .foregroundStyle(p.fg2)
                            Text(l10n.tr("Standing Context", "常备边界"))
                                .font(HQTypography.rowTitle)
                                .foregroundStyle(p.fg)
                            countBadge(standing.count, p: p)
                            Spacer(minLength: 0)
                        }
                        .padding(.horizontal, 10)
                        .padding(.vertical, 8)
                        .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .modifier(BoardHoverChrome(hoverFill: p.rowSelected.opacity(0.55), cornerRadius: 9))

                    if openStanding {
                        Divider().overlay(p.divider)
                        VStack(alignment: .leading, spacing: 8) {
                            ForEach(standing) { item in
                                VStack(alignment: .leading, spacing: 4) {
                                    if !item.label.isEmpty {
                                        Text(item.label)
                                            .font(HQTypography.caption.weight(.semibold))
                                            .foregroundStyle(p.fg)
                                    }
                                    if !item.body.isEmpty {
                                        MarkdownBlocks(blocks: Markdown.parseBlocks(item.body), p: p, spacing: 6, paneLinks: true)
                                    }
                                }
                                .padding(10)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .background(RoundedRectangle(cornerRadius: 8, style: .continuous).fill(Color(nsColor: .controlBackgroundColor).opacity(0.55)))
                                .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
                            }
                        }
                        .padding(10)
                    }
                }
                .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(p.rowSelected.opacity(0.24)))
                .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
            }

            ForEach(extras) { sec in
                let isOpen = openExtraSectionIDs.contains(sec.id)
                VStack(alignment: .leading, spacing: 0) {
                    Button {
                        toggleSet(&openExtraSectionIDs, id: sec.id)
                    } label: {
                        HStack(spacing: 8) {
                            BoardDisclosureGlyph(expanded: isOpen, p: p)
                            Text(sec.title)
                                .font(HQTypography.rowTitle)
                                .foregroundStyle(p.fg)
                                .lineLimit(2)
                                .multilineTextAlignment(.leading)
                            Spacer(minLength: 0)
                        }
                        .padding(.horizontal, 10)
                        .padding(.vertical, 8)
                        .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .modifier(BoardHoverChrome(hoverFill: p.rowSelected.opacity(0.55), cornerRadius: 9))

                    if isOpen, !sec.body.isEmpty {
                        Divider().overlay(p.divider)
                        MarkdownBlocks(blocks: Markdown.parseBlocks(sec.body), p: p, spacing: 8, foldRows: true, clampProse: true, paneLinks: true)
                            .padding(12)
                    }
                }
                .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(p.rowSelected.opacity(0.24)))
                .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("hq-board-zone-standing")
    }

    // MARK: - Shared chips & helpers

    @ViewBuilder
    private func openPaneButton(_ paneID: String, p: Theme.Palette) -> some View {
        let busy = openingPane == paneID
        Button {
            focus(paneID)
        } label: {
            HStack(spacing: 4) {
                if busy {
                    ProgressView().controlSize(.mini)
                } else {
                    Image(systemName: "arrow.up.forward.square")
                        .font(.system(size: 12, weight: .medium))
                }
                Text(l10n.tr("Open \(paneID)", "打开 \(paneID)"))
                    .font(.system(size: 11.5, weight: .medium))
            }
            .foregroundStyle(Color.accentColor)
            .padding(.horizontal, 8)
            .padding(.vertical, 5)
            .background(Color.accentColor.opacity(0.10), in: RoundedRectangle(cornerRadius: 6, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 6, style: .continuous).strokeBorder(Color.accentColor.opacity(0.25), lineWidth: 1))
        }
        .buttonStyle(.plain)
        .disabled(openingPane != nil)
        .modifier(BoardHoverChrome(hoverFill: Color.accentColor.opacity(0.14), cornerRadius: 6))
        .help(l10n.tr("Jump to tmux pane \(paneID)", "跳转到 tmux 窗格 \(paneID)"))
    }

    static func isResourceTierAlert(_ tier: String) -> Bool {
        let lower = tier.lowercased()
        return lower == "red" || lower == "yellow"
    }

    @ViewBuilder
    private func monoPill(_ text: String, p: Theme.Palette) -> some View {
        Text(text)
            .font(.system(size: 11, weight: .medium, design: .monospaced))
            .foregroundStyle(p.fg2)
            .fixedSize()
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(p.rowSelected.opacity(0.75), in: RoundedRectangle(cornerRadius: 5, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 5, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
    }

    @ViewBuilder
    private func agentBadge(_ agent: String, supervisor: Bool, p: Theme.Palette) -> some View {
        let tint: Color = supervisor ? Color.accentColor : p.fg2
        Text(supervisor && agent.lowercased() != "hq" ? "HQ · \(agent)" : agent)
            .font(.system(size: 11, weight: .medium))
            .foregroundStyle(tint)
            .fixedSize()
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(
                (supervisor ? Color.accentColor.opacity(0.12) : p.rowSelected.opacity(0.55)),
                in: RoundedRectangle(cornerRadius: 5, style: .continuous)
            )
    }

    @ViewBuilder
    private func countBadge(_ count: Int, tint: Color? = nil, p: Theme.Palette) -> some View {
        Text("\(count)")
            .font(.system(size: 11, weight: .semibold).monospacedDigit())
            .foregroundStyle(tint ?? p.fg2)
            .padding(.horizontal, 7)
            .padding(.vertical, 2)
            .background(Capsule().fill((tint ?? p.fg3).opacity(tint == nil ? 0.14 : 0.14)))
    }

    private func statusColor(for pane: BoardPaneItem) -> Color {
        if !pane.liveError.isEmpty || pane.liveStatus == "errored" { return Theme.Status.errored }
        if pane.category == "attention" || pane.liveStatus == "waiting" { return Theme.Status.waiting }
        if pane.category == "active" || pane.liveStatus == "working" { return Theme.Status.working }
        if pane.category == "gone" || pane.isReaped || !pane.livePresent { return Theme.Status.none }
        return Theme.Status.idle
    }

    private func statusColor(rawStatus: String) -> Color {
        switch rawStatus {
        case "waiting": return Theme.Status.waiting
        case "working": return Theme.Status.working
        case "errored": return Theme.Status.errored
        case "idle": return Theme.Status.idle
        default: return Theme.Status.none
        }
    }

    private func paneMetadataParts(_ pane: BoardPaneItem) -> [String] {
        var parts: [String] = []
        if !pane.dispatchedBy.isEmpty {
            parts.append(l10n.tr("Dispatched by \(pane.dispatchedBy)", "下发方：\(pane.dispatchedBy)"))
        }
        if !pane.priority.isEmpty {
            parts.append(l10n.tr("Priority \(pane.priority)", "优先级 \(pane.priority)"))
        }
        if pane.liveSinceSec > 0 {
            parts.append(l10n.tr("In state \(hqAgeWord(pane.liveSinceSec, zh: false))", "当前状态已持续 \(hqAgeWord(pane.liveSinceSec, zh: true))"))
        }
        if !pane.livePresent && pane.category != "reaped" {
            parts.append(l10n.tr("Offline from live tmux", "当前未在 tmux 中运行"))
        }
        return parts
    }

    private func seedHandoffsIfNeeded(_ structured: BoardStructured) {
        guard !seededHandoffGroups, let first = structured.handoffs.first else { return }
        seededHandoffGroups = true
        openHandoffGroupIDs.insert(first.id)
    }

    private func toggleSet(_ set: inout Set<String>, id: String) {
        if set.contains(id) { set.remove(id) } else { set.insert(id) }
    }

    private func focus(_ pane: String) {
        guard openingPane == nil else { return }
        openingPane = pane
        if let onFocusPane {
            onFocusPane(pane) { err in
                openingPane = nil
                focusError = err
            }
            return
        }
        let isZH = zh
        DispatchQueue.global(qos: .userInitiated).async {
            let result = GtmuxCLI.captureResult(["focus", pane])
            DispatchQueue.main.async {
                openingPane = nil
                focusError = BoardPaneReference.failureMessage(
                    pane: pane, status: result.status, stderr: result.stderr, zh: isZH
                )
            }
        }
    }
}
