import AppKit
import SwiftUI

/// Which pane of the knowledge tab is showing. The index is a list; opening an entry
/// replaces it, exactly as the phone's sheet does — the acts belong next to the prose they
/// are a judgment on, not on a row a reader is scanning past.
/// The mark on the selected knowledge row: a fill AND a bar down the leading edge.
///
/// The fill alone is a few percent of grey on a list of grey rows, which is the reading
/// that failed — the commander could not tell which entry was filling the pane beside it
/// (2026-09-21). Its own view so the drawing is testable, rather than a property nothing
/// can see.
struct KBSelectionMark: View {
    let selected: Bool
    let p: Theme.Palette

    var body: some View {
        if selected {
            ZStack(alignment: .leading) {
                Rectangle().fill(p.rowSelected)
                Rectangle().fill(Theme.Status.working).frame(width: 3)
            }
        }
    }
}

enum KnowledgePane: Equatable {
    case index
    case entry(id: String)
    case candidate(key: String)
}

/// One act waiting on a reason and a confirmation.
struct PendingAct: Equatable {
    let act: KnowledgeAct
    /// What the reader is about to act on, shown back to them in the sheet.
    let subject: String
}

enum KnowledgeViewFilter: String, CaseIterable, Equatable {
    case all
    case inbox
    case rules
    case vault
}

enum KnowledgeSortMode: String, CaseIterable, Equatable {
    case recent
    case hits
}

enum KnowledgeSectionTab: String, CaseIterable, Equatable {
    case knowledge
    case calibration
}

enum HQKnowledgeFilter {
    static func isStandingRule(_ e: KBEntry) -> Bool {
        let hasAudience = !(e.audience ?? "").isEmpty
        return hasAudience || e.pending || (e.landedAt ?? 0) > 0
    }

    static func filterAndSort(
        _ entries: [KBEntry],
        view: KnowledgeViewFilter,
        topic: String?,
        query: String,
        sort: KnowledgeSortMode
    ) -> [KBEntry] {
        var list = entries
        if let topic, !topic.isEmpty {
            list = list.filter { $0.topic == topic }
        } else {
            switch view {
            case .all:
                break
            case .inbox:
                list = list.filter { $0.pending }
            case .rules:
                list = list.filter { isStandingRule($0) }
            case .vault:
                list = list.filter { $0.sensitive == true }
            }
        }
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines)
        if !q.isEmpty {
            list = matchKB(list, q)
        }
        switch sort {
        case .recent:
            return list.sorted { ($0.at ?? 0) > ($1.at ?? 0) }
        case .hits:
            return list.sorted {
                let ha = $0.hits ?? 1
                let hb = $1.hits ?? 1
                if ha != hb { return ha > hb }
                return ($0.at ?? 0) > ($1.at ?? 0)
            }
        }
    }

    /// Resolves an exact ID or a unique bare slug inside `[[ref]]` to a live entry ID.
    static func resolveWikilink(_ ref: String, in entries: [KBEntry]) -> String? {
        let trimmed = ref.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        if entries.contains(where: { $0.id == trimmed }) {
            return trimmed
        }
        if !trimmed.contains("/") {
            let matches = entries.filter { entry in
                let slug = entry.id.split(separator: "/", maxSplits: 1).last.map(String.init) ?? entry.id
                return slug == trimmed
            }
            if matches.count == 1 {
                return matches[0].id
            }
        }
        return nil
    }
}

/// Cached locale-specific relative date formatters for knowledge list rows.
enum HQKnowledgeDateFormatters {
    private static let en: RelativeDateTimeFormatter = {
        let f = RelativeDateTimeFormatter()
        f.locale = Locale(identifier: "en_US")
        return f
    }()
    private static let zh: RelativeDateTimeFormatter = {
        let f = RelativeDateTimeFormatter()
        f.locale = Locale(identifier: "zh_Hans")
        return f
    }()

    static func relativeString(for timestamp: Int64, lang: String, relativeTo now: Date = Date()) -> String {
        let formatter = lang == "zh" ? zh : en
        return formatter.localizedString(for: Date(timeIntervalSince1970: TimeInterval(timestamp)), relativeTo: now)
    }
}

final class HQKnowledgeNavigation: ObservableObject {
    @Published var sectionTab: KnowledgeSectionTab = .knowledge
    @Published var pane: KnowledgePane = .index
    @Published var query = ""
    @Published var openTopics: Set<String> = []
    @Published var viewFilter: KnowledgeViewFilter = .all
    @Published var selectedTopic: String? = nil
    @Published var sortMode: KnowledgeSortMode = .recent
    @Published var showInspector = false
    @Published var showManage = false
    @Published var langOverride: String? = nil
}

