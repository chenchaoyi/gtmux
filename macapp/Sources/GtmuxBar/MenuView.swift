import AppKit
import SwiftUI

enum MenuAction {
    case localWorkspace, restore, newSession, environmentHealth, whatsNew, preferences, addServer, pairPhone, quit, startHQ, browsePanes, screenshot

    var closesMenuAfterAction: Bool {
        switch self {
        case .restore, .quit, .preferences, .addServer, .pairPhone, .newSession, .browsePanes, .screenshot: return false
        default: return true
        }
    }
}

/// MenuView is the popover (DESIGN §3): a header (logo + search + summary), the
/// agents grouped Needs-you → Working → Idle, and an
/// actions footer. A custom view (not NSMenu) so it can group, emphasize "needs
/// you", and stay calm elsewhere.
struct MenuView: View {
    @ObservedObject var store: AgentStore
    @ObservedObject var serverMode = ServerModeStore.shared
    @ObservedObject var l10n: L10n
    @ObservedObject var remote = RemoteAccess.shared
    @ObservedObject var localWorkspace = LocalWorkspace.shared
    @ObservedObject var share = ShareStore.shared
    @ObservedObject private var updater = Updater.shared
    @ObservedObject private var health = EnvironmentHealth.shared
    @ObservedObject var collapse = SectionCollapse.shared
    @ObservedObject private var visibility = MenuVisibility.shared
    @ObservedObject var remoteServers = RemoteServersStore.shared
    /// The HQ card's report (menubar-hq-report): open or closed, remembered across
    /// openings. It also opens itself the moment the card turns red — see
    /// `hqCardShouldAutoOpen`.
    @AppStorage("hq.cardExpanded") private var hqExpanded = false
    @StateObject private var hqCardData = HQCardStore()
    /// The panel's settled height, reported OUT to whoever hosts it — see PanelSize.
    @ObservedObject var panel = PanelSize.shared
    var onJump: (Agent) -> Void
    var onAction: (MenuAction) -> Void
    var onConversation: (Agent) -> Void = { _ in }
    var onFollow: (Agent) -> Void = { _ in }
    var onAdopt: (Agent) -> Void = { _ in }
    var onSend: (Agent, Int) -> Void = { _, _ in }
    var onUnwatch: (Agent) -> Void = { _ in }
    var onScreenshot: (Agent) -> Void = { _ in }
    var onClose: () -> Void = {}

    @State private var searchActive = false
    @State private var searchText = ""
    @State private var selected = 0
    @State private var expanded: String? // paneID of the waiting row showing 1/2/3
    @State private var expandedOptionNumbers: Set<Int> = []
    @State private var copiedRemotePane: String? = nil
    @State private var contentHeight: CGFloat = 0 // measured height of the agent list (see listHeight)
    @State private var chromeHeight: CGFloat = 0 // measured height of everything that is NOT the list
    @FocusState private var rootFocused: Bool
    @FocusState private var searchFocused: Bool
    @Environment(\.colorScheme) private var scheme

    /// How tall the LIST may be, so the whole panel still fits the screen.
    ///
    /// The reserve used to be a CONSTANT — `visible - 280`, a guess at "header + footer".
    /// It is MEASURED now: the chrome carries the HQ card (present only when a supervisor
    /// is running) and the update banner (present only when there is an update), so its
    /// height changes with what is running and a constant cannot track it. `chromeHeight`
    /// is the real sum of the two non-list groups, so the list gets exactly what is left.
    private var listMaxHeight: CGFloat {
        PanelMetrics.listMax(visible: panel.effectiveVisibleHeight, chrome: chromeHeight)
    }

    private var query: String { searchActive ? searchText : "" }
    private var sections: [AgentStore.RadarSection] {
        store.radarSections(query: query)
    }
    // Keyboard navigation only walks rows in EXPANDED sections (A4): a collapsed
    // section's agents are hidden, so ↑/↓ skip them.
    private var flat: [Agent] {
        sections.filter { !collapse.isCollapsed($0.status, errored: $0.errored) }.flatMap { $0.agents }
    }

    var body: some View {
        let p = Theme.Palette.of(scheme)
        VStack(spacing: 0) {
            // The chrome is measured DIRECTLY, in two groups, so nothing the list's own
            // height feeds back into. Deriving it as (total − list) also works on paper
            // and settles in two passes, but it is a loop, and a layout loop on a live
            // panel is a visible flicker away from being a bug. Measure the thing.
            VStack(spacing: 0) {
                header(p)
                if remoteServers.hasRemotes {
                    Divider()
                    serverSwitcherBar(p)
                }
                Divider()
                if !remoteServers.isViewingRemote {
                    hqCard(p)
                }
            }
            .background(GeometryReader { g in
                Color.clear.preference(key: ChromeHeight.self, value: g.size.height)
            })
            if remoteServers.isViewingRemote {
                remoteContent(p)
            } else {
                content(p)
            }
            VStack(spacing: 0) {
                Divider()
                if remoteServers.isViewingRemote {
                    HStack(spacing: 4) {
                        Text(l10n.tr("This Mac", "本机操作"))
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(p.fg3)
                        Spacer()
                    }
                    .padding(.horizontal, 12)
                    .padding(.top, 6)
                }
                footer(p)
            }
            .background(GeometryReader { g in
                Color.clear.preference(key: ChromeHeight.self, value: g.size.height)
            })
        }
        .frame(width: Theme.Size.popoverWidth)
        .onPreferenceChange(ChromeHeight.self) { h in
            let r = h.rounded()
            if abs(r - chromeHeight) >= 1 { chromeHeight = r }
        }
        // The panel reports its settled height to AppKit. NSPopover positions its window
        // from `contentSize`, and a SwiftUI view that resizes ITSELF never updates that —
        // see PanelSize for the measurement that proved it.
        .background(GeometryReader { g in
            Color.clear.preference(key: RootHeight.self, value: g.size.height)
        })
        .onPreferenceChange(RootHeight.self) { h in
            let r = h.rounded()
            if abs(r - panel.height) >= 1 { panel.height = r }
            dbg(String(format: "menu: root=%.0f chrome=%.0f listContent=%.0f listCap=%.0f screen=%.0f",
                       h, chromeHeight, contentHeight, listMaxHeight, panel.effectiveVisibleHeight))
        }
        .onChange(of: visibility.visible) { _, isVisible in
            if isVisible {
                remoteServers.refreshList(probe: true)
            }
        }
        .onChange(of: searchText) { _, _ in
            selected = 0
            expanded = nil
        }
        .onChange(of: flat.count) { _, count in
            if !remoteServers.isViewingRemote {
                selected = Self.clampedSelection(selected, rowCount: count)
            }
        }
        .onChange(of: filteredRemoteAgents.count) { _, count in
            if remoteServers.isViewingRemote {
                selected = Self.clampedSelection(selected, rowCount: count)
            }
        }
        .onChange(of: remoteServers.selectedID) { _, _ in
            selected = 0
            expanded = nil
            expandedOptionNumbers = []
            copiedRemotePane = nil
        }
        .onChange(of: expanded) { _, _ in
            expandedOptionNumbers = []
        }
        .onAppear {
            remoteServers.refreshList(probe: false)
        }
        .background {
            // Vibrancy blur + the DESIGN §9 tint, so it's a proper frosted panel
            // (not the bare blur that let the terminal bleed through as gray).
            ZStack { VisualEffect(); p.bg }.ignoresSafeArea()
        }
        .focusable()
        .focused($rootFocused)
        .onKeyPress(.upArrow) { move(-1); return .handled }
        .onKeyPress(.downArrow) { move(1); return .handled }
        .onKeyPress(.rightArrow) { expandSelectedWaiting() ? .handled : .ignored }
        .onKeyPress(.leftArrow) { if !searchActive, expanded != nil { expanded = nil; return .handled }; return .ignored }
        .onKeyPress(.return) { jumpSelected(); return .handled }
        .onKeyPress(.escape) { onEscape(); return .handled }
        // 1/2/3 reply when a waiting row is expanded (A1), plus / and Ctrl+N/P navigation.
        .onKeyPress { press in
            if !searchActive {
                if press.modifiers == .control {
                    let ch = press.characters.lowercased()
                    if ch == "n" { move(1); return .handled }
                    if ch == "p" { move(-1); return .handled }
                }
                if press.modifiers.isEmpty && press.characters == "/" {
                    toggleSearch()
                    return .handled
                }
            }
            if press.modifiers == .command && press.characters.lowercased() == "f" {
                if !searchActive { toggleSearch() } else { searchFocused = true }
                return .handled
            }
            if press.modifiers == [.option, .command] && press.characters.lowercased() == "u" {
                if !remoteServers.isViewingRemote, selected >= 0, selected < flat.count,
                   PaletteModel.isReviewableTmuxAgent(flat[selected]) {
                    toggleReviewFlag(flat[selected])
                    return .handled
                }
            }
            if remoteServers.isViewingRemote {
                guard let n = Self.replyOptionNumber(
                        characters: press.characters,
                        modifiersEmpty: press.modifiers.isEmpty,
                        searchActive: searchActive,
                        expandedPane: expanded,
                        loadedOptionNumbers: expandedOptionNumbers
                      ),
                      let pane = expanded,
                      filteredRemoteAgents.contains(where: { $0.paneID == pane && $0.state == .waiting })
                else { return .ignored }
                remoteServers.sendRemoteOption(paneID: pane, option: n)
                expanded = nil
                return .handled
            }
            guard let n = Self.replyOptionNumber(
                    characters: press.characters,
                    modifiersEmpty: press.modifiers.isEmpty,
                    searchActive: searchActive,
                    expandedPane: expanded,
                    loadedOptionNumbers: expandedOptionNumbers
                  ),
                  let pane = expanded, let a = flat.first(where: { $0.paneID == pane })
            else { return .ignored }
            onSend(a, n); expanded = nil
            return .handled
        }
        .onAppear { selected = 0; if !searchActive { rootFocused = true }; remote.refresh() }
        .environment(\.surfaceVisibility, visibility)
    }

    // MARK: header

    @ViewBuilder private func header(_ p: Theme.Palette) -> some View {
        VStack(spacing: 5) {
            HStack(spacing: 4) {
                GtmuxLogo(size: 15)
                Text("gtmux").font(.system(size: 13, weight: .semibold)).foregroundStyle(p.fg)
                    .padding(.leading, 3)
                Spacer()
                // Browse ALL panes (tiered-pane-control): a top-bar icon like the phone's,
                // NOT buried in the gear menu — reaching any pane is a first-class affordance,
                // not a low-frequency setting. Opens the separate browser window.
                // Screenshot to an agent: capture, mark, copy or send (⌥⌘4).
                Button { onAction(.screenshot) } label: {
                    Image(systemName: "camera.viewfinder").font(.system(size: 12))
                        .foregroundStyle(p.fg2)
                        .frame(width: 24, height: 22)
                }.buttonStyle(.plain)
                    .modifier(MenuHoverChrome(hoverFill: p.rowSelected))
                    .help(l10n.tr("Screenshot to an agent (⌥⌘4)", "截图发给 agent（⌥⌘4）"))
                Button { onAction(.browsePanes) } label: {
                    Image(systemName: "rectangle.split.2x2").font(.system(size: 12))
                        .foregroundStyle(p.fg2)
                        .frame(width: 24, height: 22)
                }.buttonStyle(.plain)
                    .modifier(MenuHoverChrome(hoverFill: p.rowSelected))
                    .help(l10n.tr("Browse all panes", "浏览所有 pane"))
                Button { toggleSearch() } label: {
                    Image(systemName: "magnifyingglass").font(.system(size: 12))
                        .foregroundStyle(searchActive ? Theme.Status.working : p.fg2)
                        .frame(width: 24, height: 22)
                }.buttonStyle(.plain)
                    .modifier(MenuHoverChrome(hoverFill: p.rowSelected))
                    .help(l10n.tr("Search agents (/ or ⌘F)", "搜索 agent（/ 或 ⌘F）"))
            }
            if searchActive {
                HStack(spacing: 6) {
                    TextField(l10n.tr("Search agents…", "搜索 agent…"), text: $searchText)
                        .textFieldStyle(.plain).font(.system(size: 12)).foregroundStyle(p.fg)
                        .focused($searchFocused)
                    if !searchText.isEmpty {
                        Text("\(flat.count)")
                            .font(.system(size: 10, weight: .semibold, design: .monospaced))
                            .foregroundStyle(p.fg3)
                            .monospacedDigit()
                    }
                    Button {
                        if !searchText.isEmpty {
                            searchText = ""
                            searchFocused = true
                        } else {
                            toggleSearch()
                        }
                    } label: {
                        Image(systemName: "xmark.circle.fill")
                            .font(.system(size: 13))
                            .foregroundStyle(p.fg3)
                    }
                    .buttonStyle(.plain)
                    .help(searchText.isEmpty ? l10n.tr("Close search (Esc)", "关闭搜索（Esc）")
                                             : l10n.tr("Clear search", "清空搜索"))
                }
                .padding(.horizontal, 7).padding(.vertical, 4)
                .background(RoundedRectangle(cornerRadius: 6, style: .continuous)
                    .fill(scheme == .dark ? Color.white.opacity(0.06) : Color.black.opacity(0.05)))
            } else {
                HStack(spacing: 6) {
                    Text(summaryText).font(Theme.Font.summary).foregroundStyle(p.fg2)
                    // Server mode, stated where the eye already lands. Read-only: this
                    // is the ambient half (the glyph carries it in the bar), and every
                    // way to CHANGE it lives in Preferences, because it ends at a
                    // password typed here.
                    if serverMode.status?.isOn == true {
                        Text("·").font(Theme.Font.summary).foregroundStyle(p.fg3)
                        Text(l10n.tr("Runs with lid closed", "合盖保持运行"))
                            .font(Theme.Font.summary)
                            .foregroundStyle(serverMode.status?.needsAttention == true
                                             ? Theme.Status.waiting : p.fg2)
                    }
                    Spacer()
                }
            }
        }
        .padding(.horizontal, 12).padding(.top, 10).padding(.bottom, 7)
    }