struct HQKnowledgeView: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var store: HQResourceStore
    @ObservedObject var navigation: HQKnowledgeNavigation
    var onAskHQ: ((String) -> Void)? = nil
    @Environment(\.colorScheme) private var scheme
    @State private var pendingAct: PendingAct?
    @State private var draft = ""
    @State private var whyOpen = false
    @State private var actError: String?
    @State private var busy = false
    @State private var audience: KnowledgeAudience = .hq
    @State private var repoPath = ""
    @State private var copiedID: String?
    @State private var showCapture = false
    @State private var captureTopic = "pitfalls"
    @State private var captureLesson = ""
    @State private var captureError: String?
    @State private var captureBusy = false
    @State private var syncBusy = false
    @State private var syncNotice: String?
    @State private var editingEntry: KBEntry?
    @State private var editHalfIsAlt = false
    @State private var editTitle = ""
    @State private var editBody = ""
    @State private var editAltTitle = ""
    @State private var editAltBody = ""
    @State private var editWhy = ""
    @State private var editPreview = false
    @State private var editBusy = false
    @State private var editError: String?
    @State private var showHistory = false
    @State private var showEvidence = false

    var body: some View {
        let p = Theme.Palette.of(scheme)
        VStack(spacing: 0) {
            HStack(spacing: 10) {
                TextField(l10n.tr("Search knowledge", "搜索知识库"), text: $navigation.query)
                    .textFieldStyle(.roundedBorder)
                    .accessibilityIdentifier("hq-knowledge-search")
                if !navigation.query.isEmpty {
                    Button(l10n.tr("Clear search", "清除搜索"), systemImage: "xmark.circle.fill") {
                        navigation.query = ""
                    }.labelStyle(.iconOnly).buttonStyle(.borderless)
                }
                Text(l10n.tr("\(store.entries.count) entries", "\(store.entries.count) 条"))
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg3)
                Picker("", selection: $navigation.sortMode) {
                    Text(l10n.tr("Recent", "最新")).tag(KnowledgeSortMode.recent)
                    Text(l10n.tr("Most used", "高频")).tag(KnowledgeSortMode.hits)
                }
                .pickerStyle(.segmented)
                .frame(width: 136)
                Button(l10n.tr("+ Capture", "+ 随手记录")) {
                    captureError = nil
                    if let sel = navigation.selectedTopic, !sel.isEmpty {
                        captureTopic = sel
                    }
                    showCapture.toggle()
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.small)
                .popover(isPresented: $showCapture, arrowEdge: .bottom) {
                    capturePopover(p)
                }
                Button(l10n.tr("Manage", "管理")) {
                    syncNotice = nil
                    navigation.showManage.toggle()
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                .popover(isPresented: $navigation.showManage, arrowEdge: .bottom) {
                    VStack(alignment: .leading, spacing: 10) {
                        HStack {
                            Text(l10n.tr("Rules & backup", "规则同步与备份"))
                                .font(HQTypography.rowTitle)
                            Spacer()
                            Button(syncBusy ? l10n.tr("Syncing…", "同步中…") : l10n.tr("Sync local agents", "同步本机 Agent")) {
                                guard !syncBusy else { return }
                                syncBusy = true
                                syncNotice = nil
                                store.perform(.sync, reason: "", l10n: l10n) { err in
                                    syncBusy = false
                                    syncNotice = err ?? l10n.tr("Local agent rules synced.", "本机 Agent 规则已同步。")
                                }
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.small)
                            .disabled(syncBusy)
                        }
                        .padding(.horizontal, 12)
                        .padding(.top, 10)
                        if let syncNotice {
                            Text(syncNotice)
                                .font(HQTypography.caption)
                                .foregroundStyle(p.fg2)
                                .padding(.horizontal, 12)
                        }
                        Divider()
                        HQMemoryBar(l10n: l10n, store: store)
                    }
                    .frame(width: 440)
                    .padding(.bottom, 10)
                }
            }.padding(.horizontal, 12).padding(.vertical, 10)
            Divider()
            knowledgeBody(p)
        }
        .background(p.bg)
        .sheet(
            item: Binding(
                get: { pendingAct.map { ActSheetItem(pending: $0) } },
                set: { if $0 == nil { closeSheet() } })
        ) { item in
            actSheet(item.pending, p)
        }
        .sheet(item: $editingEntry) { target in
            editSheet(target, p)
        }
    }

    @ViewBuilder private func knowledgeBody(_ p: Theme.Palette) -> some View {
        HSplitView {
            knowledgeNavRail(p)
                .frame(minWidth: 144, idealWidth: 176, maxWidth: 220)
            knowledgeList(p)
                .frame(minWidth: 200, idealWidth: 264, maxWidth: 360)
            knowledgeDetail(p)
                .frame(minWidth: 260, maxWidth: .infinity)
        }
    }

    @ViewBuilder private func knowledgeNavRail(_ p: Theme.Palette) -> some View {
        let rulesCount = store.entries.filter { HQKnowledgeFilter.isStandingRule($0) }.count
        let vaultCount = store.entries.filter { $0.sensitive == true }.count
        let inboxCount = store.pending.count + store.candidates.count
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(l10n.tr("Views", "视图"))
                        .font(HQTypography.sidebarGroup)
                        .foregroundStyle(p.fg3)
                        .padding(.horizontal, 8)
                        .padding(.bottom, 4)
                    navRow(l10n.tr("All knowledge", "全部知识"), count: store.entries.count, active: navigation.selectedTopic == nil && navigation.viewFilter == .all, attention: false, p: p) {
                        navigation.selectedTopic = nil; navigation.viewFilter = .all
                    }
                    navRow(l10n.tr("Inbox", "待处理"), count: inboxCount, active: navigation.selectedTopic == nil && navigation.viewFilter == .inbox, attention: inboxCount > 0, p: p) {
                        navigation.selectedTopic = nil; navigation.viewFilter = .inbox
                    }
                    navRow(l10n.tr("Standing rules", "常驻规则"), count: rulesCount, active: navigation.selectedTopic == nil && navigation.viewFilter == .rules, attention: false, p: p) {
                        navigation.selectedTopic = nil; navigation.viewFilter = .rules
                    }
                    navRow(l10n.tr("Vault", "隐私保险库"), count: vaultCount, active: navigation.selectedTopic == nil && navigation.viewFilter == .vault, attention: false, p: p) {
                        navigation.selectedTopic = nil; navigation.viewFilter = .vault
                    }
                }
                if !store.topics.isEmpty {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(l10n.tr("Topics", "主题"))
                            .font(HQTypography.sidebarGroup)
                            .foregroundStyle(p.fg3)
                            .padding(.horizontal, 8)
                            .padding(.bottom, 4)
                        ForEach(store.topics) { t in
                            let visual = knowledgeTopicVisual(t.name)
                            navRow(
                                knowledgeTopic(t.name, l10n),
                                count: t.entries.count,
                                active: navigation.selectedTopic == t.name,
                                attention: false,
                                symbol: visual.symbolName,
                                symbolColor: visual.ink(for: scheme),
                                p: p
                            ) {
                                navigation.selectedTopic = (navigation.selectedTopic == t.name) ? nil : t.name
                            }
                        }
                    }
                }
            }
            .padding(10)
        }
        .background(p.rowSelected.opacity(0.35))
    }

    @ViewBuilder private func navRow(
        _ label: String,
        count: Int,
        active: Bool,
        attention: Bool,
        symbol: String? = nil,
        symbolColor: Color? = nil,
        p: Theme.Palette,
        action: @escaping () -> Void
    ) -> some View {
        Button(action: action) {
            HStack(spacing: 6) {
                if let symbol {
                    Image(systemName: symbol)
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(symbolColor ?? (active ? p.fg : p.fg2))
                        .frame(width: 16, alignment: .center)
                }
                Text(label)
                    .font(HQTypography.sidebarItem)
                    .foregroundStyle(active ? p.fg : p.fg2)
                    .lineLimit(1)
                Spacer(minLength: 4)
                Text("\(count)")
                    .font(HQTypography.caption)
                    .foregroundStyle(attention ? Theme.Status.waiting : p.fg3)
            }
            .padding(.horizontal, 8)
            .padding(.vertical, 6)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(active ? p.rowSelected : Color.clear, in: RoundedRectangle(cornerRadius: 6))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    /// Entries and unfiled leads use the same list/detail navigation.
    @ViewBuilder private func knowledgeDetail(_ p: Theme.Palette) -> some View {
        switch navigation.pane {
        case .index:
            KnowledgeUsageGuide(l10n: l10n, p: p)
        case .entry(let id):
            if let e = store.entries.first(where: { $0.id == id }) {
                let resolved = store.resolvedEntry(e)
                entryDetail(resolved, loadingBody: store.loadingEntryIDs.contains(e.id), p)
                    .task(id: "\(e.id)|\(e.revision ?? "")") {
                        showEvidence = false
                        store.loadEntryDetail(e)
                        if showHistory {
                            store.loadEntryHistory(e.id)
                        }
                    }
            } else {
                // The entry went away under the reader (a retire, or HQ superseded it).
                // Saying so beats an empty pane with a back button.
                VStack(spacing: 0) {
                    topicLine(l10n.tr("Knowledge", "知识库"), p)
                    HQResourceEmpty(l10n.tr("This entry is no longer available", "这条知识已不再有效"), p)
                }
            }
        case .candidate(let key):
            if let c = store.candidates.first(where: { $0.key == key }) {
                KBCandidateDetail(candidate: c, l10n: l10n, p: p) {
                    actButton(.dismiss(key: c.key), subject: c.lesson, p)
                }
            } else {
                HQResourceEmpty(
                    l10n.tr(
                        "This lead is no longer awaiting review",
                        "这条线索已不在待整理列表中"), p)
            }
        }
    }

    @ViewBuilder private func knowledgeList(_ p: Theme.Palette) -> some View {
        let filtered = HQKnowledgeFilter.filterAndSort(
            store.entries,
            view: navigation.viewFilter,
            topic: navigation.selectedTopic,
            query: navigation.query,
            sort: navigation.sortMode
        )
        let pendingOverdue = store.pending.contains {
            Int64(Date().timeIntervalSince1970) - ($0.promotedAt ?? 0) >= 14 * 24 * 3600
        }
        let showInboxCandidates = navigation.selectedTopic == nil && navigation.viewFilter == .inbox && navigation.query.trimmingCharacters(in: .whitespaces).isEmpty && !store.candidates.isEmpty
        let showStandingRulesBanner = navigation.selectedTopic == nil && navigation.viewFilter == .rules
        VStack(spacing: 0) {
            if showStandingRulesBanner {
                HQStandingRulesBanner(l10n: l10n, p: p)
            }
            if filtered.isEmpty && !showInboxCandidates {
                let q = navigation.query.trimmingCharacters(in: .whitespaces)
                HQResourceEmpty(
                    q.isEmpty ? l10n.tr("Nothing here yet", "这里还没有内容") : l10n.tr("Nothing matches “\(q)”", "没有匹配「\(q)」的条目"),
                    p)
            } else {
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 0) {
                        if showInboxCandidates {
                            sectionHead(l10n.tr("Captured notes", "待整理线索"), store.candidates.count, p, accent: false)
                            ForEach(store.candidates) { c in candidateRow(c, p) }
                        }
                        if !filtered.isEmpty {
                            if navigation.selectedTopic == nil && navigation.viewFilter == .inbox {
                                sectionHead(l10n.tr("Pending rule actions", "待处理规则"), filtered.count, p, accent: pendingOverdue)
                            }
                            ForEach(filtered) { e in
                                row(e, p, showWhy: navigation.viewFilter == .inbox)
                            }
                        }
                    }
                    .padding(.bottom, 12)
                }
            }
        }
    }

    /// One topic, folded. Closed by default: the point of grouping is to see the whole
    /// vocabulary at once, and nothing here is the row you came for.
    @ViewBuilder private func topicGroup(_ t: KBTopic, _ p: Theme.Palette) -> some View {
        let shown = navigation.openTopics.contains(t.name)
        Button {
            if shown {
                navigation.openTopics.remove(t.name)
            } else {
                navigation.openTopics.insert(t.name)
            }
        } label: {
            HStack(spacing: 8) {
                let visual = knowledgeTopicVisual(t.name)
                Image(systemName: shown ? "chevron.down" : "chevron.right")
                    .font(HQTypography.navigation).foregroundStyle(p.fg2).frame(width: 16, height: 16)
                Image(systemName: visual.symbolName)
                    .font(.system(size: 13, weight: .medium)).foregroundStyle(visual.ink(for: scheme)).frame(width: 16)
                Text(knowledgeTopic(t.name, l10n)).font(HQTypography.rowTitle).foregroundStyle(p.fg)
                Spacer(minLength: 6)
                Text("\(t.entries.count)")
                    .font(HQTypography.caption.monospacedDigit()).foregroundStyle(p.fg3)
            }
            .contentShape(Rectangle())
            .padding(.horizontal, 12)
            .padding(.vertical, 7)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(knowledgeTopic(t.name, l10n))
        .accessibilityValue(l10n.tr(shown ? "Expanded" : "Collapsed", shown ? "已展开" : "已折叠"))
        Divider().overlay(p.divider)
        if shown {
            ForEach(t.entries) { e in row(e, p, showWhy: false) }
        }
    }

    @ViewBuilder private func sectionHead(_ text: String, _ n: Int, _ p: Theme.Palette, accent: Bool)
        -> some View
    {
        HStack(spacing: 6) {
            Text(text).font(HQTypography.sidebarGroup).tracking(0.8)
            Text("\(n)").font(HQTypography.caption)
            Spacer()
        }
        .foregroundStyle(accent ? Theme.Status.waiting : p.fg2)
        .padding(.horizontal, 12).padding(.top, 14).padding(.bottom, 6)
    }

    /// An index row. It OPENS the entry; it does not act on it. The list stays a reading
    /// surface, and a judgment is made looking at the thing being judged.
    @ViewBuilder private func row(_ e: KBEntry, _ p: Theme.Palette, showWhy: Bool) -> some View {
        let parts = e.titleParts(l10n.lang)
        let picked = navigation.pane == .entry(id: e.id)
        let isRule = HQKnowledgeFilter.isStandingRule(e)
        let snippet = e.previewSnippet(lang: l10n.lang, l10n: l10n)
        Button {
            navigation.langOverride = nil
            showEvidence = false
            navigation.pane = .entry(id: e.id)
        } label: {
            VStack(alignment: .leading, spacing: 4) {
                Text(parts.rest)
                    .font(HQTypography.sidebarItem.weight(picked ? .semibold : .regular))
                    .foregroundStyle(p.fg)
                    .lineLimit(2)
                    .multilineTextAlignment(.leading)
                    .frame(maxWidth: .infinity, alignment: .leading)
                if !snippet.isEmpty {
                    Text(snippet)
                        .font(HQTypography.caption)
                        .foregroundStyle(p.fg3)
                        .lineLimit(1)
                        .truncationMode(.tail)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                HStack(spacing: 6) {
                    if e.sensitive ?? false {
                        Image(systemName: "lock.fill").font(HQTypography.caption).foregroundStyle(p.fg3)
                            .help(l10n.tr("Sensitive: stays on this Mac", "敏感：只留本机"))
                    }
                    if navigation.selectedTopic == nil {
                        KBTopicBadge(topic: e.topic, l10n: l10n, scheme: scheme)
                    }
                    if isRule {
                        Text(e.usage(l10n).line)
                            .font(HQTypography.caption)
                            .foregroundStyle(e.pending ? p.fg : p.fg2)
                            .lineLimit(1)
                    }
                    if let hits = e.hits, hits >= 2 {
                        Text("×\(hits)").font(HQTypography.caption).foregroundStyle(p.fg3)
                    }
                    if showWhy, let why = e.promoteWhy, !why.isEmpty {
                        Text(why).font(HQTypography.caption).foregroundStyle(p.fg2).lineLimit(1)
                    }
                    Spacer(minLength: 4)
                    if let at = e.at, at > 0 {
                        Text(HQKnowledgeDateFormatters.relativeString(for: at, lang: l10n.lang))
                            .font(HQTypography.caption)
                            .foregroundStyle(p.fg3)
                            .lineLimit(1)
                    }
                }
            }
            .padding(.horizontal, 12).padding(.vertical, 8)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(alignment: .leading) { KBSelectionMark(selected: picked, p: p) }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .overlay(alignment: .bottom) {
            Rectangle().fill(p.divider).frame(height: 0.5).padding(.leading, 12)
        }
    }

    @ViewBuilder private func candidateRow(_ c: KBCandidateGroup, _ p: Theme.Palette) -> some View {
        KBCandidateRow(candidate: c, selected: navigation.pane == .candidate(key: c.key), p: p) {
            navigation.pane = .candidate(key: c.key)
        }
    }

    /// One entry, opened: its prose, its lifecycle, and the judgments available on it.
    @ViewBuilder private func entryDetail(_ e: KBEntry, loadingBody: Bool = false, _ p: Theme.Palette) -> some View {
        let activeLang = navigation.langOverride ?? l10n.lang
        let resolved = e.resolved(activeLang)
        let isMaskedSensitive = (e.sensitive == true) && !store.revealedEntryIDs.contains(e.id)
        let isRule = HQKnowledgeFilter.isStandingRule(e)
        VStack(spacing: 0) {
            HStack(spacing: 8) {
                KBTopicBadge(topic: e.topic, l10n: l10n, scheme: scheme)
                if let kind = e.kind {
                    Text("· " + knowledgeKind(kind, l10n))
                        .font(HQTypography.caption)
                        .foregroundStyle(p.fg3)
                }
                Spacer()
                if let toggleTarget = knowledgeAlternateToggleTarget(for: e, activeLang: activeLang) {
                    Button(toggleTarget == "en" ? "EN" : toggleTarget == "zh" ? "中文" : toggleTarget.uppercased()) {
                        navigation.langOverride = toggleTarget
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                }
                if let body = resolved.body, !body.isEmpty, !isMaskedSensitive {
                    Button(copiedID == e.id ? l10n.tr("Copied", "已复制") : l10n.tr("Copy", "复制")) {
                        NSPasteboard.general.clearContents()
                        NSPasteboard.general.setString(body, forType: .string)
                        copiedID = e.id
                        DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                            if copiedID == e.id { copiedID = nil }
                        }
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                }
                let detailLoaded = !loadingBody && (store.entryDetails[e.id] != nil || !(e.body ?? "").isEmpty || !(e.alt?.body ?? "").isEmpty)
                if canEditKnowledgeEntry(e, revealedIDs: store.revealedEntryIDs, detailLoaded: detailLoaded) {
                    Button(l10n.tr("Edit", "编辑")) {
                        editTitle = e.title
                        editBody = e.body ?? ""
                        editAltTitle = e.alt?.title ?? ""
                        editAltBody = e.alt?.body ?? ""
                        editHalfIsAlt = (e.alt != nil && activeLang == e.alt?.lang && e.lang != e.alt?.lang)
                        editWhy = ""
                        editPreview = false
                        editError = nil
                        editingEntry = e
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                }
                Button(l10n.tr("Info", "信息"), systemImage: "info.circle") {
                    navigation.showInspector.toggle()
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                Menu {
                    Button {
                        let prompt = knowledgeRefinePrompt(
                            entryID: e.id,
                            title: e.titleParts(activeLang).rest,
                            l10n: l10n
                        )
                        if let onAskHQ {
                            onAskHQ(prompt)
                        } else {
                            NSPasteboard.general.clearContents()
                            NSPasteboard.general.setString(prompt, forType: .string)
                        }
                    } label: {
                        Label(l10n.tr("Ask HQ to refine", "让 HQ 精炼整理"), systemImage: "sparkles")
                    }
                    if e.sensitive != true && !e.pending {
                        Button {
                            openAct(.promote(id: e.id, audience: KnowledgeAudience.everyone.rawValue), subject: e.titleParts(activeLang).rest)
                        } label: {
                            Label(l10n.tr("Send feedback to gtmux…", "向 gtmux 提改进建议…"), systemImage: "bubble.left.and.exclamationmark.bubble.right")
                        }
                    }
                    Divider()
                    Button(role: .destructive) {
                        openAct(.retire(id: e.id), subject: e.titleParts(activeLang).rest)
                    } label: {
                        Label(l10n.tr("Retire…", "标为过时…"), systemImage: "archivebox")
                    }
                } label: {
                    Image(systemName: "ellipsis.circle")
                        .font(.system(size: 14, weight: .medium))
                }
                .menuStyle(.borderlessButton)
                .fixedSize()
                .help(l10n.tr("More entry actions", "更多操作"))
                .accessibilityIdentifier("hq-knowledge-entry-menu")
            }
            .padding(.horizontal, 18).padding(.vertical, 8)
            Divider()
            GeometryReader { geo in
                let inlineInspector = geo.size.width >= 520
                let inspectorWidth = min(240, max(190, geo.size.width * 0.42))
                ZStack(alignment: .trailing) {
                    HStack(spacing: 0) {
                        ScrollView {
                            VStack(alignment: .leading, spacing: 14) {
                        Text(e.titleParts(activeLang).rest)
                            .font(.system(size: 22, weight: .bold))
                            .foregroundStyle(p.fg)
                            .textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading)
                        let axes = e.axesLine(l10n)
                        if !axes.isEmpty {
                            Text(axes).font(HQTypography.caption).foregroundStyle(p.fg3)
                        }
                        if isRule {
                            VStack(alignment: .leading, spacing: 8) {
                                KnowledgeUsageSummary(entry: e, l10n: l10n, p: p)
                                HQActionLayout {
                                    ForEach(knowledgeActs(for: e).filter { !$0.removes }, id: \.self) { act in
                                        actButton(act, subject: e.titleParts(activeLang).rest, isExistingRule: true, p).fixedSize()
                                    }
                                }
                            }
                            .padding(12)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(p.rowSelected.opacity(0.45), in: RoundedRectangle(cornerRadius: 8))
                            .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(p.divider, lineWidth: 1))
                        } else {
                            HQActionLayout {
                                ForEach(knowledgeActs(for: e).filter { !$0.removes }, id: \.self) { act in
                                    actButton(act, subject: e.titleParts(activeLang).rest, isExistingRule: false, p).fixedSize()
                                }
                            }
                        }

                        if isMaskedSensitive {
                            VStack(alignment: .leading, spacing: 10) {
                                Label(l10n.tr("Sensitive entry hidden by default", "隐私内容默认已隐藏"), systemImage: "lock.fill")
                                    .font(HQTypography.rowTitle)
                                    .foregroundStyle(p.fg)
                                Text(l10n.tr("Encrypted on this Mac and excluded from shared agent files and repositories.",
                                             "内容已在本机静态加密，不会同步到本机全局或仓库规则文件。"))
                                    .font(HQTypography.caption)
                                    .foregroundStyle(p.fg2)
                                Button(l10n.tr("Reveal content", "显示明文内容")) {
                                    store.loadEntryDetail(e, reveal: true)
                                }
                                .buttonStyle(.borderedProminent)
                                .controlSize(.small)
                            }
                            .padding(16)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(p.rowSelected.opacity(0.35), in: RoundedRectangle(cornerRadius: 10))
                            .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(p.divider, style: StrokeStyle(lineWidth: 1, dash: [4])))
                        } else if let body = resolved.body, !body.isEmpty {
                            let sections = KBReadingSections.split(body)
                            if e.sensitive == true {
                                HStack {
                                    Label(l10n.tr("Showing decrypted sensitive content", "正在显示隐私明文"), systemImage: "lock.open")
                                        .font(HQTypography.caption)
                                        .foregroundStyle(p.fg2)
                                    Spacer()
                                    Button(l10n.tr("Hide", "重新隐藏")) {
                                        store.hideSensitiveEntry(e.id)
                                    }
                                    .buttonStyle(.borderless)
                                    .font(HQTypography.caption)
                                }
                            }
                            if !sections.takeaways.isEmpty {
                                VStack(alignment: .leading, spacing: 8) {
                                    HStack(spacing: 6) {
                                        Image(systemName: "bookmark.fill")
                                            .font(.system(size: 12, weight: .semibold))
                                            .foregroundStyle(Theme.Status.working)
                                        Text(l10n.tr("Takeaways", "核心要点"))
                                            .font(HQTypography.caption.weight(.semibold))
                                            .foregroundStyle(p.fg)
                                    }
                                    MarkdownBody(markdown: sections.takeaways.joined(separator: "\n\n"), p: p) { ref in
                                        if let targetID = HQKnowledgeFilter.resolveWikilink(ref, in: store.entries) {
                                            navigation.langOverride = nil
                                            showEvidence = false
                                            navigation.pane = .entry(id: targetID)
                                        }
                                    }
                                }
                                .padding(14)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .background(p.rowSelected.opacity(0.5), in: RoundedRectangle(cornerRadius: 9))
                                .overlay(alignment: .leading) {
                                    RoundedRectangle(cornerRadius: 2)
                                        .fill(Theme.Status.working)
                                        .frame(width: 3)
                                        .padding(.vertical, 6)
                                }
                                .overlay(RoundedRectangle(cornerRadius: 9).strokeBorder(p.divider, lineWidth: 1))
                                .accessibilityIdentifier("kb-takeaways-card")
                            }
                            if !sections.body.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                                MarkdownBody(markdown: sections.body, p: p) { ref in
                                    if let targetID = HQKnowledgeFilter.resolveWikilink(ref, in: store.entries) {
                                        navigation.langOverride = nil
                                        showEvidence = false
                                        navigation.pane = .entry(id: targetID)
                                    }
                                }
                            }
                            if !sections.history.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                                DisclosureGroup(isExpanded: $showEvidence) {
                                    MarkdownBody(markdown: sections.history, p: p) { ref in
                                        if let targetID = HQKnowledgeFilter.resolveWikilink(ref, in: store.entries) {
                                            navigation.langOverride = nil
                                            showEvidence = false
                                            navigation.pane = .entry(id: targetID)
                                        }
                                    }
                                    .padding(.top, 8)
                                } label: {
                                    HStack(spacing: 6) {
                                        Text(l10n.tr("Evidence & history", "证据与历史"))
                                            .font(HQTypography.navigation.weight(.medium))
                                            .foregroundStyle(p.fg2)
                                        Text(l10n.tr(
                                            "Show evidence & history (\(sections.historyCount))",
                                            "查看历史记录与出处（\(sections.historyCount) 段）"
                                        ))
                                        .font(HQTypography.caption)
                                        .foregroundStyle(p.fg3)
                                    }
                                }
                                .padding(.top, 6)
                                .accessibilityIdentifier("kb-evidence-disclosure")
                            }
                        } else if loadingBody {
                            ProgressView()
                                .controlSize(.small)
                                .padding(.vertical, 4)
                        }
                    }
                            .padding(24)
                            .frame(maxWidth: 720, alignment: .leading)
                            .frame(maxWidth: .infinity, alignment: .center)
                        }
                        .frame(minWidth: 0, maxWidth: .infinity)

                        if navigation.showInspector && inlineInspector {
                            Divider()
                            entryInspectorPanel(e, activeLang: activeLang, p: p)
                                .frame(width: inspectorWidth)
                        }
                    }

                    if navigation.showInspector && !inlineInspector {
                        HStack(spacing: 0) {
                            Divider()
                            entryInspectorPanel(e, activeLang: activeLang, p: p)
                                .frame(width: min(inspectorWidth, max(180, geo.size.width - 24)))
                        }
                        .background(p.bg)
                        .shadow(color: .black.opacity(0.14), radius: 8, x: -2, y: 0)
                    }
                }
            }
        }
    }

    @ViewBuilder private func entryInspectorPanel(_ e: KBEntry, activeLang: String, p: Theme.Palette) -> some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                Text(l10n.tr("Entry info", "条目信息"))
                    .font(HQTypography.rowTitle)
                    .foregroundStyle(p.fg)
                inspectorField(l10n.tr("Entry ID", "条目 ID"), value: e.id, mono: true, p: p)
                if let rev = e.revision, !rev.isEmpty {
                    inspectorField(l10n.tr("Revision", "版本校验"), value: String(rev.prefix(12)), mono: true, p: p)
                }
                if let why = e.promoteWhy, !why.isEmpty {
                    inspectorField(l10n.tr("Reason", "使用原因"), value: why, mono: false, p: p)
                }
                if let ref = e.landedRef, !ref.isEmpty {
                    inspectorField(l10n.tr("Recorded destination", "写入位置"), value: ref, mono: true, p: p)
                }
                if let target = e.promoteTarget, !target.isEmpty {
                    inspectorField(l10n.tr("Earlier destination", "原计划位置"), value: target, mono: false, p: p)
                }
                Divider()
                DisclosureGroup(
                    l10n.tr("Revision history", "修订历史"),
                    isExpanded: Binding(
                        get: { showHistory },
                        set: { next in
                            showHistory = next
                            if next { store.loadEntryHistory(e.id) }
                        }
                    )
                ) {
                    if store.loadingHistoryIDs.contains(e.id) {
                        ProgressView().controlSize(.small).padding(.vertical, 4)
                    } else {
                        let rows = store.entryHistory[e.id] ?? []
                        if rows.isEmpty {
                            Text(l10n.tr("No revisions recorded.", "暂无修订记录。"))
                                .font(HQTypography.caption)
                                .foregroundStyle(p.fg3)
                        } else {
                            VStack(alignment: .leading, spacing: 8) {
                                ForEach(rows) { rev in
                                    VStack(alignment: .leading, spacing: 2) {
                                        HStack(spacing: 4) {
                                            Text(String(rev.revision.prefix(8)))
                                                .font(HQTypography.code)
                                                .foregroundStyle(p.fg2)
                                            if rev.current == true {
                                                Text(l10n.tr("Current", "当前"))
                                                    .font(HQTypography.caption)
                                                    .foregroundStyle(p.fg3)
                                            }
                                        }
                                        Text(rev.title)
                                            .font(HQTypography.caption)
                                            .foregroundStyle(p.fg)
                                            .lineLimit(2)
                                        if let why = rev.why, !why.isEmpty {
                                            Text(why)
                                                .font(HQTypography.caption)
                                                .foregroundStyle(p.fg3)
                                                .lineLimit(2)
                                        }
                                    }
                                }
                            }
                            .padding(.top, 4)
                        }
                    }
                }
                .font(HQTypography.caption)
                Divider()
                ForEach(knowledgeActs(for: e).filter { $0.removes }, id: \.self) { act in
                    actButton(act, subject: e.titleParts(activeLang).rest, p)
                }
            }
            .padding(14)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .background(p.rowSelected.opacity(0.25))
    }

    @ViewBuilder private func inspectorField(_ label: String, value: String, mono: Bool, p: Theme.Palette) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(label).font(HQTypography.caption).foregroundStyle(p.fg3)
            Text(value)
                .font(mono ? HQTypography.code : HQTypography.caption)
                .foregroundStyle(p.fg)
                .textSelection(.enabled)
        }
    }

    /// The detail pane's own heading — where this entry lives.
    @ViewBuilder private func topicLine(_ title: String, _ p: Theme.Palette) -> some View {
        HStack(spacing: 6) {
            Text(title).font(HQTypography.rowTitle).foregroundStyle(p.fg2)
            Spacer()
        }
        .padding(.horizontal, 14).padding(.top, 10).padding(.bottom, 6)
    }

    @ViewBuilder private func backBar(_ title: String, _ p: Theme.Palette) -> some View {
        HStack(spacing: 8) {
            Button {
                navigation.pane = .index
            } label: {
                HStack(spacing: 3) {
                    Image(systemName: "chevron.left").font(HQTypography.navigation)
                    Text(l10n.tr("Knowledge", "知识库")).font(HQTypography.caption)
                }
                .foregroundStyle(p.fg2)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            Text(title).font(HQTypography.caption).foregroundStyle(p.fg3).lineLimit(1)
            Spacer(minLength: 0)
        }
        .padding(.horizontal, 12).padding(.vertical, 8)
        .overlay(alignment: .bottom) { Rectangle().fill(p.divider).frame(height: 0.5) }
    }

    private func openAct(_ act: KnowledgeAct, subject: String) {
        if case .feedback(let url) = act {
            if let u = URL(string: url) { NSWorkspace.shared.open(u) }
            return
        }
        draft = ""
        actError = nil
        if case .promote(let id, let presetAudience) = act {
            let entry = store.entries.first { $0.id == id }
            if presetAudience == KnowledgeAudience.everyone.rawValue {
                audience = .everyone
            } else {
                let allowed = standingRuleAudiences(for: entry)
                let initial = KnowledgeAudience(rawValue: entry?.audience ?? "") ?? .hq
                audience = allowed.contains(initial) ? initial : .hq
            }
            repoPath = entry?.audienceRepo ?? ""
        }
        pendingAct = PendingAct(act: act, subject: subject)
    }

    @ViewBuilder private func actButton(
        _ act: KnowledgeAct,
        subject: String,
        isExistingRule: Bool = false,
        _ p: Theme.Palette
    ) -> some View {
        let c = act.copy(l10n)
        let labelText: String = {
            if case .promote(_, let preset) = act, preset.isEmpty, isExistingRule {
                return l10n.tr("Rule scope…", "调整规则范围…")
            }
            return c.button
        }()
        Button(role: act.removes ? .destructive : nil) {
            openAct(act, subject: subject)
        } label: {
            Text(labelText).font(HQTypography.navigation)
        }
        .buttonStyle(.bordered)
        .controlSize(.regular)
    }

    // MARK: the confirm sheet

    @ViewBuilder private func scopeCard(_ scope: KnowledgeAudience, selected: Bool, disabled: Bool, _ p: Theme.Palette) -> some View {
        Button {
            audience = scope
        } label: {
            HStack(alignment: .top, spacing: 10) {
                Image(systemName: scope.cardSymbol)
                    .font(.system(size: 14, weight: .medium))
                    .foregroundStyle(selected ? Theme.Status.working : p.fg2)
                    .frame(width: 20, alignment: .center)
                    .padding(.top, 2)
                VStack(alignment: .leading, spacing: 3) {
                    Text(scope.cardTitle(l10n))
                        .font(HQTypography.navigation.weight(.semibold))
                        .foregroundStyle(p.fg)
                    Text(scope.cardSubtitle(l10n))
                        .font(HQTypography.caption)
                        .foregroundStyle(p.fg2)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                Image(systemName: selected ? "checkmark.circle.fill" : "circle")
                    .font(.system(size: 15))
                    .foregroundStyle(selected ? Theme.Status.working : p.fg3)
                    .padding(.top, 2)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 10)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(selected ? p.rowSelected : p.rowSelected.opacity(0.25), in: RoundedRectangle(cornerRadius: 8))
            .overlay(
                RoundedRectangle(cornerRadius: 8)
                    .strokeBorder(selected ? Theme.Status.working : p.divider, lineWidth: selected ? 1.5 : 1)
            )
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(disabled)
        .accessibilityIdentifier("kb-scope-card-\(scope.rawValue)")
    }

    /// The one confirmation before anything is written. Notes are optional on all `--why`
    /// actions (falling back to a clean default audit reason) so the primary button works
    /// in one click; only `.land` requires a factual `--ref` and `repo` scope requires a path.
    @ViewBuilder private func actSheet(_ pending: PendingAct, _ p: Theme.Palette) -> some View {
        let c = pending.act.copy(l10n)
        let isFeedbackPromote: Bool = {
            if case .promote(_, let preset) = pending.act { return preset == KnowledgeAudience.everyone.rawValue }
            return false
        }()
        let promoteEntry: KBEntry? = {
            if case .promote(let id, _) = pending.act { return store.entries.first { $0.id == id } }
            return nil
        }()
        VStack(alignment: .leading, spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 8) {
                    Text(c.title).font(HQTypography.rowTitle).foregroundStyle(p.fg)
                    if let entry = promoteEntry, !isFeedbackPromote, HQKnowledgeFilter.isStandingRule(entry) {
                        Text(entry.usage(l10n).line)
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(p.fg2)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 2)
                            .background(p.rowSelected, in: Capsule())
                    }
                }
                Text(pending.subject)
                    .font(HQTypography.caption).foregroundStyle(p.fg2).lineLimit(2)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }

            if case .carry(let id) = pending.act,
                let entry = store.entries.first(where: { $0.id == id }) {
                KnowledgeUsageSummary(entry: entry, l10n: l10n, p: p)
            } else if case .promote = pending.act, !isFeedbackPromote {
                let scopes = standingRuleAudiences(for: promoteEntry)
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(scopes, id: \.self) { scope in
                        scopeCard(scope, selected: audience == scope, disabled: busy, p)
                    }
                }
                if promoteEntry?.sensitive == true {
                    Text(l10n.tr(
                        "Sensitive entries stay encrypted on this Mac and can only apply to HQ.",
                        "敏感条目仅在本机加密保存，只能设为 HQ 固定规则。"
                    ))
                    .font(HQTypography.caption)
                    .foregroundStyle(p.fg3)
                    .fixedSize(horizontal: false, vertical: true)
                }
                if audience == .repo && promoteEntry?.sensitive != true {
                    HStack(spacing: 6) {
                        TextField(
                            l10n.tr("Repository path, e.g. ~/work/api", "仓库路径，例如 ~/work/api"), text: $repoPath
                        )
                        .textFieldStyle(.roundedBorder)
                        .font(HQTypography.caption)
                        .disabled(busy)
                        Button(l10n.tr("Browse…", "选择目录…")) {
                            let panel = NSOpenPanel()
                            panel.canChooseDirectories = true
                            panel.canChooseFiles = false
                            panel.allowsMultipleSelection = false
                            if panel.runModal() == .OK, let url = panel.url {
                                repoPath = url.path
                            }
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.small)
                        .disabled(busy)
                    }
                }
            } else {
                Text(c.hint).font(HQTypography.caption).foregroundStyle(p.fg2)
                    .fixedSize(horizontal: false, vertical: true)
            }

            if pending.act.needsReason {
                VStack(alignment: .leading, spacing: 4) {
                    Text(pending.act.requiresExplicitReason
                        ? l10n.tr("Destination (required)", "应用位置（必填）")
                        : l10n.tr("Note (optional)", "备注（选填）"))
                        .font(HQTypography.caption).foregroundStyle(p.fg2)
                    TextField(c.placeholder, text: $draft, axis: .vertical)
                        .textFieldStyle(.roundedBorder)
                        .lineLimit(1...3)
                        .font(HQTypography.caption)
                        .disabled(busy)
                }
            }

            if case .promote = pending.act, !isFeedbackPromote {
                Text(promoteEntry?.sensitive == true
                    ? l10n.tr(
                        "Encrypted entries stay in the local vault and are not written in plaintext to LOCAL.md.",
                        "加密条目保留在隐私保险库中，不会以明文写入 LOCAL.md。"
                    )
                    : l10n.tr(
                        "New sessions pick up the change automatically; running sessions need a restart.",
                        "新会话自动生效；运行中的会话重开后生效。"
                    ))
                .font(HQTypography.caption)
                .foregroundStyle(p.fg3)
                .fixedSize(horizontal: false, vertical: true)
            }

            if let err = actError {
                Text(err)
                    .font(HQTypography.code)
                    .foregroundStyle(Theme.Status.waiting)
                    .textSelection(.enabled)
                    .fixedSize(horizontal: false, vertical: true)
            }

            HStack(spacing: 8) {
                Spacer(minLength: 8)
                Button(l10n.tr("Cancel", "取消")) { closeSheet() }
                    .disabled(busy)
                Button(busy ? l10n.tr("Working…", "处理中…") : confirmTitle(pending.act, entry: promoteEntry)) { run(pending) }
                    .buttonStyle(.borderedProminent)
                    .keyboardShortcut(.defaultAction)
                    .disabled(busy || !canConfirm(pending))
            }
        }
        .padding(18)
        .frame(width: 480)
        .background(p.bg)
        .interactiveDismissDisabled(busy)
    }

    private func confirmTitle(_ act: KnowledgeAct, entry: KBEntry? = nil) -> String {
        switch act {
        case .promote(_, let preset):
            if preset == KnowledgeAudience.everyone.rawValue {
                return l10n.tr("Prepare feedback draft", "生成反馈草稿")
            }
            if entry?.sensitive == true {
                return l10n.tr("Save HQ rule", "设为 HQ 规则")
            }
            return l10n.tr("Apply rule", "应用规则")
        case .carry: return l10n.tr("Write instructions", "写入指令")
        case .land: return l10n.tr("Save record", "保存记录")
        case .retire: return l10n.tr("Retire", "确认过时")
        default: return l10n.tr("Confirm", "确认")
        }
    }

    /// Confirmation is enabled immediately for optional-note acts; only `.land` requires a
    /// factual `--ref`, and `repo` scope requires a repository path.
    private func canConfirm(_ pending: PendingAct) -> Bool {
        if pending.act.requiresExplicitReason && draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return false
        }
        if case .promote(_, let preset) = pending.act,
           preset != KnowledgeAudience.everyone.rawValue,
           audience == .repo,
           repoPath.trimmingCharacters(in: .whitespaces).isEmpty
        {
            return false
        }
        return true
    }

    /// The act as it will run: a promote picks up the audience chosen in the sheet.
    private func resolved(_ act: KnowledgeAct) -> KnowledgeAct {
        guard case .promote(let id, let preset) = act else { return act }
        if preset == KnowledgeAudience.everyone.rawValue {
            return .promote(id: id, audience: KnowledgeAudience.everyone.rawValue)
        }
        let entry = store.entries.first { $0.id == id }
        let selected: KnowledgeAudience = (entry?.sensitive == true) ? .hq : audience
        let path = repoPath.trimmingCharacters(in: .whitespaces)
        let forValue =
            selected == .repo ? "repo:" + (path as NSString).expandingTildeInPath : selected.rawValue
        return .promote(id: id, audience: forValue)
    }

    private func run(_ pending: PendingAct) {
        guard !busy else { return }
        busy = true
        actError = nil
        let target = resolved(pending.act)
        let reason = target.effectiveReason(from: draft)
        let done: (String?) -> Void = { err in
            busy = false
            if let err {
                actError = err
                return
            }
            pendingAct = nil
            draft = ""
            if case .retire = pending.act { navigation.pane = .index }
            if case .dismiss = pending.act { navigation.pane = .index }
        }
        if case let .promote(id, audienceStr) = target {
            let entry = store.entries.first { $0.id == id }
            let carryNow = audienceStr != KnowledgeAudience.everyone.rawValue && entry?.sensitive != true
            let seq = knowledgePromoteArgvs(
                id: id,
                audience: audienceStr,
                reason: reason,
                carryNow: carryNow
            )
            store.performSequence(seq, l10n: l10n, done: done)
            return
        }
        store.perform(target, reason: reason, l10n: l10n, done: done)
    }

    @ViewBuilder private func capturePopover(_ p: Theme.Palette) -> some View {
        let builtin = ["pitfalls", "workflows", "best-practices", "corrections", "accounts", "environment"]
        let topicNames = Array(NSOrderedSet(array: store.topics.map(\.name) + builtin).compactMap { $0 as? String })
        VStack(alignment: .leading, spacing: 10) {
            Text(l10n.tr("Capture a note for HQ", "随手记录一条经验"))
                .font(HQTypography.rowTitle)
                .foregroundStyle(p.fg)
            Picker(l10n.tr("Topic", "主题"), selection: $captureTopic) {
                ForEach(topicNames, id: \.self) { t in
                    Text(knowledgeTopic(t, l10n)).tag(t)
                }
            }
            .pickerStyle(.menu)
            .disabled(captureBusy)
            TextField(
                l10n.tr("Concise lesson or pitfall…", "写一句简明经验或踩坑记录…"),
                text: $captureLesson,
                axis: .vertical
            )
            .textFieldStyle(.roundedBorder)
            .lineLimit(2...4)
            .disabled(captureBusy)
            if let captureError {
                Text(captureError)
                    .font(HQTypography.code)
                    .foregroundStyle(Theme.Status.waiting)
                    .fixedSize(horizontal: false, vertical: true)
            }
            HStack {
                Spacer()
                Button(l10n.tr("Cancel", "取消")) { showCapture = false }
                    .disabled(captureBusy)
                Button(captureBusy ? l10n.tr("Saving…", "保存中…") : l10n.tr("Save note", "保存记录")) {
                    let clean = captureLesson.trimmingCharacters(in: .whitespacesAndNewlines)
                    guard !clean.isEmpty, !captureBusy else { return }
                    captureBusy = true
                    captureError = nil
                    store.perform(.capture(topic: captureTopic, lesson: clean), reason: "", l10n: l10n) { err in
                        captureBusy = false
                        if let err {
                            captureError = err
                        } else {
                            captureLesson = ""
                            showCapture = false
                        }
                    }
                }
                .buttonStyle(.borderedProminent)
                .disabled(captureBusy || captureLesson.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
        .padding(14)
        .frame(width: 380)
    }

    private func closeSheet() {
        guard !busy else { return }
        pendingAct = nil
        draft = ""
        actError = nil
    }

    @ViewBuilder private func editSheet(_ target: KBEntry, _ p: Theme.Palette) -> some View {
        let hasAlt = target.alt != nil
        let primaryLang = (target.lang?.isEmpty == false) ? target.lang! : (target.alt?.lang == "zh" ? "en" : "zh")
        let altLang = target.alt?.lang ?? (primaryLang == "zh" ? "en" : "zh")
        let titleBinding = Binding<String>(
            get: { editHalfIsAlt && hasAlt ? editAltTitle : editTitle },
            set: { if editHalfIsAlt && hasAlt { editAltTitle = $0 } else { editTitle = $0 } }
        )
        let bodyBinding = Binding<String>(
            get: { editHalfIsAlt && hasAlt ? editAltBody : editBody },
            set: { if editHalfIsAlt && hasAlt { editAltBody = $0 } else { editBody = $0 } }
        )
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text(l10n.tr("Edit entry", "编辑知识条目"))
                    .font(HQTypography.rowTitle)
                    .foregroundStyle(p.fg)
                Spacer()
                if hasAlt {
                    Picker("", selection: $editHalfIsAlt) {
                        Text(l10n.tr("Primary (\(primaryLang.uppercased()))", "主语言（\(primaryLang.uppercased())）")).tag(false)
                        Text(l10n.tr("Alternate (\(altLang.uppercased()))", "译文（\(altLang.uppercased())）")).tag(true)
                    }
                    .pickerStyle(.segmented)
                    .frame(width: 210)
                }
                Picker("", selection: $editPreview) {
                    Text(l10n.tr("Write", "编辑")).tag(false)
                    Text(l10n.tr("Preview", "预览")).tag(true)
                }
                .pickerStyle(.segmented)
                .frame(width: 140)
            }
            TextField(l10n.tr("Title", "标题"), text: titleBinding)
                .textFieldStyle(.roundedBorder)
                .disabled(editBusy)
            if editPreview {
                ScrollView {
                    MarkdownBody(markdown: bodyBinding.wrappedValue, p: p)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(10)
                }
                .frame(minHeight: 240, maxHeight: 320)
                .background(p.rowSelected.opacity(0.25), in: RoundedRectangle(cornerRadius: 8))
                .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(p.divider, lineWidth: 1))
            } else {
                TextEditor(text: bodyBinding)
                    .font(.system(.body, design: .monospaced))
                    .frame(minHeight: 240, maxHeight: 320)
                    .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(p.divider, lineWidth: 1))
                    .disabled(editBusy)
            }
            TextField(
                l10n.tr("Revision note (optional)", "修订说明（可选）"),
                text: $editWhy
            )
            .textFieldStyle(.roundedBorder)
            .font(HQTypography.caption)
            .disabled(editBusy)
            if let editError {
                Text(editError)
                    .font(HQTypography.code)
                    .foregroundStyle(Theme.Status.waiting)
                    .textSelection(.enabled)
                    .fixedSize(horizontal: false, vertical: true)
            }
            HStack {
                Spacer()
                Button(l10n.tr("Cancel", "取消")) {
                    guard !editBusy else { return }
                    editingEntry = nil
                }
                .disabled(editBusy)
                Button(editBusy ? l10n.tr("Saving…", "保存中…") : l10n.tr("Save revision", "保存修订")) {
                    guard !editBusy else { return }
                    editBusy = true
                    editError = nil
                    let revealAfter = target.sensitive == true
                    store.reviseEntry(
                        id: target.id,
                        baseRevision: target.revision ?? "",
                        title: editTitle,
                        body: editBody,
                        why: editWhy,
                        altLang: hasAlt ? altLang : nil,
                        altTitle: hasAlt ? editAltTitle : nil,
                        altBody: hasAlt ? editAltBody : nil,
                        l10n: l10n
                    ) { err in
                        editBusy = false
                        if let err {
                            editError = err
                        } else {
                            editingEntry = nil
                            store.loadEntryDetail(target, reveal: revealAfter, force: true)
                            if showHistory { store.loadEntryHistory(target.id) }
                        }
                    }
                }
                .buttonStyle(.borderedProminent)
                .disabled(editBusy || editTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
        .padding(16)
        .frame(width: 580)
        .background(p.bg)
        .interactiveDismissDisabled(editBusy)
    }

}

/// `.sheet(item:)` wants an Identifiable; the pending act is identified by what it is
/// about to do to what.
private struct ActSheetItem: Identifiable {
    let pending: PendingAct
    var id: String { "\(pending.act)" }
}