    @ViewBuilder private func serverSwitcherBar(_ p: Theme.Palette) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 6) {
                serverChip(
                    id: nil,
                    label: remoteServers.localName.isEmpty ? l10n.tr("This Mac", "本机") : remoteServers.localName,
                    dotColor: store.mostUrgent.color,
                    waitingCount: store.waiting,
                    p: p
                )
                ForEach(remoteServers.remotes) { remote in
                    let dot: Color = {
                        if remote.probed == true && remote.online != true { return p.fg3 }
                        if (remote.waiting ?? 0) > 0 { return Theme.Status.waiting }
                        if (remote.working ?? 0) > 0 { return Theme.Status.working }
                        return Theme.Status.idle
                    }()
                    serverChip(
                        id: remote.id,
                        label: remote.name,
                        dotColor: dot,
                        waitingCount: remote.waiting ?? 0,
                        p: p
                    )
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
        }
    }

    @ViewBuilder private func serverChip(id: String?, label: String, dotColor: Color, waitingCount: Int, p: Theme.Palette) -> some View {
        let active = remoteServers.selectedID == id
        Button {
            remoteServers.select(id)
        } label: {
            HStack(spacing: 5) {
                Circle().fill(dotColor).frame(width: 6, height: 6)
                Text(label)
                    .font(.system(size: 11.5, weight: active ? .semibold : .regular))
                    .foregroundStyle(active ? p.fg : p.fg2)
                    .lineLimit(1)
                if waitingCount > 0 {
                    Text("\(waitingCount)")
                        .font(.system(size: 10, weight: .semibold, design: .monospaced))
                        .foregroundStyle(Theme.Status.waiting)
                }
            }
            .padding(.horizontal, 8)
            .padding(.vertical, 4)
            .background(
                Capsule()
                    .fill(active ? p.rowSelected : Color.clear)
                    .overlay(Capsule().stroke(active ? p.fg2.opacity(0.45) : p.divider, lineWidth: 1))
            )
        }
        .buttonStyle(.plain)
    }

    private var filteredRemoteAgents: [Agent] {
        remoteServers.remoteAgents.filter { a in
            if query.isEmpty { return true }
            let q = query.lowercased()
            return a.primary.lowercased().contains(q)
                || a.agent.lowercased().contains(q)
                || a.session.lowercased().contains(q)
                || a.paneID.lowercased().contains(q)
        }
    }

    @ViewBuilder private func remoteContent(_ p: Theme.Palette) -> some View {
        let filtered = filteredRemoteAgents
        ScrollView {
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 6) {
                    Text(remoteServers.selectedRemote?.name ?? "")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(p.fg2)
                    Spacer()
                    Button {
                        remoteServers.openInWeb(paneID: nil)
                        onClose()
                    } label: {
                        Text(l10n.tr("Open in Web", "在浏览器打开"))
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(Theme.Status.working)
                    }
                    .buttonStyle(.plain)
                }
                .padding(.horizontal, 12)
                .padding(.top, 8)

                if remoteServers.remoteLoading && remoteServers.remoteAgents.isEmpty {
                    Text(l10n.tr("Loading remote sessions…", "正在加载远端会话…"))
                        .font(.system(size: 12))
                        .foregroundStyle(p.fg3)
                        .padding(.horizontal, 12)
                        .padding(.vertical, 16)
                } else if let err = remoteServers.remoteError, remoteServers.remoteAgents.isEmpty {
                    VStack(alignment: .leading, spacing: 6) {
                        Text(l10n.tr("Server unreachable (\(err))", "无法连接到该服务器（\(err)）"))
                            .font(.system(size: 12))
                            .foregroundStyle(p.fg2)
                        Button(l10n.tr("Retry", "重试")) {
                            remoteServers.refreshSelectedRemoteAgents()
                        }
                        .font(.system(size: 11.5, weight: .medium))
                    }
                    .padding(.horizontal, 12)
                    .padding(.vertical, 14)
                } else if filtered.isEmpty {
                    Text(l10n.tr("No active agent sessions on this server.", "该服务器当前没有活跃的 agent 会话。"))
                        .font(.system(size: 12))
                        .foregroundStyle(p.fg3)
                        .padding(.horizontal, 12)
                        .padding(.vertical, 16)
                } else {
                    ForEach(Array(filtered.enumerated()), id: \.element.id) { idx, agent in
                        let isSelected = idx == selected
                        let isCopied = copiedRemotePane == agent.paneID && !agent.paneID.isEmpty
                        let isExpanded = agent.state == .waiting && !agent.paneID.isEmpty && expanded == agent.paneID
                        VStack(spacing: 0) {
                            HStack(spacing: 8) {
                                Circle().fill(agent.state.color).frame(width: 7, height: 7)
                                VStack(alignment: .leading, spacing: 2) {
                                    HStack(spacing: 5) {
                                        Text(agent.primary)
                                            .font(.system(size: 12.5, weight: .medium))
                                            .foregroundStyle(p.fg)
                                            .lineLimit(1)
                                        if agent.needsReview {
                                            Self.reviewIndicatorView(for: agent, l10n: l10n)
                                        }
                                    }
                                    let meta = [agent.agent, agent.session, agent.paneID].filter { !$0.isEmpty }.joined(separator: " · ")
                                    Text(meta)
                                        .font(.system(size: 10.5))
                                        .foregroundStyle(p.fg3)
                                        .lineLimit(1)
                                }
                                Spacer()
                                if agent.state == .waiting && !agent.paneID.isEmpty {
                                    Button {
                                        expanded = isExpanded ? nil : agent.paneID
                                    } label: {
                                        Text(l10n.tr("Reply", "回应"))
                                            .font(.system(size: 10.5, weight: .semibold))
                                            .foregroundStyle(Theme.Status.waiting)
                                            .padding(.horizontal, 6)
                                            .padding(.vertical, 3)
                                            .background(RoundedRectangle(cornerRadius: 4).fill(Theme.Status.waiting.opacity(0.14)))
                                    }
                                    .buttonStyle(.plain)
                                    .help(l10n.tr("Expand 1/2/3 quick reply (→)", "展开 1/2/3 快捷回应（→）"))
                                }
                                if !agent.paneID.isEmpty {
                                    Button {
                                        remoteServers.openInTerminal(paneID: agent.paneID)
                                        onClose()
                                    } label: {
                                        Image(systemName: "terminal")
                                            .font(.system(size: 12))
                                            .foregroundStyle(p.fg2)
                                            .frame(width: 22, height: 22)
                                    }
                                    .buttonStyle(.plain)
                                    .help(l10n.tr("Open gtmux attach in terminal", "在终端打开 gtmux attach"))

                                    Button {
                                        remoteServers.copyAttachCommand(paneID: agent.paneID)
                                        copiedRemotePane = agent.paneID
                                        let pid = agent.paneID
                                        DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                                            if copiedRemotePane == pid { copiedRemotePane = nil }
                                        }
                                    } label: {
                                        Image(systemName: isCopied ? "checkmark" : "doc.on.doc")
                                            .font(.system(size: 12))
                                            .foregroundStyle(isCopied ? Theme.Status.idle : p.fg3)
                                            .frame(width: 22, height: 22)
                                    }
                                    .buttonStyle(.plain)
                                    .help(isCopied
                                          ? l10n.tr("Copied gtmux attach command", "已复制 gtmux attach 命令")
                                          : l10n.tr("Copy gtmux attach command", "复制 gtmux attach 终端命令"))
                                }
                            }
                            .padding(.horizontal, 10)
                            .padding(.vertical, 6)
                            .background(RoundedRectangle(cornerRadius: 6, style: .continuous)
                                .fill(isSelected ? p.rowSelected : Color.clear))
                            .modifier(MenuHoverChrome(hoverFill: p.rowSelected))
                            .padding(.horizontal, 4)
                            .contentShape(Rectangle())
                            .onTapGesture {
                                selected = idx
                                remoteServers.openInWeb(paneID: agent.paneID.isEmpty ? nil : agent.paneID)
                                onClose()
                            }
                            if isExpanded {
                                WaitingReplyView(
                                    agent: agent,
                                    l10n: l10n,
                                    remoteID: remoteServers.selectedID,
                                    onSend: { n in
                                        remoteServers.sendRemoteOption(paneID: agent.paneID, option: n)
                                        expanded = nil
                                    },
                                    onJump: {
                                        remoteServers.openInWeb(paneID: agent.paneID)
                                        onClose()
                                    },
                                    onOptionsLoaded: { opts in
                                        if expanded == agent.paneID {
                                            expandedOptionNumbers = Set(opts.map(\.n))
                                        }
                                    }
                                )
                            }
                        }
                    }
                }
            }
            .padding(.bottom, 8)
            .background(GeometryReader { g in
                Color.clear.preference(key: ListContentHeight.self, value: g.size.height)
            })
        }
        .frame(height: min(max(contentHeight, 96), listMaxHeight))
        .onPreferenceChange(ListContentHeight.self) { h in
            let r = h.rounded()
            if abs(r - contentHeight) >= 1 { contentHeight = r }
        }
    }

    var summaryText: String {
        if remoteServers.isViewingRemote {
            if remoteServers.remoteLoading && remoteServers.remoteAgents.isEmpty {
                return l10n.tr("Remote · loading…", "远端 · 加载中…")
            }
            if remoteServers.remoteError != nil && remoteServers.remoteAgents.isEmpty {
                return l10n.tr("Remote · unreachable", "远端 · 无法连接")
            }
            let rAgents = remoteServers.remoteAgents
            if rAgents.isEmpty {
                return l10n.tr("Remote · no agents", "远端 · 没有 agent")
            }
            let waiting = rAgents.filter { $0.state == .waiting }.count
            let errored = rAgents.filter { $0.state == .idle && $0.errored }.count
            let working = rAgents.filter { $0.state == .working }.count
            let idle = rAgents.filter { $0.state.section == .idle && !$0.errored }.count
            var rParts: [String] = []
            if waiting > 0 { rParts.append(l10n.tr("\(waiting) awaiting input", "\(waiting) 待输入")) }
            if errored > 0 { rParts.append(l10n.tr("\(errored) errored", "\(errored) 出错")) }
            if working > 0 { rParts.append(l10n.tr("\(working) working", "\(working) 运行中")) }
            if idle > 0 || rParts.isEmpty { rParts.append(l10n.tr("\(idle) idle", "\(idle) 空闲")) }
            return rParts.joined(separator: " · ")
        }
        let n = store.total
        if n == 0 {
            return store.agents.isEmpty ? l10n.tr("no agents", "没有 agent")
                : l10n.tr("External conversations · HQ off", "外部会话 · 未开启 HQ 跟进")
        }
        // Align counts 1-to-1 with the visible sections below: tmux worker sections
        // (waiting, errored, working, idle) are never inflated by external/native rows,
        // and external/elsewhere sections report their own counts when present.
        let tmuxRows = store.agents.filter { !$0.isSupervisor && !$0.isNative && !$0.watched }
        let elsewhereRows = store.nativeSessions(query: "")
        let externalRows = store.nativeSessions(query: "", desktop: true)

        var parts: [String] = []
        if !tmuxRows.isEmpty {
            let waiting = tmuxRows.filter { $0.state == .waiting }.count
            let errored = tmuxRows.filter { $0.state == .idle && $0.errored }.count
            let working = tmuxRows.filter { $0.state == .working }.count
            let idle = tmuxRows.filter { $0.state.section == .idle && !$0.errored }.count
            if waiting > 0 { parts.append(l10n.tr("\(waiting) awaiting input", "\(waiting) 待输入")) }
            if errored > 0 { parts.append(l10n.tr("\(errored) errored", "\(errored) 出错")) }
            parts.append(l10n.tr("\(working) working", "\(working) 运行中"))
            parts.append(l10n.tr("\(idle) idle", "\(idle) 空闲"))
        } else {
            let nativeManaged = store.managedAgents.filter { !$0.isSupervisor && !$0.isDesktop }
            if !nativeManaged.isEmpty {
                let waiting = nativeManaged.filter { $0.state == .waiting }.count
                let errored = nativeManaged.filter { $0.state == .idle && $0.errored }.count
                let working = nativeManaged.filter { $0.state == .working }.count
                let idle = nativeManaged.filter { $0.state.section == .idle && !$0.errored }.count
                if waiting > 0 { parts.append(l10n.tr("\(waiting) awaiting input", "\(waiting) 待输入")) }
                if errored > 0 { parts.append(l10n.tr("\(errored) errored", "\(errored) 出错")) }
                parts.append(l10n.tr("\(working) working", "\(working) 运行中"))
                parts.append(l10n.tr("\(idle) idle", "\(idle) 空闲"))
            }
        }
        if !elsewhereRows.isEmpty && !tmuxRows.isEmpty {
            parts.append(l10n.tr("\(elsewhereRows.count) elsewhere", "\(elsewhereRows.count) 不在 tmux"))
        }
        if !externalRows.isEmpty {
            parts.append(l10n.tr("\(externalRows.count) external", "\(externalRows.count) 外部"))
        }
        return parts.joined(separator: " · ")
    }

    // MARK: HQ card (hq-presentation change)

    // The supervisor (中控) is a META session — it watches the others, so it gets
    // its OWN layer between the summary and the sections (never a section row).
    // A ROLE BANNER ("参谋长 / CHIEF OF STAFF" + a purpose line) plus a FRAMED,
    // bordered panel are what set it apart at a glance — agent rows carry neither,
    // so HQ never reads as one-more-session. Running → brand avatar + status badge
    // + its task line, click = focus. Absent → a quiet ghost affordance that shells
    // `gtmux hq`. Hidden while searching and on the true empty state (first-run
    // keeps its own UX). Chrome stays neutral (DESIGN 铁律: color = status only —
    // the sole status color here is the badge).
    @ViewBuilder private func hqCard(_ p: Theme.Palette) -> some View {
        if !searchActive && store.total > 0 {
            VStack(alignment: .leading, spacing: 6) {
                // Role banner — the "this is the oversight layer, not a session" cue.
                HStack(spacing: 5) {
                    Image(systemName: "eye.fill").font(.system(size: 12))
                    Text(l10n.tr("HQ", "HQ"))
                        .font(.system(size: 9.5, weight: .semibold)).tracking(0.9)
                    Spacer(minLength: 6)
                    if store.supervisor != nil {
                        if Self.showsHQBannerDoors(expanded: hqExpanded) {
                            // Keep compact banner doors only while the report table is collapsed
                            // so expanded mode never duplicates the Knowledge / Board doors below.
                            hqReaderButton(p,
                                           help: l10n.tr("Overview", "总览"), tab: .board)
                            hqReaderButton(p,
                                           help: l10n.tr("Knowledge base", "知识库"), tab: .knowledge)
                        }
                    } else {
                        Text(l10n.tr("watches all sessions", "统观全局"))
                            .font(.system(size: 9))
                    }
                }
                .foregroundStyle(p.fg3)
                .padding(.horizontal, 4)

                if let hq = store.supervisor {
                    // The HQ MEDALLION (menubar-hq-state-parity): the same circular HQ
                    // token as the mobile disc (MOBILE §17), whose ring + badge carry the
                    // full six-state model. This supersedes the v2 "no badge" card — the
                    // two surfaces now read the supervisor identically (DESIGN §12). The
                    // ring is the at-a-glance layer; the intelligence headline is the
                    // sentence. Red states (HQ waiting / a worker waiting / a resource
                    // bottleneck) tint the headline too; the ring/badge says which.
                    let state = store.hqState
                    let attention = state == .hqCall || state == .needsYou || state == .resource
                    VStack(spacing: 0) {
                        HStack(spacing: 11) {
                            // The head opens goal-oriented interaction. The adjacent disclosure
                            // remains a separate report target; Terminal is an explicit
                            // secondary action rather than the default conversation surface.
                            Button { onClose(); HQWorkspaceController.shared.show(l10n: l10n) } label: {
                                HStack(spacing: 11) {
                                    HQMedallion(state: state, waitingCount: store.workerWaiting, size: 30, badgeBG: p.bg)
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text("gtmux HQ")
                                            .font(.system(size: 12.5, weight: .semibold)).foregroundStyle(p.fg)
                                        // The INTELLIGENCE HEADLINE (hq-meta-layer): a synthesized
                                        // chief-of-staff conclusion — names who needs attention + how many
                                        // others are normal — REPLACING the anonymous fleet pips (pure
                                        // redundancy with the list) and the unreliable pane-title.
                                        Text(fleetHeadlineText(state))
                                            .font(.system(size: 11))
                                            .foregroundStyle(attention ? Theme.Status.waiting : p.fg2)
                                            .lineLimit(1).truncationMode(.tail)
                                    }
                                    Spacer(minLength: 6)
                                }
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            .help(l10n.tr("Open HQ workspace", "打开 HQ 工作台"))
                            .contextMenu { Button(l10n.tr("Open HQ in Terminal", "在终端打开 HQ")) { onJump(hq) } }
                            hqDisclosure(p)
                        }
                        .padding(.horizontal, 11).padding(.vertical, 9)
                        if hqExpanded {
                            Divider().padding(.horizontal, 11)
                            hqReportTable(p)
                        } else if let alertRow = Self.collapsedHQAlertRow(
                            state: state, resource: store.resource, zh: l10n.lang == "zh") {
                            Divider().padding(.horizontal, 11)
                            hqReportRowView(alertRow, zh: l10n.lang == "zh", p)
                                .padding(.vertical, 3)
                        }
                    }
                    .background(hqPanel(p))
                    .onAppear { syncReportPolling() }
                    .onDisappear { hqCardData.stop() }
                    .onChange(of: hqExpanded) { syncReportPolling() }
                    .onChange(of: visibility.visible) { syncReportPolling() }
                } else {
                    Button { onClose(); HQWorkspaceController.shared.show(l10n: l10n) } label: {
                        HStack(spacing: 11) {
                            HQMedallion(state: .absent, size: 30, badgeBG: p.bg)
                            Text(l10n.tr("gtmux HQ · Not running", "gtmux HQ · 未运行"))
                                .font(.system(size: 11)).foregroundStyle(p.fg3)
                            Spacer(minLength: 6)
                            Image(systemName: "chevron.right").font(.system(size: 13)).foregroundStyle(p.fg3)
                        }
                        .padding(.horizontal, 11).padding(.vertical, 9)
                        .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .strokeBorder(p.divider, style: StrokeStyle(lineWidth: 1, dash: [4, 3])))
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .help(l10n.tr("Open HQ workspace", "打开 HQ 工作台"))
                    .contextMenu { Button(l10n.tr("Start HQ in Terminal", "在终端启动 HQ")) { onAction(.startHQ) } }
                }
            }
            .padding(.horizontal, 8).padding(.top, 8)
        }
    }

    // MARK: the chief-of-staff report (menubar-hq-report)

    /// The card's data is read only while the report is showing in an OPEN popover —
    /// collapsed or closed, the card costs nothing beyond the medallion's resource poll.
    private func syncReportPolling() {
        if hqExpanded && visibility.visible && store.supervisor != nil {
            hqCardData.start()
        } else {
            hqCardData.stop()
        }
    }

    /// ⌄ / ⌃ at the right end of the head. Its own 22×18 target, like the banner's marks.
    @ViewBuilder private func hqDisclosure(_ p: Theme.Palette) -> some View {
        Button { hqExpanded.toggle() } label: {
            Image(systemName: hqExpanded ? "chevron.up" : "chevron.down")
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(hqExpanded ? p.fg2 : p.fg3)
                .frame(width: 22, height: 18)
                .background(RoundedRectangle(cornerRadius: 4, style: .continuous)
                    .fill(hqExpanded ? p.rowSelected : Color.clear))
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help(hqExpanded ? l10n.tr("Hide HQ's report", "收起 HQ 报告")
                         : l10n.tr("Show HQ's report", "展开 HQ 报告"))
        .accessibilityLabel(l10n.tr("HQ's report", "HQ 报告"))
    }

    /// The phone's report table, inside the panel: key column · value · a door where the
    /// row opens a reader. What goes on it is `hqReportRows`; this only draws.
    @ViewBuilder private func hqReportTable(_ p: Theme.Palette) -> some View {
        let zh = l10n.lang == "zh"
        let rows = hqReportRows(hqCardData.input(resource: store.resource), zh: zh)
        VStack(alignment: .leading, spacing: 0) {
            if rows.isEmpty {
                Text(l10n.tr("reading…", "读取中…"))
                    .font(.system(size: 11)).foregroundStyle(p.fg3)
                    .padding(.horizontal, 11).padding(.vertical, 6)
            }
            ForEach(rows, id: \.key) { row in
                hqReportRowView(row, zh: zh, p)
            }
        }
        .padding(.vertical, 3)
    }

    static func showsHQBannerDoors(expanded: Bool) -> Bool { !expanded }

    /// When collapsed on a red machine tier, surface only the red machine alert row
    /// inline so the user sees the bottleneck immediately without expanding all routine rows.
    static func collapsedHQAlertRow(state: HQState, resource: ResourceReport?, zh: Bool) -> HQReportRow? {
        guard state == .resource, let resource, resource.machine.tier == "red" else { return nil }
        let input = HQReportInput(machine: resource.machine, orphans: resource.orphans?.count ?? 0)
        return hqReportRows(input, zh: zh).first { $0.key == .machine && $0.tone == .red }
    }

    /// Resolve the workspace destination for an HQ report row. `HQ acts` (.did) opens
    /// HQ Workspace Activity while resource rows open their dedicated resource tab.
    static func hqRowDestination(for row: HQReportRow) -> HQWorkspaceSelection? {
        if let tab = row.door { return .resource(tab) }
        if row.key == .did { return .activity }
        return nil
    }

    @ViewBuilder private func hqReportRowView(_ row: HQReportRow, zh: Bool, _ p: Theme.Palette) -> some View {
        // Red only for the machine at the red tier, amber only for a debt past its line —
        // the same two tones the phone's card allows itself. Everything else is prose.
        let color: Color = row.tone == .red ? Theme.Status.waiting
            : row.tone == .amber ? Theme.Status.errored : p.fg2
        let destination = Self.hqRowDestination(for: row)
        let body = HStack(alignment: .top, spacing: 8) {
            // The key column's width is measured per language (the phone's rule: en 80 /
            // zh 48) — five rows sharing one width is what makes it a table.
            Text(row.label)
                .font(.system(size: 10, weight: .bold, design: .monospaced))
                .textCase(zh ? nil : .uppercase).kerning(0.5)
                .foregroundStyle(p.fg3)
                .lineLimit(1).minimumScaleFactor(0.85)
                .frame(width: zh ? 54 : 86, alignment: .leading)
                .padding(.top, 1)
            Text(row.value)
                .font(.system(size: 11)).foregroundStyle(color)
                .lineLimit(row.wraps ? 2 : 1).truncationMode(.tail)
                .frame(maxWidth: .infinity, alignment: .leading)
            if destination != nil {
                Image(systemName: "chevron.right")
                    .font(.system(size: 12, weight: .semibold)).foregroundStyle(p.fg3)
                    .padding(.top, 1)
            } else {
                Color.clear.frame(width: 12, height: 1)
            }
        }
        .padding(.horizontal, 11).padding(.vertical, 4)
        .contentShape(Rectangle())
        if let destination {
            Button { onClose(); HQWorkspaceController.shared.show(l10n: l10n, selection: destination) } label: { body }
                .buttonStyle(.plain)
                .modifier(MenuHoverChrome(hoverFill: p.rowSelected, cornerRadius: 6))
                .help(l10n.tr("Open", "打开"))
        } else {
            body
        }
    }

    /// One of the supervisor's two document entrances, as a mark in the role banner.
    @ViewBuilder private func hqReaderButton(_ p: Theme.Palette, help: String,
                                             tab: HQResourcePage) -> some View {
        Button { onClose(); HQWorkspaceController.shared.show(l10n: l10n, selection: tab.workspaceShortcut) } label: {
            Image(systemName: tab.shortcutSymbol)
                .font(.system(size: 12)) // DESIGN §16 floor — and these carry no label
                .foregroundStyle(p.fg3)
                .frame(width: 22, height: 18)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .modifier(MenuHoverChrome(hoverFill: p.rowSelected, cornerRadius: 4))
        .help(help)
        .accessibilityLabel(help)
    }

    // fleetHeadlineText renders the deterministic chief-of-staff conclusion shown as the
    // HQ card subtitle (hq-meta-layer). The KIND decision lives in AgentStore.fleetHeadline
    // (pure + unit-tested) so it stays consistent with the medallion color — crucially a
    // red .resource tier now SPEAKS ("machine under pressure") instead of falsely reading
    // "all normal — nothing needs attention" while the row is red. Zero LLM, single-source with
    // the mobile card.
    private func fleetHeadlineText(_ state: HQState) -> String {
        switch AgentStore.fleetHeadline(state: state, agents: store.agents) {
        case .call:
            return l10n.tr("needs confirmation", "需要确认")
        case .worker(let name, let others):
            return others > 0
                ? l10n.tr("\(name) needs attention · \(others) other\(others == 1 ? "" : "s") normal", "\(name) 待处理 · 其余 \(others) 个正常")
                : l10n.tr("\(name) needs attention", "\(name) 待处理")
        case .workers(let n):
            return l10n.tr("\(n) sessions need attention", "\(n) 个会话待处理")
        case .resource:
            // Cause-agnostic on purpose: the red resource tier can now be disk, memory,
            // load, OR a draining low battery (resource-watch battery). Tapping through
            // to `gtmux resource` shows the specific reason.
            return l10n.tr("machine under pressure", "机器资源紧张")
        case .allNormal:
            return l10n.tr("all normal, nothing needs attention", "都正常，不用你介入")
        }
    }

    // A framed, faintly-elevated panel. The 1px border is the primary "not a row"
    // signal (agent rows have none); the fill stays a whisper so chrome never
    // competes with the status language.
    private func hqPanel(_ p: Theme.Palette) -> some View {
        RoundedRectangle(cornerRadius: 10, style: .continuous)
            .fill(p.rowSelected.opacity(0.5))
            .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous)
                .strokeBorder(p.divider, lineWidth: 1))
    }

    // MARK: content

    enum ContentState { case empty, noMatches, list }
    // Visibility is independent of managed counts: status-only desktop rows must
    // remain reachable even when there are no tmux agents.
    var contentState: ContentState {
        if store.agents.isEmpty { return .empty }
        return listItems.isEmpty ? .noMatches : .list
    }

    @ViewBuilder private func content(_ p: Theme.Palette) -> some View {
        if contentState == .empty {
            EmptyStateView(l10n: l10n, onNew: { onAction(.newSession) })
        } else if contentState == .noMatches {
            Text(l10n.tr("No matches", "无匹配"))
                .font(.system(size: 12)).foregroundStyle(p.fg3)
                .frame(maxWidth: .infinity).padding(.vertical, 22)
        } else {
            ScrollView {
                // ONE flat ForEach (headers + rows) — nested ForEach left a row's
                // status badge stale when an agent moved between sections.
                LazyVStack(alignment: .leading, spacing: 1) {
                    ForEach(listItems) { item in
                        switch item {
                        case let .header(status, errored, hasUnread, count):
                            SectionHeader(status: status, errored: errored, count: count,
                                          collapsed: collapse.isCollapsed(status, errored: errored),
                                          l10n: l10n,
                                          onClearAll: (status == .idle && !errored && hasUnread) ? { clearAllReviewFlags() } : nil) {
                                collapse.toggle(status, errored: errored)
                                selected = 0
                            }
                        case let .agent(agent, idx):
                            VStack(spacing: 0) {
                                AgentRowView(agent: agent, selected: idx == selected,
                                             expanded: expanded == agent.paneID,
                                             canReply: agent.state == .waiting, l10n: l10n,
                                             onReply: { toggleExpand(agent) },
                                             onJump: { jumpAndAutoClear(agent) },
                                             onScreenshot: { onScreenshot(agent) },
                                             onLocalWorkspace: { onAction(.localWorkspace) },
                                             onToggleReview: { toggleReviewFlag(agent) })
                                    .onHover { if $0 { selected = idx } }
                                    .onTapGesture { jumpAndAutoClear(agent) }
                                if agent.state == .waiting, expanded == agent.paneID {
                                    WaitingReplyView(agent: agent, l10n: l10n,
                                                     onSend: { n in onSend(agent, n); expanded = nil },
                                                     onJump: { jumpAndAutoClear(agent) },
                                                     onOptionsLoaded: { opts in
                                                         if expanded == agent.paneID {
                                                             expandedOptionNumbers = Set(opts.map(\.n))
                                                         }
                                                     })
                                }
                            }
                        case let .nativeHeader(count):
                            NativeHeader(count: count, l10n: l10n, collapsed: collapse.isCollapsed(.elsewhere)) { collapse.toggle(.elsewhere) }
                        case let .desktopHeader(count):
                            NativeHeader(count: count, l10n: l10n, desktop: true, collapsed: collapse.isCollapsed(.external)) { collapse.toggle(.external) }
                        case let .native(agent):
                            // Sense-only: no jump on tap, no reply. Adoptable ones can
                            // be resumed into tmux.
                            NativeRowView(agent: agent, l10n: l10n, onAdopt: { onAdopt(agent) }, onFollow: { onFollow(agent) }, onConversation: { onConversation(agent) })
                        case let .watchedHeader(count):
                            WatchedHeader(count: count, l10n: l10n)
                        case let .watched(agent):
                            // A promoted plain pane: focus on tap; an unwatch affordance.
                            WatchedRowView(agent: agent, l10n: l10n,
                                           onFocus: { onJump(agent) },
                                           onUnwatch: { onUnwatch(agent) })
                        }
                    }
                }
                .padding(.vertical, 4)
                // Measure what the list actually WANTS to be, so the popover can grow to
                // it. See listHeight for why maxHeight alone was not enough.
                .background(GeometryReader { g in
                    Color.clear.preference(key: ListContentHeight.self, value: g.size.height)
                })
            }
            .frame(height: listHeight)
            .onPreferenceChange(ListContentHeight.self) { h in
                // Quantized to whole points and only on a real change: a preference that
                // feeds back into the frame it measures can otherwise oscillate by
                // sub-pixel amounts every layout pass.
                let r = h.rounded()
                if abs(r - contentHeight) >= 1 { contentHeight = r }
            }
        }
    }

    /// The height the list is actually GIVEN.
    ///
    /// `.frame(maxHeight:)` alone left the popover showing three rows on a screen with
    /// room for seventeen. A SwiftUI `ScrollView` has no intrinsic content height — it is
    /// happy at any size — so inside an `NSHostingController` that sizes itself to fit, it
    /// collapsed toward its minimum and the generous cap was never reached. A cap answers
    /// "how tall may you be", and nothing was answering "how tall do you want to be".
    ///
    /// So the content measures itself and that measurement becomes the height, still
    /// bounded by the cap. The popover now grows with the fleet: a handful of agents is a
    /// short panel, a full fleet fills the available screen and only then scrolls.
    private var listHeight: CGFloat {
        min(max(contentHeight, 1), listMaxHeight)
    }

    /// Flattened list of section headers + agent rows, each with a stable id, so
    /// SwiftUI reconciles a single identity space (no cross-section staleness).
    enum ListItem: Identifiable {
        case header(Status, Bool, Bool, Int) // status, errored?, hasUnread?, count
        case agent(Agent, Int) // agent + its flat index (for keyboard selection)
        case desktopHeader(Int)
        case nativeHeader(Int)  // the "Elsewhere / 不在 tmux" category header
        case native(Agent)      // a sensed non-tmux session (desktop reader or terminal Adopt)
        case watchedHeader(Int) // the "Watched / 关注" category header
        case watched(Agent)     // a user-promoted plain pane (focus + unwatch)
        var id: String {
            switch self {
            case let .header(s, errored, _, _):
                return "h:" + (errored ? "errored" : s.rawValue)
            // status and review state are part of the identity so section moves rebuild cleanly.
            case let .agent(a, _): return "a:" + a.id + ":" + a.status + ":" + (a.needsReview ? (a.reviewSource ?? "auto") : "0")
            case .desktopHeader: return "h:desktop"
            case .nativeHeader: return "h:native"
            case let .native(a): return "n:" + a.id + ":" + a.status
            case .watchedHeader: return "h:watched"
            case let .watched(a): return "w:" + a.id
            }
        }
    }

    var listItems: [ListItem] {
        var items: [ListItem] = []
        var idx = 0
        for section in sections {
            items.append(.header(section.status, section.errored, section.hasUnread, section.agents.count))
            if collapse.isCollapsed(section.status, errored: section.errored) { continue }
            for a in section.agents {
                items.append(.agent(a, idx))
                idx += 1
            }
        }
        // Opt-in watched plain panes as their own trailing category (tiered-pane-
        // control) — below the agents, above natives. Hidden when there are none.
        let watched = store.watchedPanes(query: query)
        if !watched.isEmpty {
            items.append(.watchedHeader(watched.count))
            for a in watched { items.append(.watched(a)) }
        }
        // Sensed non-tmux sessions as their own trailing category (not keyboard-
        // navigable — sense-only). Hidden entirely when there are none.
        let natives = store.nativeSessions(query: query)
        if !natives.isEmpty {
            items.append(.nativeHeader(natives.count))
            if !collapse.isCollapsed(.elsewhere) {
                for a in natives { items.append(.native(a)) }
            }
        }
        let desktops = store.nativeSessions(query: query, desktop: true)
        if !desktops.isEmpty {
            items.append(.desktopHeader(desktops.count))
            if !collapse.isCollapsed(.external) {
                for a in desktops { items.append(.native(a)) }
            }
        }
        return items
    }

    // MARK: footer

    enum EnvironmentDisplayMode: Equatable {
        case hidden
        case compactBadge(Int)
        case fullBanner
    }

    static func environmentDisplayMode(checking: Bool, failed: Bool, report: EnvironmentReport?) -> EnvironmentDisplayMode {
        if checking || failed || (report?.counts["blocking"] ?? 0) > 0 {
            return .fullBanner
        }
        if let rec = report?.counts["recommended"], rec > 0 {
            return .compactBadge(rec)
        }
        return .hidden
    }

    static func formatVersionLabel(version: String, state: Updater.State, l10n: L10n) -> String {
        switch state {
        case .checking: return l10n.tr("v\(version) · checking…", "v\(version) · 检查中…")
        case .upToDate: return l10n.tr("v\(version) · up to date", "v\(version) · 已是最新")
        case .failed:   return l10n.tr("v\(version) · check failed", "v\(version) · 检查失败")
        default:        return "v\(version)"
        }
    }

    @ViewBuilder private func footer(_ p: Theme.Palette) -> some View {
        let envMode = Self.environmentDisplayMode(checking: health.checking, failed: health.failed, report: health.report)
        VStack(spacing: 0) {
            updateBanner(p)
            if envMode == .fullBanner {
                environmentBanner(p)
                Divider()
            }
            RestoreSection(store: store, l10n: l10n, onRestore: { onAction(.restore) })
            // Single compact bottom bar: left = New session + Local workspace (macwindow),
            // right = advisory health badge (when non-blocking) + remote/share + concise version + gear menu.
            HStack(spacing: 8) {
                Button { onAction(.newSession) } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "plus").font(.system(size: 12, weight: .semibold))
                        Text(l10n.tr("New", "新建会话")).font(Theme.Font.action)
                    }
                    .foregroundStyle(p.fg2)
                    .padding(.horizontal, 6).padding(.vertical, 3)
                }.buttonStyle(.plain)
                    .modifier(MenuHoverChrome(hoverFill: p.rowSelected))
                    .fixedSize()
                Button { onAction(.localWorkspace) } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "macwindow").font(.system(size: 12))
                        Text(localWorkspace.opening ? l10n.tr("Opening…", "打开中…") : l10n.tr("Workspace", "工作台"))
                            .font(Theme.Font.action)
                    }
                    .foregroundStyle(p.fg2)
                    .padding(.horizontal, 6).padding(.vertical, 3)
                }.buttonStyle(.plain)
                    .modifier(MenuHoverChrome(hoverFill: p.rowSelected))
                    .disabled(localWorkspace.opening)
                    .help(l10n.tr("Open local workspace in browser via 127.0.0.1 · no tunnel",
                                  "通过 127.0.0.1 在浏览器打开本机工作台 · 无需隧道"))
                    .fixedSize()
                Spacer(minLength: 6)
                if case let .compactBadge(advisories) = envMode {
                    Button { onAction(.environmentHealth) } label: {
                        HStack(spacing: 3) {
                            Image(systemName: "stethoscope").font(.system(size: 12))
                            Text("\(advisories)")
                                .font(.system(size: 10.5, weight: .semibold, design: .monospaced))
                                .monospacedDigit()
                        }
                        .foregroundStyle(p.fg2)
                        .padding(.horizontal, 5).padding(.vertical, 3)
                    }.buttonStyle(.plain)
                        .modifier(MenuHoverChrome(hoverFill: p.rowSelected))
                        .help(health.report?.summary(lang: l10n.lang) ?? l10n.tr("Environment check", "运行环境检查"))
                        .fixedSize()
                }
                if remote.isOn {
                    Button { onAction(.preferences) } label: {
                        HStack(spacing: 3) {
                            if remote.remoteClients > 0 {
                                Image(systemName: "iphone.radiowaves.left.and.right").font(.system(size: 12))
                                if remote.remoteClients > 1 {
                                    Text("\(remote.remoteClients)").font(Theme.Font.footer)
                                }
                            } else {
                                Image(systemName: "globe").font(.system(size: 12))
                                Text(l10n.tr("Remote", "远程")).font(Theme.Font.action)
                            }
                        }
                        .foregroundStyle(remote.remoteClients > 0 ? Theme.Status.idle : p.fg2)
                        .padding(.horizontal, 5).padding(.vertical, 3)
                    }.buttonStyle(.plain)
                        .modifier(MenuHoverChrome(hoverFill: p.rowSelected))
                        .help(remoteViewersHelp)
                        .fixedSize()
                }
                if share.isLive {
                    Button { onAction(.preferences) } label: {
                        Image(systemName: "keyboard").font(.system(size: 12)).foregroundStyle(p.fg2)
                            .frame(width: 22, height: 22)
                    }.buttonStyle(.plain)
                        .modifier(MenuHoverChrome(hoverFill: p.rowSelected))
                        .help(l10n.tr("Shared input is on: a guest can type into allowed panes",
                                      "分享输入已开：访客可向允许的 pane 输入"))
                        .fixedSize()
                }
                Button { updater.check() } label: {
                    Text(versionLabel)
                        .font(Theme.Font.footer).foregroundStyle(p.fg3)
                        .lineLimit(1).truncationMode(.tail)
                        .padding(.horizontal, 4).padding(.vertical, 3)
                }.buttonStyle(.plain)
                    .modifier(MenuHoverChrome(hoverFill: p.rowSelected))
                    .layoutPriority(-1)
                    .help(updater.lastError ?? l10n.tr("Check for updates", "检查更新"))
                Menu {
                    Button(l10n.tr("Open local workspace", "打开本机工作台")) { onAction(.localWorkspace) }
                    Button(l10n.tr("Environment check…", "运行环境检查…")) { onAction(.environmentHealth) }
                    Divider()
                    Button(l10n.tr("Settings…", "设置…")) { onAction(.preferences) }
                        .keyboardShortcut(",", modifiers: .command)
                    Button(l10n.tr("Add Server…", "添加服务器…")) { onAction(.addServer) }
                    Button(l10n.tr("Connect Devices to This Mac…", "让其他设备连接本机…")) { onAction(.pairPhone) }
                    Button(l10n.tr("Check for updates", "检查更新")) { updater.check() }
                    Divider()
                    Button(l10n.tr("Quit gtmux", "退出 gtmux")) { onAction(.quit) }
                        .keyboardShortcut("q", modifiers: .command)
                } label: {
                    Image(systemName: "gearshape").font(.system(size: 12)).foregroundStyle(p.fg2)
                        .frame(width: 22, height: 22)
                }
                .menuStyle(.borderlessButton).menuIndicator(.hidden)
                .modifier(MenuHoverChrome(hoverFill: p.rowSelected))
                .fixedSize()
            }
            .padding(.horizontal, 10).padding(.top, 7).padding(.bottom, 10)
        }
    }

    // A prominent, tappable "new version" banner above the footer actions — the
    // one-click path to install an update (same effect as `gtmux update`). Shows a
    // working state while updating; hidden when up to date.
    @ViewBuilder private func environmentBanner(_ p: Theme.Palette) -> some View {
        if health.checking || health.failed || (health.report?.findings ?? 0) > 0 {
            Button { onAction(.environmentHealth) } label: {
                HStack(spacing: 8) {
                    if health.checking { ProgressView().controlSize(.small) }
                    else { Image(systemName: "stethoscope").font(.system(size: 14)) }
                    Text(health.checking ? l10n.tr("Checking environment…", "正在检查运行环境…") : health.failed ? l10n.tr("Environment check incomplete", "运行环境检查未完成") : l10n.tr("Check complete · ", "检查已完成 · ") + (health.report?.attentionSummary(lang: l10n.lang) ?? ""))
                        .font(Theme.Font.action)
                    Spacer()
                    Image(systemName: "chevron.right").font(.system(size: 12, weight: .semibold))
                }.foregroundStyle(p.fg2).padding(.horizontal, 14).padding(.vertical, 9)
            }.buttonStyle(.plain)
        }
    }

    @ViewBuilder private func updateBanner(_ p: Theme.Palette) -> some View {
        switch updater.state {
        case .available(let v):
            Button { updater.install() } label: {
                HStack(spacing: 7) {
                    Image(systemName: "arrow.down.circle.fill").font(.system(size: 13))
                    Text(l10n.tr("New version \(v), click to update", "新版本 \(v)，点此更新"))
                        .font(.system(size: 11.5, weight: .semibold))
                    Spacer(minLength: 4)
                    Image(systemName: "chevron.right").font(.system(size: 12, weight: .semibold))
                }
                .foregroundStyle(.white)
                .padding(.horizontal, 12).padding(.vertical, 7)
                .frame(maxWidth: .infinity)
                .background(Theme.Status.working)
                .contentShape(Rectangle())
            }.buttonStyle(.plain)
                .help(l10n.tr("Update gtmux (CLI + app) to \(v)", "把 gtmux（CLI + app）更新到 \(v)"))
        case .updating:
            HStack(spacing: 7) {
                ProgressView().controlSize(.small)
                Text(l10n.tr("Updating gtmux… it will relaunch when done",
                             "正在更新 gtmux…完成后会自动重启"))
                    .font(.system(size: 11)).foregroundStyle(p.fg2)
            }
            .padding(.horizontal, 12).padding(.vertical, 7)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Theme.Status.working.opacity(0.12))
        case .updateFailed:
            // The install didn't go through (a network blip / SHA mismatch). Say so
            // and make the whole banner a one-tap retry, instead of a stuck spinner.
            Button { updater.install() } label: {
                HStack(spacing: 7) {
                    Image(systemName: "exclamationmark.triangle.fill").font(.system(size: 12))
                    VStack(alignment: .leading, spacing: 1) {
                        Text(updater.failureTitle + l10n.tr(", click to retry", "，点此重试"))
                            .font(.system(size: 11.5, weight: .semibold))
                        if let e = updater.lastError, !e.isEmpty {
                            Text(e).font(.system(size: 10)).foregroundStyle(.white.opacity(0.85))
                                .lineLimit(1).truncationMode(.tail)
                        }
                    }
                    Spacer(minLength: 4)
                    Image(systemName: "arrow.clockwise").font(.system(size: 12, weight: .semibold))
                }
                .foregroundStyle(.white)
                .padding(.horizontal, 12).padding(.vertical, 7)
                .frame(maxWidth: .infinity)
                .background(Theme.Status.waiting)
                .contentShape(Rectangle())
            }.buttonStyle(.plain)
                .help(l10n.tr("Retry updating gtmux (CLI + app)", "重试更新 gtmux（CLI + app）"))
        default:
            EmptyView()
        }
    }

    private var appVersion: String {
        Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "dev"
    }

    // The footer version line, suffixed with the check's transient result. The
    // `.available` case is intentionally NOT shown here — the prominent banner above
    // owns that state — so this stays "gtmux X · by ccy" until the user checks.
    private var versionLabel: String {
        Self.formatVersionLabel(version: appVersion, state: updater.state, l10n: l10n)
    }

    // Tooltip for the live-viewer indicator: enumerate WHO is connected (phone
    // names / browser platforms), falling back to the tunnel URL when nobody is.
    private var remoteViewersHelp: String {
        let list = remote.remoteClientList
        if list.isEmpty {
            return remote.remoteClients > 0
                ? l10n.tr("A device is viewing this Mac right now", "有设备正在查看本机")
                : (remote.url ?? "")
        }
        let header = l10n.tr("Viewing this Mac right now:", "正在查看本机：")
        let rows = list.map { c -> String in
            let icon = c.isPhone ? "📱" : "🌐"
            return "\(icon) \(c.title(l10n.tr))"
        }
        return ([header] + rows).joined(separator: "\n")
    }

    // MARK: keyboard

    private func move(_ delta: Int) {
        if remoteServers.isViewingRemote {
            let count = filteredRemoteAgents.count
            guard count > 0 else { return }
            selected = max(0, min(count - 1, selected + delta))
            return
        }
        guard !flat.isEmpty else { return }
        expanded = nil // arrowing away closes any open reply
        selected = max(0, min(flat.count - 1, selected + delta))
    }

    static func clampedSelection(_ selected: Int, rowCount: Int) -> Int {
        guard rowCount > 0 else { return 0 }
        return max(0, min(rowCount - 1, selected))
    }

    static func canExpandWaiting(
        searchActive: Bool,
        selected: Int,
        rows: [Agent],
        requirePaneID: Bool = false
    ) -> Bool {
        guard !searchActive, selected >= 0, selected < rows.count else { return false }
        let row = rows[selected]
        guard row.state == .waiting else { return false }
        if requirePaneID && row.paneID.isEmpty { return false }
        return true
    }

    static func clearAllReviewInk(for scheme: ColorScheme) -> Color {
        scheme == .dark ? Theme.Status.working : Color(hex: 0x0E7490)
    }

    @ViewBuilder static func reviewIndicatorView(for agent: Agent, l10n: L10n) -> some View {
        if agent.reviewSource == "manual" {
            Image(systemName: "bookmark.fill")
                .font(.system(size: 12))
                .foregroundStyle(Theme.Status.working)
                .help(l10n.tr("Marked for review", "已手动标为待回看"))
        } else {
            Circle()
                .fill(Theme.Status.working)
                .frame(width: 7, height: 7)
                .help(l10n.tr("Finished while away", "后台完成待回看"))
        }
    }

    /// Expand the selected row's in-place 1/2/3 reply — only for waiting (A1 /
    /// cardinal rule: working never offers a reply), and never while typing in search.
    private func expandSelectedWaiting() -> Bool {
        guard !searchActive else { return false }
        if remoteServers.isViewingRemote {
            let rows = filteredRemoteAgents
            guard Self.canExpandWaiting(searchActive: searchActive, selected: selected, rows: rows, requirePaneID: true) else {
                return false
            }
            expanded = rows[selected].paneID
            return true
        }
        guard Self.canExpandWaiting(searchActive: searchActive, selected: selected, rows: flat) else {
            return false
        }
        expanded = flat[selected].paneID
        return true
    }

    private func toggleExpand(_ agent: Agent) {
        expanded = (expanded == agent.paneID) ? nil : agent.paneID
    }
    private func jumpSelected() {
        if remoteServers.isViewingRemote {
            let rows = filteredRemoteAgents
            guard selected >= 0, selected < rows.count else { return }
            let pane = rows[selected].paneID
            remoteServers.openInWeb(paneID: pane.isEmpty ? nil : pane)
            onClose()
            return
        }
        guard selected >= 0, selected < flat.count else { return }
        jumpAndAutoClear(flat[selected])
    }

    private func jumpAndAutoClear(_ agent: Agent) {
        if !agent.paneID.isEmpty && agent.needsReview && agent.reviewSource == "auto" {
            ReviewFlagClient.send(pane: agent.paneID, action: .autoClear) { [store] in
                store.refresh()
            }
        }
        onJump(agent)
    }

    private func toggleReviewFlag(_ agent: Agent) {
        guard PaletteModel.isReviewableTmuxAgent(agent) else { return }
        let action: ReviewFlagClient.Action = agent.needsReview ? .clear : .mark
        ReviewFlagClient.send(pane: agent.paneID, action: action) { [store] in
            store.refresh()
        }
    }

    private func clearAllReviewFlags() {
        ReviewFlagClient.send(pane: nil, action: .clearAll) { [store] in
            store.refresh()
        }
    }
    /// Validate digit reply shortcuts so digits never hijack active search, modifier chords,
    /// or option numbers that were not loaded for the expanded waiting row.
    static func replyOptionNumber(
        characters: String,
        modifiersEmpty: Bool,
        searchActive: Bool,
        expandedPane: String?,
        loadedOptionNumbers: Set<Int>
    ) -> Int? {
        guard !searchActive, modifiersEmpty, expandedPane != nil,
              let n = Int(characters), (1...9).contains(n),
              loadedOptionNumbers.contains(n)
        else { return nil }
        return n
    }

    private func toggleSearch() {
        searchActive.toggle()
        if searchActive {
            expanded = nil
            expandedOptionNumbers = []
            DispatchQueue.main.async { searchFocused = true }
        } else {
            searchText = ""
            rootFocused = true
        }
    }
    private func onEscape() {
        if searchActive { searchActive = false; searchText = ""; rootFocused = true }
        else { onClose() }
    }
}

// MARK: - Section header

private struct SectionHeader: View {
    let status: Status
    /// True for the errored section — amber, and titled "errored", not "idle".
    var errored = false
    let count: Int
    let collapsed: Bool
    @ObservedObject var l10n: L10n
    var onClearAll: (() -> Void)? = nil
    var onToggle: () -> Void
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        let p = Theme.Palette.of(scheme)
        HStack(spacing: 6) {
            Button(action: onToggle) {
                HStack(spacing: 6) {
                    Text(title.uppercased()).font(Theme.Font.section).kerning(0.5)
                        .foregroundStyle(errored ? Theme.Status.errored
                                         : status == .waiting ? Theme.Status.waiting : p.fg3)
                    Text("\(count)").font(.system(size: 9, weight: .bold)).foregroundStyle(p.fg3)
                    Spacer()
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            if let onClearAll {
                let clearInk = MenuView.clearAllReviewInk(for: scheme)
                Button(action: onClearAll) {
                    Text(l10n.tr("Clear all", "全部已看"))
                        .font(.system(size: 10, weight: .medium))
                        .foregroundStyle(clearInk)
                        .padding(.horizontal, 6).padding(.vertical, 2)
                        .background(RoundedRectangle(cornerRadius: 4, style: .continuous)
                            .fill(clearInk.opacity(0.12)))
                }
                .buttonStyle(.plain)
                .help(l10n.tr("Clear all review flags", "清除全部待回看标记"))
            }
            Button(action: onToggle) {
                HStack(spacing: 4) {
                    Text(collapsed ? l10n.tr("Show", "展开") : l10n.tr("Hide", "收起"))
                        .font(Theme.Font.footer).foregroundStyle(p.fg3)
                    Image(systemName: "chevron.right")
                        .font(.system(size: 12, weight: .semibold)).foregroundStyle(p.fg3)
                        .rotationEffect(.degrees(collapsed ? 0 : 90))
                        .animation(.easeInOut(duration: 0.15), value: collapsed)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 12).padding(.top, 7).padding(.bottom, 2)
    }

    private var title: String {
        if errored { return l10n.tr("Errored", "出错") }
        switch status {
        case .waiting: return l10n.tr("Needs you", "需要你")
        case .working: return l10n.tr("Working", "运行中")
        case .idle:    return l10n.tr("Idle", "空闲")
        case .running: return l10n.tr("Idle", "空闲")
        }
    }
}

// MARK: - Native (non-tmux) category

/// Header for the sensed non-tmux sessions — visually quieter than the status
/// groups (these are informational, not actionable in place).
struct NativeHeader: View {
    let count: Int
    @ObservedObject var l10n: L10n
    var desktop = false
    let collapsed: Bool
    var onToggle: () -> Void
    @Environment(\.colorScheme) private var scheme
    var body: some View {
        let p = Theme.Palette.of(scheme)
        Button(action: onToggle) {
            HStack(spacing: 6) {
                Text(desktop ? l10n.tr("EXTERNAL SESSIONS", "外部会话") : l10n.tr("ELSEWHERE", "不在 tmux")).font(Theme.Font.section).kerning(0.5).foregroundStyle(p.fg3)
                Text("\(count)").font(.system(size: 9, weight: .bold)).foregroundStyle(p.fg3)
                Spacer()
                Text(collapsed ? l10n.tr("Show", "展开") : l10n.tr("Hide", "收起"))
                    .font(Theme.Font.footer).foregroundStyle(p.fg3)
                Image(systemName: "chevron.right").font(.system(size: 12, weight: .semibold)).foregroundStyle(p.fg3)
                    .rotationEffect(.degrees(collapsed ? 0 : 90))
                    .animation(.easeInOut(duration: 0.15), value: collapsed)
            }
            .padding(.horizontal, 12).padding(.top, 9).padding(.bottom, 2)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityValue(collapsed ? l10n.tr("Collapsed", "已收起") : l10n.tr("Expanded", "已展开"))
    }
}

/// A sensed non-tmux session: identity + state + idle time, and (when the core reports
/// it adoptable) an Adopt button that pulls it into tmux. Desktop rows open read-only
/// conversation history; follow settings remain a separate action. No native input.
private struct NativeRowView: View {
    let agent: Agent
    @ObservedObject var l10n: L10n
    var onAdopt: () -> Void
    var onFollow: () -> Void
    var onConversation: () -> Void
    @Environment(\.colorScheme) private var scheme
    @State private var hovering = false
    var body: some View {
        let p = Theme.Palette.of(scheme)
        let readable = agent.readableConversation && !agent.sessionID.isEmpty
        HStack(spacing: Theme.Size.gap) {
            AgentAvatar(agent: agent)
            VStack(alignment: .leading, spacing: 2) {
                Text(agent.primary.isEmpty ? agent.agent : agent.primary)
                    .font(Theme.Font.session).foregroundStyle(p.fg).lineLimit(1).truncationMode(.tail)
                    .help(agent.primary.isEmpty ? agent.agent : agent.primary)
                Text(nativeOriginLabel(agent, l10n: l10n)).font(Theme.Font.window).foregroundStyle(p.fg3).lineLimit(1).truncationMode(.tail)
            }
            Spacer(minLength: 6)
            Text(agent.relativeTimeLabel).font(Theme.Font.mono).foregroundStyle(p.fg3).monospacedDigit()
            if agent.isDesktop && agent.follow != nil {
                Button(action: onFollow) {
                    Image(systemName: "slider.horizontal.3").font(.system(size: 12)).foregroundStyle(p.fg2).frame(width: 24, height: 24)
                }.buttonStyle(.plain).disabled(agent.follow == nil)
                    .modifier(MenuHoverChrome(hoverFill: p.rowSelected))
                    .help(l10n.tr("Conversation follow settings", "会话跟进设置"))
            }
            if agent.adoptable && agent.agent.lowercased() != "codex" {
                Button(action: onAdopt) {
                    Text(l10n.tr("Move to tmux", "转入 tmux"))
                        .font(Theme.Font.footer).fontWeight(.semibold)
                        .foregroundStyle(Theme.Status.working)
                        .padding(.horizontal, 7).padding(.vertical, 3)
                        .background(RoundedRectangle(cornerRadius: 5).fill(Theme.Status.working.opacity(0.14)))
                        .contentShape(Rectangle())
                }.buttonStyle(.plain).help(l10n.tr("Resume this session in a new tmux session", "在新的 tmux session 里恢复此会话"))
            }
            if readable {
                Image(systemName: "chevron.right")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(hovering ? p.fg2 : p.fg3)
            }
        }
        .padding(.horizontal, 12).padding(.vertical, 6)
        .frame(minHeight: Theme.Size.rowHeight)
        .background(
            RoundedRectangle(cornerRadius: Theme.Size.radiusRow, style: .continuous)
                .fill(readable && hovering ? p.rowSelected : Color.clear)
                .padding(.horizontal, 4)
        )
        .opacity(agent.statusOnlyDesktop ? 0.88 : 0.96)
        .contentShape(Rectangle())
        .onHover { hovering = $0 }
        .onTapGesture { if readable { onConversation() } }
        .contextMenu {
            if readable {
                Button(l10n.tr("Read conversation", "查看对话"), action: onConversation)
                if agent.follow != nil { Button(l10n.tr("Follow settings…", "跟进设置…"), action: onFollow) }
            }
        }
    }
}

/// Header for the opt-in watched-pane section (tiered-pane-control) — a hairline
/// divider above it sets it apart from the agent sections, with a quiet "WATCHED"
/// label so a promoted plain pane never reads as an agent.
private struct WatchedHeader: View {
    let count: Int
    @ObservedObject var l10n: L10n
    @Environment(\.colorScheme) private var scheme
    var body: some View {
        let p = Theme.Palette.of(scheme)
        VStack(spacing: 0) {
            Divider().padding(.horizontal, 12).padding(.top, 6)
            HStack(spacing: 6) {
                Image(systemName: "eye").font(.system(size: 12)).foregroundStyle(p.fg3)
                Text(l10n.tr("WATCHED", "关注")).font(Theme.Font.section).kerning(0.5).foregroundStyle(p.fg3)
                Text("\(count)").font(.system(size: 9, weight: .bold)).foregroundStyle(p.fg3)
                Spacer()
                Text(l10n.tr("plain panes you pinned", "你钉住的普通 pane")).font(Theme.Font.footer).foregroundStyle(p.fg3)
            }
            .padding(.horizontal, 12).padding(.top, 8).padding(.bottom, 2)
        }
    }
}

/// A watched plain pane: an eye glyph (NOT an agent status), the pane's label +
/// loc, focus on tap, and an unwatch (×) affordance. Dimmed slightly so it reads as
/// secondary to the agent rows above it.
private struct WatchedRowView: View {
    let agent: Agent
    @ObservedObject var l10n: L10n
    var onFocus: () -> Void
    var onUnwatch: () -> Void
    @Environment(\.colorScheme) private var scheme
    @State private var hovering = false
    var body: some View {
        let p = Theme.Palette.of(scheme)
        HStack(spacing: Theme.Size.gap) {
            Image(systemName: "eye").font(.system(size: 12)).foregroundStyle(p.fg3)
                .frame(width: Theme.Size.avatar, height: Theme.Size.avatar)
            VStack(alignment: .leading, spacing: 2) {
                Text(agent.task.isEmpty ? agent.session : agent.task)
                    .font(Theme.Font.session).foregroundStyle(p.fg).lineLimit(1).truncationMode(.tail)
                Text(agent.loc).font(Theme.Font.window).foregroundStyle(p.fg3).lineLimit(1).truncationMode(.tail)
            }
            Spacer(minLength: 6)
            if hovering {
                Button(action: onUnwatch) {
                    Image(systemName: "xmark").font(.system(size: 12, weight: .semibold)).foregroundStyle(p.fg3)
                        .frame(width: 22, height: 22).contentShape(Rectangle())
                }.buttonStyle(.plain).help(l10n.tr("Stop watching this pane", "取消关注这个 pane"))
            }
        }
        .padding(.horizontal, 12).padding(.vertical, 6)
        .frame(minHeight: Theme.Size.rowHeight)
        .opacity(0.92)
        .contentShape(Rectangle())
        .onTapGesture { onFocus() }
        .onHover { hovering = $0 }
    }
}

// MARK: - Row

private struct AgentRowView: View {
    let agent: Agent
    let selected: Bool
    var expanded = false
    var canReply = false
    @ObservedObject var l10n: L10n
    var onReply: () -> Void = {}
    var onJump: () -> Void = {}
    var onScreenshot: () -> Void = {}
    var onLocalWorkspace: () -> Void = {}
    var onToggleReview: () -> Void = {}
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        let p = Theme.Palette.of(scheme)
        HStack(spacing: Theme.Size.gap) {
            AgentAvatar(agent: agent)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                    // line 1: the agent's own session name (bold).
                    Text(agent.primary).font(Theme.Font.session).foregroundStyle(p.fg)
                        .lineLimit(1).truncationMode(.tail).help(agent.primary)
                    if agent.needsReview {
                        reviewIndicator(p)
                    }
                    if agent.isNative { tag(l10n.tr("native", "原生"), p) }
                    // Modifiers on line 1 (mutually exclusive, errored wins): errored
                    // ⚠, background-running ⧗ (idle but bg work still in flight), latest.
                    if agent.errored { erroredPill(p) } else if agent.bg { bgPill(p) } else if agent.latest { latestPill(p) }
                    // Not a status — a fact about where it IS: no terminal window shows
                    // this session. Clicking still works (gtmux opens a tab), but a jump
                    // that appears to do nothing is what made this worth saying.
                    if agent.detached { detachedPill(p) }
                    Spacer(minLength: 0)
                }
                // line 2: the failure summary (amber) for an errored session, the
                // background-work label for a bg session, else where it lives (dim).
                if agent.errored, !agent.errorText.isEmpty {
                    // The id LEADS, then the failure. Line 2 normally carries `session ·
                    // %N`, and an error label used to replace the whole line — so the one
                    // row you most want to identify was the one row with no pane id on it.
                    // Leading also means it survives the truncation the error text causes.
                    HStack(spacing: 5) {
                        paneChip(p)
                        Text(agent.errorText)
                            .font(Theme.Font.window).foregroundStyle(Theme.Status.errored)
                            .lineLimit(1).truncationMode(.tail).help(agent.errorText)
                    }
                } else if agent.bg, !agent.bgText.isEmpty {
                    HStack(spacing: 5) {
                        paneChip(p)
                        Text(agent.bgText)
                            .font(Theme.Font.window).foregroundStyle(Theme.Status.errored)
                            .lineLimit(1).truncationMode(.tail).help(agent.bgText)
                    }
                } else {
                    Text(agent.secondary)
                        .font(Theme.Font.window).foregroundStyle(p.fg3).lineLimit(1).truncationMode(.tail)
                }
            }
            VStack(alignment: .trailing, spacing: 3) {
                Text(agent.relativeTimeLabel).font(Theme.Font.mono).foregroundStyle(p.fg3).monospacedDigit()
                // Waiting rows offer an in-place "Reply" affordance (A1); others
                // just show the jump chevron / ⏎.
                if canReply, selected {
                    Button(action: onReply) {
                        HStack(spacing: 3) {
                            Image(systemName: "arrowshape.turn.up.left.fill").font(.system(size: 12))
                            Image(systemName: expanded ? "chevron.down" : "chevron.right").font(.system(size: 12, weight: .semibold))
                        }
                        .foregroundStyle(Theme.Status.waiting)
                        .padding(.horizontal, 5).padding(.vertical, 2)
                        .background(RoundedRectangle(cornerRadius: 4).fill(Theme.Status.waiting.opacity(0.14)))
                        .contentShape(Rectangle())
                    }.buttonStyle(.plain).help(l10n.tr("Reply here", "就地回应"))
                } else {
                    Image(systemName: selected ? "return" : "chevron.right")
                        .font(.system(size: 12, weight: .semibold)).foregroundStyle(p.fg3)
                }
            }
        }
        .padding(.horizontal, 12).padding(.vertical, 6)
        .frame(minHeight: Theme.Size.rowHeight)
        .background(rowBackground(p))
        .contentShape(Rectangle())
        .contextMenu {
            Button(l10n.tr("Jump to Terminal", "跳到终端"), action: onJump)
            if !agent.paneID.isEmpty {
                Button(l10n.tr("Copy Pane ID (\(agent.paneID))", "复制窗格 ID（\(agent.paneID)）")) {
                    NSPasteboard.general.clearContents()
                    NSPasteboard.general.setString(agent.paneID, forType: .string)
                }
            }
            if !agent.primary.isEmpty {
                Button(l10n.tr("Copy Session Name", "复制会话名")) {
                    NSPasteboard.general.clearContents()
                    NSPasteboard.general.setString(agent.primary, forType: .string)
                }
            }
            if !agent.isNative && !agent.paneID.isEmpty {
                if PaletteModel.isReviewableTmuxAgent(agent) {
                    Divider()
                    Button(agent.needsReview
                           ? l10n.tr("Mark as read", "标为已看")
                           : l10n.tr("Mark as unread", "标为待回看"),
                           action: onToggleReview)
                }
                Divider()
                Button(l10n.tr("Screenshot to This Agent", "截图发给此会话"), action: onScreenshot)
                Button(l10n.tr("Open Local Workspace", "打开本机工作台"), action: onLocalWorkspace)
            }
        }
    }

    @ViewBuilder private func reviewIndicator(_ p: Theme.Palette) -> some View {
        MenuView.reviewIndicatorView(for: agent, l10n: l10n)
    }

    @ViewBuilder private func rowBackground(_ p: Theme.Palette) -> some View {
        ZStack {
            if agent.state == .waiting { p.waitingRowTint }
            if selected {
                p.rowSelected
            }
        }
        .clipShape(RoundedRectangle(cornerRadius: Theme.Size.radiusRow, style: .continuous))
        .padding(.horizontal, 4)
    }

    private func tag(_ text: String, _ p: Theme.Palette) -> some View {
        Text(text).font(.system(size: 8.5, weight: .medium)).foregroundStyle(p.fg3)
            .lineLimit(1).fixedSize()
            .padding(.horizontal, 4).padding(.vertical, 1)
            .background(RoundedRectangle(cornerRadius: 3).fill(scheme == .dark ? Color.white.opacity(0.08) : Color.black.opacity(0.06)))
    }

    private func erroredPill(_ p: Theme.Palette) -> some View {
        Text(l10n.tr("errored", "报错")).font(.system(size: 8.5, weight: .semibold))
            .lineLimit(1).fixedSize()
            .foregroundStyle(Theme.Status.errored)
            .padding(.horizontal, 4).padding(.vertical, 1)
            .background(RoundedRectangle(cornerRadius: 3).fill(Theme.Status.errored.opacity(0.16)))
    }

    // background-running modifier: an amber ⧗ pill telling the reader this session
    // still owns in-flight subagents or background commands rather than being done.
    private func bgPill(_ p: Theme.Palette) -> some View {
        let n = agent.bgCount > 1 ? "\(agent.bgCount) " : ""
        let allSubagents = !agent.bgItems.isEmpty && agent.bgItems.allSatisfy { $0.kind == "subagent" }
        let suffix = allSubagents
            ? l10n.tr(agent.bgCount > 1 ? "subagents running" : "subagent running", "子代理运行中")
            : l10n.tr("background running", "后台运行中")
        let tip = agent.bgItems.isEmpty
            ? agent.bgText
            : agent.bgItems.map { $0.detail.isEmpty ? $0.label : "\($0.label) · \($0.detail)" }.joined(separator: "\n")
        return Text("⧗ " + n + suffix)
            .font(.system(size: 8.5, weight: .semibold))
            .lineLimit(1).fixedSize()
            .foregroundStyle(Theme.Status.errored)
            .padding(.horizontal, 4).padding(.vertical, 1)
            .background(RoundedRectangle(cornerRadius: 3).fill(Theme.Status.errored.opacity(0.16)))
            .help(tip)
    }

    /// The pane id, in the dim mono the rest of the product uses for `%N`.
    private func paneChip(_ p: Theme.Palette) -> some View {
        Text(agent.paneID).font(Theme.Font.mono).foregroundStyle(p.fg3)
            .lineLimit(1).fixedSize()
    }

    /// No terminal client is attached to this session: nothing on screen is showing it.
    /// Neutral, not amber — it is not a failure, and this row sits among ordinary idle
    /// ones. Clicking opens a tab for it, which the tooltip says.
    private func detachedPill(_ p: Theme.Palette) -> some View {
        Text(l10n.tr("no window", "无窗口")).font(.system(size: 8.5, weight: .semibold))
            .lineLimit(1).fixedSize()
            .foregroundStyle(p.fg2)
            .padding(.horizontal, 4).padding(.vertical, 1)
            .background(RoundedRectangle(cornerRadius: 3).fill(p.fg.opacity(0.08)))
            .help(l10n.tr("No terminal window is showing this session; clicking opens one",
                          "没有终端窗口在显示这个会话，点击会为它打开一个"))
    }

    private func latestPill(_ p: Theme.Palette) -> some View {
        Text(l10n.tr("latest", "最近完成")).font(.system(size: 8.5, weight: .semibold))
            .lineLimit(1).fixedSize()
            .foregroundStyle(Theme.Status.idle)
            .padding(.horizontal, 4).padding(.vertical, 1)
            .background(RoundedRectangle(cornerRadius: 3).fill(Theme.Status.idle.opacity(0.14)))
    }
}

// MARK: - In-place reply (A1)

struct ReplyOption: Identifiable, Decodable {
    let n: Int
    let label: String
    var id: Int { n }
}

/// WaitingReplyView shows a waiting agent's own 1/2/3 choices as full-row buttons
/// (A1/A3 / mockup §09). Options come from the shared parser via `gtmux options
/// <pane>`; tapping one (or pressing its digit) sends it. Shared by the popover
/// (A1) and the command palette (A3). Falls back to "jump to reply" when nothing
/// parses.
struct WaitingReplyView: View {
    let agent: Agent
    @ObservedObject var l10n: L10n
    var remoteID: String? = nil
    var onSend: (Int) -> Void
    var onJump: () -> Void
    var showCollapseHint: Bool = true
    var onOptionsLoaded: ([ReplyOption]) -> Void = { _ in }
    @State private var options: [ReplyOption]? // nil = still loading
    @State private var optionsPaneID: String?
    @Environment(\.colorScheme) private var scheme

    private var activeOptions: [ReplyOption]? {
        optionsPaneID == agent.paneID ? options : nil
    }

    var body: some View {
        let p = Theme.Palette.of(scheme)
        VStack(alignment: .leading, spacing: 4) {
            if let opts = activeOptions, !opts.isEmpty {
                ForEach(opts) { o in
                    Button { onSend(o.n) } label: { optionLabel(o, p) }.buttonStyle(.plain)
                }
                Text(Self.hintText(l10n: l10n, showCollapseHint: showCollapseHint))
                    .font(.system(size: 9)).foregroundStyle(p.fg3).padding(.top, 1)
            } else if activeOptions == nil {
                HStack(spacing: 6) {
                    ProgressView().controlSize(.small)
                    Text(l10n.tr("Reading options…", "正在读取选项…")).font(.system(size: 11)).foregroundStyle(p.fg3)
                }.padding(.vertical, 3)
            } else {
                Button(action: onJump) {
                    Text(l10n.tr("Jump to reply →", "去终端回应 →"))
                        .font(.system(size: 12, weight: .medium)).foregroundStyle(Theme.Status.waiting)
                }.buttonStyle(.plain).padding(.vertical, 3)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.leading, 53).padding(.trailing, 16).padding(.bottom, 7)
        .onChange(of: agent.paneID) { _, _ in
            options = nil
            optionsPaneID = nil
        }
        .task(id: "\(remoteID ?? "local"):\(agent.paneID)") { await load() }
    }

    static func hintText(l10n: L10n, showCollapseHint: Bool) -> String {
        if showCollapseHint {
            return l10n.tr("1/2/3 send · ⏎ jump · ← close", "1/2/3 发送 · ⏎ 跳转 · ← 收起")
        }
        return l10n.tr("⌥1–9 send · ⏎ jump", "⌥1–9 发送 · ⏎ 跳转")
    }

    static func shouldApplyLoadedOptions(
        requestedPane: String,
        currentPane: String,
        requestedRemote: String?,
        currentRemote: String?,
        isCancelled: Bool
    ) -> Bool {
        !isCancelled && !requestedPane.isEmpty && requestedPane == currentPane && requestedRemote == currentRemote
    }

    private func optionLabel(_ o: ReplyOption, _ p: Theme.Palette) -> some View {
        HStack(spacing: 8) {
            Text("\(o.n)").font(.system(size: 12, weight: .bold)).foregroundStyle(Theme.Status.waiting)
                .frame(width: 22, height: 22)
                .background(RoundedRectangle(cornerRadius: 4).fill(Theme.Status.waiting.opacity(0.16)))
            Text(o.label).font(.system(size: 12)).foregroundStyle(p.fg)
                .lineLimit(2).multilineTextAlignment(.leading).fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 0)
        }
        .padding(.horizontal, 8).padding(.vertical, 6)
        .background(RoundedRectangle(cornerRadius: 6)
            .fill(scheme == .dark ? Color.white.opacity(0.06) : Color.black.opacity(0.04)))
        .contentShape(Rectangle())
    }

    private func load() async {
        let pane = agent.paneID
        let rid = remoteID
        if optionsPaneID != pane {
            options = nil
            optionsPaneID = nil
        }
        if let rid {
            let decoded = await RemoteServersStore.shared.fetchRemoteOptions(remoteID: rid, paneID: pane)
            guard Self.shouldApplyLoadedOptions(
                requestedPane: pane,
                currentPane: agent.paneID,
                requestedRemote: rid,
                currentRemote: remoteID,
                isCancelled: Task.isCancelled
            ) else { return }
            optionsPaneID = pane
            options = decoded
            onOptionsLoaded(decoded)
            return
        }
        let data = await Task.detached { GtmuxCLI.capturePoll(["options", pane], timeout: 5) ?? Data("[]".utf8) }.value
        guard Self.shouldApplyLoadedOptions(
            requestedPane: pane,
            currentPane: agent.paneID,
            requestedRemote: nil,
            currentRemote: remoteID,
            isCancelled: Task.isCancelled
        ) else { return }
        let decoded = (try? JSONDecoder().decode([ReplyOption].self, from: data)) ?? []
        optionsPaneID = pane
        options = decoded
        onOptionsLoaded(decoded)
    }
}

// MARK: - Vibrancy background

private struct VisualEffect: NSViewRepresentable {
    func makeNSView(context: Context) -> NSVisualEffectView {
        let v = NSVisualEffectView()
        v.material = .popover
        v.blendingMode = .behindWindow
        v.state = .active
        return v
    }
    func updateNSView(_ nsView: NSVisualEffectView, context: Context) {}
}

/// RootHeight is the whole panel's measured height — the number that actually has to fit
/// the screen, and the one the popover has to be told (PanelSize). It measures the panel
/// as laid out, so it covers the empty state and the no-matches line too, not just the
/// agent list.
private struct RootHeight: PreferenceKey {
    static var defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        value = max(value, nextValue())
    }
}

/// Subtle rounded hover background for plain toolbar and footer controls.
private struct MenuHoverChrome: ViewModifier {
    let hoverFill: Color
    var cornerRadius: CGFloat = 5
    @State private var hovering = false

    func body(content: Content) -> some View {
        content
            .background(
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .fill(hovering ? hoverFill : Color.clear)
            )
            .contentShape(Rectangle())
            .onHover { hovering = $0 }
    }
}
