import AppKit
import SwiftUI

/// Settings routes are stable across language changes and menu shortcuts.
enum PreferencesTab: String, CaseIterable, Identifiable {
    case general, machine, updates, notifications, remote, servers, devices, sharing, diagnostics

    var id: String { rawValue }
    private var labels: (en: String, zh: String, icon: String, keywords: String) {
        switch self {
        case .general: return ("General", "通用", "gearshape", "language launch at login startup hotkey keyboard shortcut screenshot command palette 语言 开机自启 热键 快捷键 截图 命令面板 integrations skill hooks uninstall 集成 技能 钩子 卸载")
        case .machine: return ("This Mac", "这台 Mac", "desktopcomputer", "server mode sleep awake lid menu bar shows dot count refresh interval 服务器模式 合盖 睡眠 菜单栏显示 圆点 数字 刷新间隔")
        case .updates: return ("Software update", "软件更新", "arrow.down.circle", "check version release what's new 检查更新 当前版本 更新内容")
        case .notifications: return ("Notifications", "通知", "bell", "alert sound test permission tab tmux waiting completion 通知 提醒 权限 测试 声音 标签页 等待 完成")
        case .remote: return ("Remote access", "远程访问", "network", "network local anywhere direct tunnel self hosted connected 网络 局域网 随处 直连 隧道 自建 已连接")
        case .servers: return ("Remote servers", "远程服务器", "server.rack", "add server host pairing link linux 添加服务器 主机 配对链接")
        case .devices: return ("Paired devices", "已配对设备", "iphone", "pair device rename revoke phone ipad 配对设备 手机 重命名 撤销")
        case .sharing: return ("Sharing", "分享", "square.and.arrow.up", "share links guest revoke collaborator input 分享链接 访客 撤销 协作输入")
        case .diagnostics: return ("Diagnostics", "诊断", "stethoscope", "debug logging logs export report folder config finder 调试 日志 导出 报告 文件夹 配置")
        }
    }

    func title(_ l10n: L10n) -> String { l10n.tr(labels.en, labels.zh) }
    var symbol: String { labels.icon }

    static func matches(_ query: String) -> [Self] {
        let terms = query.split(whereSeparator: { $0.isWhitespace })
        return allCases.filter { item in
            let (en, zh, _, keywords) = item.labels
            let text = [en, zh, keywords].joined(separator: " ")
            return terms.allSatisfy { text.localizedCaseInsensitiveContains(String($0)) }
        }
    }

    static func openingSize(_ screen: CGSize) -> CGSize {
        CGSize(width: min(860, max(720, screen.width - 64)),
               height: min(620, max(460, screen.height - 96)))
    }
}

struct SettingsNavigation: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var navigation: PreferencesRefresh
    @FocusState private var searching: Bool
    @State private var hovered: PreferencesTab?

    var body: some View {
        VStack(spacing: 8) {
            HStack(spacing: 8) {
                Image(systemName: "magnifyingglass").font(.system(size: 14)).foregroundStyle(.secondary)
                TextField(l10n.tr("Search settings", "搜索设置"), text: $navigation.query)
                    .textFieldStyle(.plain)
                    .focused($searching)
                    .onSubmit { if let tab = navigation.visible { navigation.select(tab) } }
                if !navigation.query.isEmpty {
                    Button { navigation.query = ""; searching = true } label: {
                        Image(systemName: "xmark.circle.fill").font(.system(size: 14))
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(l10n.tr("Clear search", "清除搜索"))
                }
            }
            .padding(8)
            .background(.quaternary.opacity(0.5), in: RoundedRectangle(cornerRadius: 8))
            .overlay(RoundedRectangle(cornerRadius: 8).stroke(searching ? Color.accentColor : Color.clear, lineWidth: 2))
            .padding(.horizontal, 12)
            .padding(.top, 16)
            ScrollViewReader { proxy in
                ScrollView {
                    VStack(spacing: 2) {
                        ForEach(PreferencesTab.matches(navigation.query)) { tab in
                            if navigation.query.isEmpty && (tab == .remote || tab == .diagnostics) {
                                Divider().padding(8)
                            }
                            let selected = navigation.visible == tab
                            Button {
                                navigation.select(tab)
                                searching = false
                            } label: {
                                HStack(spacing: 8) {
                                    Image(systemName: tab.symbol).font(.system(size: 16)).frame(width: 24)
                                        .foregroundStyle(selected ? Color.accentColor : .secondary)
                                    Text(tab.title(l10n)).fontWeight(selected ? .semibold : .regular)
                                        .multilineTextAlignment(.leading)
                                }
                                .padding(.horizontal, 8)
                                .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            .background(selected ? Color.accentColor.opacity(0.15) : Color.primary.opacity(hovered == tab ? 0.06 : 0),
                                        in: RoundedRectangle(cornerRadius: 8))
                            .onHover { inside in hovered = inside ? tab : nil }
                            .id(tab)
                            .accessibilityAddTraits(selected ? .isSelected : [])
                        }
                    }
                    .padding(.horizontal, 8)
                    .padding(.bottom, 12)
                }
                .onChange(of: navigation.query, initial: true) {
                    if let tab = navigation.visible { proxy.scrollTo(tab) }
                }
                .onChange(of: navigation.selectedTab) { proxy.scrollTo(navigation.selectedTab) }
            }
        }
        .frame(width: 208)
        .background(.bar)
        .background {
            Button("") { searching = true }.keyboardShortcut("f").opacity(0).accessibilityHidden(true)
        }
    }
}

/// Shared signal incremented whenever the Settings window opens or reopens so
/// PreferencesView always refreshes live data even though the NSWindow is reused.
final class PreferencesRefresh: ObservableObject {
    @Published var tick = 0
    @Published var addingServer = false
    @Published var selectedTab: PreferencesTab = .general
    @Published var query = ""

    var visible: PreferencesTab? {
        let matches = PreferencesTab.matches(query)
        return matches.contains(selectedTab) ? selectedTab : matches.first
    }

    func select(_ tab: PreferencesTab) {
        selectedTab = tab
        query = ""
    }
}

/// PreferencesController owns the Settings window (DESIGN §8).
final class PreferencesController {
    static let shared = PreferencesController()
    private var window: NSWindow?
    private let refreshSignal = PreferencesRefresh()
    var showSessions: (() -> Void)?

    func show(l10n: L10n, store: AgentStore, tab: PreferencesTab? = nil, addServer: Bool = false) {
        refreshSignal.query = ""
        if addServer { refreshSignal.select(.servers) }
        else if let tab { refreshSignal.select(tab) }
        if window == nil {
            let screen = NSScreen.main?.visibleFrame.size ?? CGSize(width: 1024, height: 768)
            let size = PreferencesTab.openingSize(screen)
            let w = NSWindow(
                contentRect: NSRect(origin: .zero, size: size),
                styleMask: [.titled, .closable, .resizable], backing: .buffered, defer: false)
            w.contentMinSize = NSSize(width: 720, height: 460)
            w.contentViewController = NSHostingController(
                rootView: PreferencesView(
                    l10n: l10n,
                    settings: AppSettings.shared,
                    refreshSignal: refreshSignal,
                    store: store))
            w.isReleasedWhenClosed = false
            w.setContentSize(size)
            if !w.setFrameUsingName("GtmuxSettingsSidebar") { w.center() }
            w.setFrameAutosaveName("GtmuxSettingsSidebar")
            window = w
        }
        updateTitle(l10n: l10n)
        refreshSignal.tick += 1
        DirectServerStore.shared.windowOpened(
            direct: RemoteAccess.shared.mode == .anywhere && RemoteAccess.shared.backend == .selfHosted,
            l10n: l10n)
        window?.makeKeyAndOrderFront(nil)
        if addServer { refreshSignal.addingServer = true }
        NSApp.activate(ignoringOtherApps: true)
    }

    func updateTitle(l10n: L10n) {
        window?.title = l10n.tr("gtmux Settings", "gtmux 设置")
    }
}

/// The sidebar owns navigation. Sheets and live state stay on the window.
struct PreferencesView: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var settings: AppSettings
    @ObservedObject private var notifications = NotificationManager.shared
    @ObservedObject var remote = RemoteAccess.shared
    @ObservedObject private var remoteServers = RemoteServersStore.shared
    @ObservedObject private var directServers = DirectServerStore.shared
    @ObservedObject var serverMode = ServerModeStore.shared
    @ObservedObject var refreshSignal = PreferencesRefresh()
    @Environment(\.colorScheme) private var scheme
    @State private var showServerModeConfirm = false
    @State private var showServerModeHelp = false
    // tab-alert lives in tmux, not in defaults — read once when the pane appears and
    // after every write, so the switch reflects what tmux actually has.
    @State private var tabAlertOn = false
    @State private var tabAlertBusy = false
    @State private var tabAlertError: String?
    @State private var copiedVersion = false
    @State private var copiedMintedLink = false
    @ObservedObject var ent = Entitlements.shared
    @ObservedObject var updater = Updater.shared
    @ObservedObject var share = ShareStore.shared
    @ObservedObject var store: AgentStore
    @ObservedObject var pairStore = PairStore.shared
    @ObservedObject var diag = DiagnosticsStore.shared
    @State private var showPaywall = false
    // Presents the shared DirectCodeSheet (same "Unlock Direct" flow as the pairing
    // window). backendRevert snaps the Standard/Direct picker back when an unlock is
    // canceled (the segmented control renders its tap optimistically).
    @State private var showDirectCode = false
    @State private var backendRevert = 0
    @State private var showPairSheet = false
    @State private var pendingServer: RemoteServerSummary?
    @State private var removeRemoteTarget: RemoteServerSummary?
    @State private var remoteRemoveError: String?
    @State private var showNewShareSheet = false
    @State private var renameDevice: PairedDevice?
    // The share link whose per-link scope editor is expanded ("" = none).
    @State private var expandedLink = ""
    // Collapse state for the share links list (default expanded; the header shows a count).
    @State private var linksExpanded = true
    // Revoke is destructive and immediate (a device/link stops working at once), so it
    // goes through a confirmation alert. One target covers both the share-link and the
    // paired-device buttons; nil = no alert.
    @State private var revokeTarget: RevokeTarget?
    // A pending "re-hand this link" — set once the CLI has re-fetched it, then presented
    // as the delivery sheet. nil = no sheet.
    @State private var deliverLink: DeliverLink?

    // The re-fetched link + its display name, carried into ShareLinkDeliverySheet.
    private struct DeliverLink: Identifiable {
        let id = UUID()
        /// The link's own id in the roster.
        let linkID: String
        let link: SharedLink
        let label: String
    }

    // What a pending revoke points at — carries the display name so the alert message
    // can say exactly what's about to be cut off.
    private enum RevokeTarget: Identifiable {
        case share(id: String, label: String)
        // `detail` is the row's own second line (OS version, address, last seen). Two
        // iPads are both called "iPad" — the name alone cannot say WHICH one is about to
        // stop working, and the roster no longer carries a frozen OS version to make the
        // names accidentally unique.
        case pair(id: String, name: String, detail: String)
        var id: String {
            switch self {
            case .share(let id, _): return "share:" + id
            case .pair(let id, _, _): return "pair:" + id
            }
        }
    }

    private var appVersion: String {
        Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "dev"
    }

    // prefLabel mirrors the mobile app's settings rows (SettingsRow's leading outline
    // icon in the secondary color, fixed-width so titles align) — one settings visual
    // language across the two surfaces. Neutral color only: per the design 铁律,
    // color is reserved for agent STATE, so chrome icons stay monochrome secondary.
    private func hotkeyRow(_ keys: String, _ what: String) -> some View {
        HStack(spacing: 8) {
            Text(keys).font(.system(size: 12, weight: .medium))
                .padding(.horizontal, 8).padding(.vertical, 3)
                .background(RoundedRectangle(cornerRadius: 6).stroke(.secondary.opacity(0.4)))
            Text(what).font(.system(size: 11)).foregroundStyle(.secondary)
        }
    }

    private func prefLabel(_ en: String, _ zh: String, symbol: String) -> some View {
        Label {
            Text(l10n.tr(en, zh))
        } icon: {
            Image(systemName: symbol)
                .font(.system(size: 13))
                .foregroundStyle(.secondary)
                .frame(width: 20)
        }
    }

    private var warningTextColor: Color {
        scheme == .dark ? Theme.Status.errored : Theme.Quota.amberTextLight
    }

    private func refreshAll() {
        remote.refresh()
        remoteServers.refreshList(probe: true)
        share.refresh()
        share.loadDetail()
        share.clearLastMintedLink()
        pairStore.lastError = nil
        pairStore.refresh()
        updater.autoCheck()
        serverMode.refresh()
        refreshTabAlert()
        diag.refreshStats()
        notifications.refreshAuthorization()
        settings.syncLaunchAtLogin()
    }

    private func preferences(for tab: PreferencesTab) -> some View {
        Form {
            switch tab {
            case .general:
                Section(l10n.tr("General", "通用")) {
                    Picker(selection: $l10n.mode) {
                        Text(l10n.tr("System", "跟随系统")).tag(LangMode.system)
                        Text("English").tag(LangMode.en)
                        Text("中文").tag(LangMode.zh)
                    } label: {
                        prefLabel("Language", "语言", symbol: "globe")
                    }
                    Toggle(isOn: $settings.launchAtLogin) {
                        prefLabel("Launch at login", "开机自启", symbol: "power")
                    }
                    if let err = settings.launchAtLoginError, !err.isEmpty {
                        Text(err)
                            .font(.system(size: 11))
                            .foregroundStyle(warningTextColor)
                            .fixedSize(horizontal: false, vertical: true)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    LabeledContent {
                        VStack(alignment: .leading, spacing: 6) {
                            hotkeyRow("⌥⌘G", l10n.tr("opens the command palette", "打开命令面板"))
                            hotkeyRow("⌥⌘4", l10n.tr("screenshot to an agent", "截图发给 agent"))
                        }
                    } label: {
                        prefLabel("Global hotkey", "全局热键", symbol: "command")
                    }
                }

                Section(l10n.tr("Agent integrations", "助手集成")) {
                    IntegrationSettings(l10n: l10n)
                }

            case .machine:
                // THIS MAC — what the machine itself does: does it stay awake, and what it
                // puts in the menu bar.
                Section(l10n.tr("This Mac", "这台 Mac")) {
                    serverModeRow
                    Divider()
                    Picker(selection: $settings.displayMode) {
                        Text(l10n.tr("Dot + count", "点 + 数字")).tag(DisplayMode.dotCount)
                        Text(l10n.tr("Dot only", "仅圆点")).tag(DisplayMode.dot)
                        Text(l10n.tr("Hide when idle", "空闲时隐藏")).tag(DisplayMode.hideWhenIdle)
                    } label: {
                        prefLabel("Menu bar shows", "菜单栏显示", symbol: "menubar.rectangle")
                    }
                    LabeledContent {
                        HStack {
                            Slider(value: $settings.refreshInterval, in: 0.5...5.0, step: 0.5).frame(width: 170)
                            Text(String(format: "%.1fs", settings.refreshInterval))
                                .font(.system(size: 11, design: .monospaced)).foregroundStyle(.secondary)
                        }
                    } label: {
                        prefLabel("Refresh", "刷新间隔", symbol: "arrow.clockwise")
                    }
                }

            case .updates:
                Section(l10n.tr("Software update", "软件更新")) {
                    updateRow
                    Button { WhatsNewController.shared.show(l10n: l10n) } label: {
                        prefLabel("What's new…", "更新内容…", symbol: "text.alignleft")
                    }.buttonStyle(.link)
                }

            case .remote:
                // THE DOOR — is this Mac reachable, and how (mode + tunnel backend).
                Section(l10n.tr("Remote access", "远程访问")) {
                    RemoteAccessControls(l10n: l10n, mode: remote.mode, busy: remote.busy,
                                         modeSelection: remoteModeBinding,
                                         backendSelection: backendBinding,
                                         backendRevert: backendRevert, controlWidth: nil,
                                         currentAddress: remote.mode == .anywhere ? remote.url : nil)
                    if remote.mode == .anywhere && remote.backend == .selfHosted {
                        DirectServerChoice(store: directServers, l10n: l10n, controlWidth: nil)
                    }
                    if let e = remote.lastError, !e.isEmpty {
                        Text(e)
                            .font(.system(size: 11))
                            .foregroundStyle(warningTextColor)
                            .fixedSize(horizontal: false, vertical: true)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .textSelection(.enabled)
                    }
                    connectedDevices
                }

            case .devices:
                // YOUR DEVICES (PAIR) — your own phone / browser / terminal, full control.
                Section(l10n.tr("Paired devices", "已配对设备")) {
                    pairSection
                }

            case .servers:
                // REMOTE HOSTS — other Macs or Linux machines paired via local serve.
                Section(l10n.tr("Remote servers", "远程服务器")) {
                    remoteHostsSection
                }

            case .sharing:
                // SHARE — collaborators, least privilege, per-link scope.
                Section(l10n.tr("Sharing", "分享")) {
                    if share.grantsStale {
                        Text(l10n.tr("tmux restarted, so these grants no longer apply and links are being refused. Re-pick the panes to restore them.",
                                     "tmux 重启过，这些授权已失效，链接目前一律被拒。重新勾选一次即可恢复。"))
                            .font(.system(size: 11)).foregroundStyle(Theme.Status.waiting)
                            .fixedSize(horizontal: false, vertical: true)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    Toggle(isOn: shareEnabledBinding) {
                        prefLabel("Collaborator input",
                                  "协作输入", symbol: "keyboard")
                    }.disabled(share.busy)
                    Text(shareSubtitle)
                        .font(.system(size: 11)).foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    shareGuestLinks
                }

            case .notifications:
                NotificationPreferences(
                    l10n: l10n, enabled: $settings.notifications,
                    authorization: notifications.authorization, testState: notifications.testState,
                    tabAlert: Binding(get: { tabAlertOn }, set: { setTabAlert($0) }),
                    tabAlertBusy: tabAlertBusy,
                    sendTest: { notifications.sendTest() },
                    openSystemSettings: { notifications.openSystemSettings() })
                if let err = tabAlertError, !err.isEmpty {
                    Section {
                        Text(err)
                            .font(.system(size: 11))
                            .foregroundStyle(warningTextColor)
                            .fixedSize(horizontal: false, vertical: true)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                }

            case .diagnostics:
                // DIAGNOSTICS — see what gtmux recorded, export a report, toggle debug logging,
                // or open the config/logs directories directly in Finder.
                Section(l10n.tr("Diagnostics", "诊断")) {
                    diagnosticsRows
                }
            }
        }
        .formStyle(.grouped)
    }

    var body: some View {
        HStack(spacing: 0) {
            SettingsNavigation(l10n: l10n, navigation: refreshSignal)
            Divider()
            if let tab = refreshSignal.visible {
                preferences(for: tab)
                    .id(tab)
                    .frame(maxWidth: 760)
                    .frame(maxWidth: .infinity)
            } else {
                ContentUnavailableView {
                    Label(l10n.tr("No matching settings", "找不到相关设置"), systemImage: "magnifyingglass")
                } actions: {
                    Button(l10n.tr("Show all settings", "显示全部设置")) { refreshSignal.query = "" }
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .sheet(isPresented: $showServerModeConfirm) {
            ServerModeConfirmView(
                l10n: l10n,
                unverifiedOS: serverMode.status?.platform.verified == false
                    ? (serverMode.status?.platform.osVersion ?? "?") : nil,
                onConfirm: {
                    showServerModeConfirm = false
                    serverMode.turnOn { ok, err in
                        if !ok { reportServerModeFailure(err) }
                    }
                },
                onCancel: { showServerModeConfirm = false })
        }
        .frame(minWidth: 720, minHeight: 460)
        .onAppear { refreshAll() }
        .onChange(of: refreshSignal.tick) { refreshAll() }
        .onChange(of: l10n.mode) { PreferencesController.shared.updateTitle(l10n: l10n) }
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in
            notifications.refreshAuthorization()
            settings.syncLaunchAtLogin()
        }
        .sheet(isPresented: $showPairSheet) {
            PairDeviceSheet(l10n: l10n) { showPairSheet = false; pairStore.refresh() }
        }
        .sheet(isPresented: $refreshSignal.addingServer, onDismiss: {
            if let server = pendingServer {
                pendingServer = nil
                remoteServers.select(server.id)
                PreferencesController.shared.showSessions?()
            }
        }) {
            AddRemoteHostSheet(l10n: l10n, store: remoteServers) { server in
                pendingServer = server
                refreshSignal.addingServer = false
            }
        }
        .sheet(isPresented: $showNewShareSheet) {
            NewShareSheet(l10n: l10n, share: share, store: store) { showNewShareSheet = false }
        }
        .sheet(item: $renameDevice) { device in
            DeviceNameSheet(device: device, l10n: l10n, store: pairStore) { renameDevice = nil }
        }
        .sheet(item: $deliverLink) { d in
            ShareLinkDeliverySheet(l10n: l10n, id: d.linkID, label: d.label, link: d.link) { deliverLink = nil }
        }
        .sheet(isPresented: $showPaywall) {
            PaywallView(l10n: l10n,
                        onUnlock: { ent.unlockFree(); showPaywall = false; confirmAnywhere() },
                        onClose: { showPaywall = false })
        }
        .sheet(isPresented: $showDirectCode) {
            DirectCodeSheet(l10n: l10n, remote: remote, isPresented: $showDirectCode)
        }
        .alert(
            l10n.tr("Revoke access?", "撤销访问？"),
            isPresented: Binding(get: { revokeTarget != nil },
                                 set: { if !$0 { revokeTarget = nil } }),
            presenting: revokeTarget
        ) { target in
            Button(l10n.tr("Revoke", "撤销"), role: .destructive) {
                switch target {
                case .share(let id, _): share.revoke(id)
                case .pair(let id, _, _): pairStore.revoke(id)
                }
            }
            Button(l10n.tr("Cancel", "取消"), role: .cancel) {}
        } message: { target in
            switch target {
            case .share(_, let label):
                Text(l10n.tr("“\(label)” stops working immediately. Anyone holding this link loses access.",
                             "“\(label)”将立即失效。持有该链接的人会失去访问权限。"))
            case .pair(_, let name, let detail):
                // The detail line is the sentence's subject, not decoration: it is the
                // only thing that separates this iPad from another one.
                Text(l10n.tr("“\(name)” · \(detail)\n\nIt stops working immediately and must be paired again to reconnect.",
                             "“\(name)” · \(detail)\n\n它将立即失效，需重新配对才能再次连接。"))
            }
        }
        .alert(
            l10n.tr("Remove remote host?", "移除远端主机？"),
            isPresented: Binding(get: { removeRemoteTarget != nil },
                                 set: { if !$0 { removeRemoteTarget = nil } }),
            presenting: removeRemoteTarget
        ) { target in
            Button(l10n.tr("Remove", "移除"), role: .destructive) {
                remoteRemoveError = nil
                Task {
                    let res = await remoteServers.removeRemote(id: target.id)
                    if case .failure(let err) = res {
                        await MainActor.run {
                            remoteRemoveError = err.localizedMessage(l10n)
                        }
                    }
                }
            }
            Button(l10n.tr("Cancel", "取消"), role: .cancel) {}
        } message: { target in
            Text(l10n.tr("“\(target.name)” will be removed from this Mac's remote hosts list. You can pair it again later.",
                         "“\(target.name)”将从此 Mac 的远端主机列表中移除，之后可随时重新配对。"))
        }
    }

    @ViewBuilder private var remoteHostsSection: some View {
        if remoteServers.remotes.isEmpty {
            Text(l10n.tr("Connect other Mac or Linux servers running gtmux to monitor and switch between them from the menu bar.",
                         "连接其他运行 gtmux 的 Mac 或 Linux 服务器，即可在菜单栏统一查看和切换。"))
                .font(.system(size: 11))
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
        } else {
            ForEach(remoteServers.remotes) { host in
                let displayHost = host.url
                    .replacingOccurrences(of: "https://", with: "")
                    .replacingOccurrences(of: "http://", with: "")
                HStack(spacing: 8) {
                    Circle()
                        .fill(host.online == true ? Theme.Status.idle : Color.secondary.opacity(0.45))
                        .frame(width: 8, height: 8)
                    VStack(alignment: .leading, spacing: 1) {
                        Text(host.name)
                            .font(.system(size: 12, weight: .medium))
                            .lineLimit(1)
                        Text(displayHost)
                            .font(.system(size: 11))
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    }
                    Spacer(minLength: 8)
                    Button {
                        removeRemoteTarget = host
                    } label: {
                        Image(systemName: "trash")
                            .font(.system(size: 12))
                            .foregroundStyle(.secondary)
                    }
                    .buttonStyle(.borderless)
                    .help(l10n.tr("Remove remote host", "移除远端主机"))
                }
            }
        }
        if let err = remoteRemoveError, !err.isEmpty {
            Text(err)
                .font(.system(size: 11))
                .foregroundStyle(warningTextColor)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
        HStack {
            Button {
                remoteRemoveError = nil
                refreshSignal.addingServer = true
            } label: {
                Label(l10n.tr("Add Server…", "添加服务器…"), systemImage: "plus.circle")
                    .font(.system(size: 12))
            }
            Spacer(minLength: 0)
        }
    }

    // WHO is connected right now — paired phones by name, browsers as anonymous
    // "Safari · macOS" rows. Hidden entirely when nobody's viewing, so the section
    // stays quiet at rest (matches the "idle 静" ethos). A phone icon vs a globe
    // reuses the phone/browser distinction from the popover indicator.
    @ViewBuilder private var connectedDevices: some View {
        let list = remote.remoteClientList
        if !list.isEmpty {
            Divider()
            VStack(alignment: .leading, spacing: 6) {
                Text(l10n.tr("Connected now", "当前已连接"))
                    .font(.system(size: 11, weight: .medium)).foregroundStyle(.secondary)
                ForEach(list) { c in
                    HStack(spacing: 8) {
                        Image(systemName: c.isPhone ? "iphone" : "globe")
                            .font(.system(size: 12)).foregroundStyle(Theme.Status.idle)
                            .frame(width: 16)
                        Text(c.title(l10n.tr)).font(.system(size: 12))
                        let sub = c.subtitle(l10n.tr)
                        if !sub.isEmpty {
                            Text(sub).font(.system(size: 11)).foregroundStyle(.secondary)
                        }
                        Spacer(minLength: 0)
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    // ONE row does the whole job (mirrors macOS System Settings › Software Update):
    // the version + a status word live on the same line, and re-checking is a
    // borderless ⟳ — no separate "Check for updates" button on its own line. Only a
    // genuinely actionable state (an update is ready to install, or it failed) earns
    // its own emphasized row with a prominent button.
    private var serverModeHelp: String {
        l10n.tr(
            "Keep working with the lid closed. On battery, sleep resumes at 20%. This does not enable remote access.",
            "合盖后任务继续运行。用电池时，电量降至 20% 自动恢复睡眠。此模式不会开启远程访问。")
    }

    @ViewBuilder private var serverModeRow: some View {
        let st = serverMode.status
        let on = st?.isOn ?? false
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                Image(systemName: "laptopcomputer")
                    .font(.system(size: 13))
                    .foregroundStyle(on ? (st?.needsAttention == true
                                           ? Theme.Status.waiting : Theme.Status.idle)
                                        : Color.secondary)
                    .frame(width: 20)
                VStack(alignment: .leading, spacing: 1) {
                    // The row names the setting and then says which way it is, so the
                    // section heading does not have to carry the name for it. What it
                    // IS stays a tooltip: one sentence, and only for whoever needs it.
                    HStack(spacing: 4) {
                        Text(l10n.tr("Server mode", "服务器模式")).font(.system(size: 12))
                        // A mark that looks clickable has to BE clickable: hovering is
                        // still enough, but a click opens the same sentence in a popover.
                        Button { showServerModeHelp.toggle() } label: {
                            Image(systemName: "questionmark.circle")
                                .font(.system(size: 12))
                                .foregroundStyle(.tertiary)
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .help(serverModeHelp)
                        .popover(isPresented: $showServerModeHelp, arrowEdge: .bottom) {
                            Text(serverModeHelp)
                                .font(.system(size: 11))
                                .fixedSize(horizontal: false, vertical: true)
                                .frame(width: 250, alignment: .leading)
                                .padding(12)
                        }
                    }
                    Text(on ? l10n.tr("On - this Mac can keep working with the lid closed",
                                      "已开启 · 合盖后继续运行")
                            : st?.isUnknown == true
                            ? l10n.tr("Unknown - this Mac's sleep setting can't be read right now",
                                      "状态未知 · 无法读取睡眠设置")
                            : l10n.tr("Off - this Mac sleeps when the lid closes",
                                      "已关闭 · 合盖后正常睡眠"))
                        .font(.system(size: 11)).foregroundStyle(.secondary)
                    if let sub = serverModeDetail(st) {
                        Text(sub).font(.system(size: 11)).foregroundStyle(.secondary)
                    }
                }
                Spacer()
                if serverMode.busy {
                    ProgressView().controlSize(.small)
                } else if st?.mayBeOn == true {
                    Button(l10n.tr("Turn off", "关闭")) {
                        serverMode.turnOff {}
                    }
                } else {
                    // Enabling is the only action that needs a password, so it is the
                    // only one that gets an explainer first (DESIGN §17): the limits
                    // are stated BEFORE the system dialog, never after.
                    Button(l10n.tr("Turn on…", "开启…")) { confirmServerModeOn() }
                        .disabled(st?.platform.ok == false)
                }
            }
            if let p = st?.platform, !p.ok || !p.verified {
                Text(serverModePlatformNote(p))
                    .font(.system(size: 10))
                    .foregroundStyle(p.ok ? .secondary : Color(Theme.Status.waitingNS))
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    // DIAGNOSTICS. Three rows, in the order a problem is actually worked: see what
    // gtmux recorded, hand it to someone, and (only while chasing something) record
    // more of it. Every one of them is a CLI call — `gtmux logs`, `gtmux doctor
    // --bundle`, `gtmux config debug` — so what the window shows and what a terminal
    // shows are the same store read the same way.
    @ViewBuilder private var diagnosticsRows: some View {
        HStack(spacing: 8) {
            Image(systemName: "stethoscope")
                .font(.system(size: 13))
                .foregroundStyle(.secondary)
                .frame(width: 20)
            VStack(alignment: .leading, spacing: 1) {
                Text(l10n.tr("Environment check", "运行环境检查")).font(.system(size: 12))
                Text(l10n.tr("Review setup and repair guidance.", "检查本机配置，查看修复方案。"))
                    .font(.system(size: 11)).foregroundStyle(.secondary)
            }
            Spacer()
            Button(l10n.tr("Open", "打开")) { EnvironmentHealthController.shared.show(l10n: l10n) }
        }
        let st = diag.stats
        HStack(spacing: 8) {
            Image(systemName: "doc.text.magnifyingglass")
                .font(.system(size: 13))
                .foregroundStyle(st.problems > 0 ? Theme.Status.errored : Color.secondary)
                .frame(width: 20)
            VStack(alignment: .leading, spacing: 1) {
                Text(l10n.tr("Activity logs", "运行日志")).font(.system(size: 12))
                Text(recordedSubtitle(st)).font(.system(size: 11)).foregroundStyle(.secondary)
            }
            Spacer()
            Button(l10n.tr("Open", "打开")) { DiagnosticsController.shared.show(l10n: l10n) }
        }

        HStack(spacing: 8) {
            Image(systemName: "shippingbox")
                .font(.system(size: 13)).foregroundStyle(.secondary).frame(width: 20)
            VStack(alignment: .leading, spacing: 1) {
                Text(l10n.tr("Diagnostic report", "诊断报告")).font(.system(size: 12))
                Text(l10n.tr("Export logs, status and version details locally. Recognized credentials are redacted; nothing is uploaded automatically.",
                             "导出日志、状态和版本信息到本机。已识别的访问凭证会脱敏，不会自动上传。"))
                    .font(.system(size: 11)).foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Spacer()
            if diag.packing {
                ProgressView().controlSize(.small)
            } else {
                Button(l10n.tr("Export…", "导出…")) { diag.pack() }
            }
        }
        if let path = diag.packed {
            // Where it went, and one click to it: a file on the Desktop nobody names is
            // a file nobody finds.
            HStack(spacing: 8) {
                Image(systemName: "checkmark.circle").foregroundStyle(Theme.Status.idle)
                Text(l10n.tr("Saved to the Desktop as \((path as NSString).lastPathComponent)",
                             "已存到桌面：\((path as NSString).lastPathComponent)"))
                    .font(.system(size: 11)).foregroundStyle(.secondary)
                Spacer()
                Button(l10n.tr("Show", "显示")) {
                    NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: path)])
                }
                .buttonStyle(.link).font(.system(size: 11))
            }
        }
        if let e = diag.packError {
            Text(e).font(.system(size: 11)).foregroundStyle(warningTextColor)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
                .textSelection(.enabled)
        }

        PreferenceToggleRow(
            title: l10n.tr("Debug logging", "调试日志"),
            detail: l10n.tr("Record detailed logs for troubleshooting. Disable after diagnosis.",
                           "记录详细日志用于故障排查，排查完成后可关闭。"),
            symbol: "waveform",
            isOn: Binding(get: { diag.debugOn }, set: { diag.setDebug($0) }))

        HStack(spacing: 8) {
            Image(systemName: "folder")
                .font(.system(size: 13))
                .foregroundStyle(.secondary)
                .frame(width: 20)
            VStack(alignment: .leading, spacing: 1) {
                Text(l10n.tr("Data folders", "数据目录")).font(.system(size: 12))
                Text(l10n.tr("Open local configuration or log storage in Finder.",
                             "在访达中打开本机配置或日志目录。"))
                    .font(.system(size: 11)).foregroundStyle(.secondary)
            }
            Spacer()
            HStack(spacing: 6) {
                Button(l10n.tr("Config", "配置")) {
                    NSWorkspace.shared.selectFile(nil, inFileViewerRootedAtPath: Paths.configDir)
                }
                .controlSize(.small)
                Button(l10n.tr("Logs", "日志")) {
                    NSWorkspace.shared.selectFile(nil, inFileViewerRootedAtPath: Paths.logsDir)
                }
                .controlSize(.small)
            }
        }
    }

    // What the record row says about itself. Problems lead when there are any: the
    // reason someone is reading this row is that they suspect one.
    private func recordedSubtitle(_ st: LogStats) -> String {
        if st.files == 0 {
            return l10n.tr("No logs recorded", "暂无日志")
        }
        let size = ByteCountFormatter.string(fromByteCount: st.bytes, countStyle: .file)
        let kept = l10n.tr("\(size), kept \(st.retainDays) day\(st.retainDays == 1 ? "" : "s")", "\(size)，保留 \(st.retainDays) 天")
        if st.problems == 0 { return kept }
        let trouble = st.errors > 0
            ? l10n.tr("\(st.problems) problem\(st.problems == 1 ? "" : "s") today", "今天 \(st.problems) 个问题")
            : l10n.tr("\(st.warnings) warning\(st.warnings == 1 ? "" : "s") today", "今天 \(st.warnings) 条警告")
        return kept + " · " + trouble
    }

    private func serverModeDetail(_ st: ServerModeStatus?) -> String? {
        guard let st, st.mayBeOn else { return nil }
        var parts: [String] = []
        if st.isOn, let since = st.since {
            let m = max(0, Int(Date().timeIntervalSince1970) - since) / 60
            parts.append(l10n.tr("on for \(m < 60 ? "\(m)m" : "\(m/60)h\(m%60)m")",
                                 "已开启 \(m < 60 ? "\(m)分钟" : "\(m/60)小时\(m%60)分")"))
        }
        if st.power == "battery", let pct = st.batteryPct {
            parts.append(l10n.tr("battery \(pct)% · sleep returns at 20%",
                                 "电池 \(pct)% · 到 20% 自动恢复睡眠"))
        }
        if let r = st.attentionReason { parts.append("⚠ " + r) }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }

    private func serverModePlatformNote(_ p: ServerModeStatus.Platform) -> String {
        if !p.ok {
            return l10n.tr("This Mac can’t verify the sleep setting. Server mode is unavailable.",
                           "无法确认这台 Mac 的睡眠设置，服务器模式不可用。")
        }
        return l10n.tr("Server mode hasn’t been tested on macOS \(p.osVersion ?? "?").",
                       "尚未在 macOS \(p.osVersion ?? "?") 上验证服务器模式。")
    }

    /// Presenting the explainer. The dialog itself is ServerModeConfirmView — a sheet
    /// rather than a widened NSAlert, which centres its title once it gets wide and
    /// ends up mixing alignments.
    private func confirmServerModeOn() { showServerModeConfirm = true }

    /// Failures stay an NSAlert: a short message in a narrow alert is exactly what
    /// that control is for, and it is the one shape macOS lays out well by default.
    private func reportServerModeFailure(_ err: String) {
        let f = NSAlert()
        f.alertStyle = .warning
        f.messageText = l10n.tr("Server mode could not be turned on", "服务器模式未能开启")
        f.informativeText = err.isEmpty ? l10n.tr("No changes were applied.", "未应用任何更改。") : err
        f.runModal()
    }

    @ViewBuilder private var updateRow: some View {
        switch updater.state {
        case .available(let v):
            HStack(spacing: 8) {
                Image(systemName: "arrow.down.circle.fill").foregroundStyle(Theme.Status.working)
                VStack(alignment: .leading, spacing: 1) {
                    Text(l10n.tr("Update available", "有可用更新")).font(.system(size: 12))
                    Text("\(appVersion) → \(v)")
                        .font(.system(size: 10, design: .monospaced)).foregroundStyle(.tertiary)
                }
                Spacer()
                Button(l10n.tr("Update now", "立即更新")) { updater.install() }
                    .buttonStyle(.borderedProminent)
            }
        case .updating:
            HStack(spacing: 8) {
                ProgressView().controlSize(.small)
                Text(l10n.tr("Updating… the app will relaunch when done", "正在更新…完成后会自动重启"))
                    .font(.system(size: 12)).foregroundStyle(.secondary)
            }
        case .updateFailed:
            HStack(spacing: 8) {
                Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(Theme.Status.waiting)
                VStack(alignment: .leading, spacing: 1) {
                    Text(updater.failureTitle).font(.system(size: 12))
                    if let e = updater.lastError, !e.isEmpty {
                        Text(e).font(.system(size: 11)).foregroundStyle(.secondary)
                            .lineLimit(1).truncationMode(.tail)
                    }
                }
                Spacer()
                Button(l10n.tr("Retry", "重试")) { updater.install() }
                    .buttonStyle(.borderedProminent)
            }
        default:
            // Idle / checking / up-to-date → collapse into the version row.
            LabeledContent {
                HStack(spacing: 8) {
                    Button {
                        NSPasteboard.general.clearContents()
                        NSPasteboard.general.setString(appVersion, forType: .string)
                        copiedVersion = true
                        DispatchQueue.main.asyncAfter(deadline: .now() + 2) { copiedVersion = false }
                    } label: {
                        HStack(spacing: 4) {
                            Text(appVersion).font(.system(size: 12, design: .monospaced)).foregroundStyle(.secondary)
                            if copiedVersion {
                                Text(l10n.tr("Copied", "已复制"))
                                    .font(.system(size: 10, weight: .medium))
                                    .foregroundStyle(Theme.Status.idle)
                            }
                        }
                    }
                    .buttonStyle(.plain)
                    .help(l10n.tr("Click to copy version", "点击复制版本号"))
                    if let s = checkStatusText {
                        Text("·").foregroundStyle(.tertiary)
                        Text(s).font(.system(size: 11)).foregroundStyle(.tertiary)
                            .help(updater.lastError ?? s)
                    }
                    if isChecking {
                        ProgressView().controlSize(.small)
                    } else {
                        Button { updater.check() } label: {
                            Image(systemName: "arrow.clockwise")
                        }
                        .buttonStyle(.borderless)
                        .help(l10n.tr("Check for updates", "检查更新"))
                    }
                }
            } label: {
                prefLabel("Current version", "当前版本", symbol: "info.circle")
            }
        }
    }

    private var isChecking: Bool { if case .checking = updater.state { return true }; return false }
    private var checkStatusText: String? {
        switch updater.state {
        case .upToDate: return l10n.tr("Up to date", "已是最新")
        case .failed: return l10n.tr("Check failed, try again", "检查失败，请重试")
        default: return nil
        }
    }

    private var remoteModeBinding: Binding<RemoteMode> {
        Binding(
            get: { remote.mode },
            set: { m in
                switch m {
                case .off: remote.turnOff()
                case .lan: remote.enableLan()
                case .anywhere: ent.isPro ? confirmAnywhere() : (showPaywall = true)
                }
            })
    }

    // Switching backend re-runs the tunnel service on the chosen backend (both are the
    // already-consented "Anywhere" exposure, so no extra confirm — the user picked it).
    // Direct is the paid tunnel: if it isn't unlocked on this Mac yet, picking it opens the
    // shared "Unlock Direct" sheet instead of switching (backendRevert snaps the control
    // back so it doesn't rest on Direct while Standard is what's actually running).
    private var backendBinding: Binding<TunnelBackend> {
        Binding(
            get: { remote.backend == .selfHosted ? .selfHosted : .cloudflare },
            set: { b in
                if b == .selfHosted && !remote.selfTunnelConfigured {
                    showDirectCode = true
                    backendRevert += 1
                    return
                }
                remote.enableAnywhere(selfHosted: b == .selfHosted)
            })
    }

    // MARK: shared input (web-shared input host controls — mirrors `gtmux share`)

    private var shareEnabledBinding: Binding<Bool> {
        Binding(get: { share.enabled }, set: { share.setEnabled($0) })
    }

    private var shareSubtitle: String {
        if !share.enabled {
            return l10n.tr("Off · share links retain view access only.",
                           "已关闭：持分享链接的人只能看，不能输入。")
        }
        if share.allowedPanes.isEmpty {
            return l10n.tr("On · no input permissions assigned. Select panes below.",
                           "已开启，尚未授权任何窗格，请在下方勾选。")
        }
        return l10n.tr("On · guests can input only in authorized panes.",
                       "已开启，访客仅可向已授权的窗格输入。")
    }

    // The allowlist, rendered from the LIVE agent list (tmux panes only — a guest
    // types via tmux send-keys, so native/hook-less rows can't be targets). Each row
    // mirrors the session-list identity — AgentAvatar (icon + state) + the agent's own
    // session title (`primary`) + dim `session · %pane` — and carries TWO independent
    // controls: 👁 See (the guest may VIEW the pane) and ⌨️ Type (the guest may type
    // into it). Type is disabled unless See is on, since input ⊆ view — a guest can
    // never type into a pane it can't see.
    // One permission column: icon + word on the left, checkbox pinned right, in a
    // fixed width so See/Type line up as columns across every row.
    @ViewBuilder
    private func permissionCell(icon: String, label: String, isOn: Binding<Bool>,
                                disabled: Bool, help: String) -> some View {
        HStack(spacing: 4) {
            Image(systemName: icon).font(.system(size: 12)).foregroundStyle(.secondary)
            Text(label).font(.system(size: 11)).foregroundStyle(.secondary)
            Spacer(minLength: 6)
            Toggle("", isOn: isOn).labelsHidden().toggleStyle(.checkbox)
        }
        .frame(width: 78)
        .disabled(disabled)
        .help(help)
    }

    // A tappable collapse header: chevron + title + a dim count, so a collapsed
    // list still says how much it holds. Used by both long share lists.
    @ViewBuilder
    private func collapseHeader(_ title: String, count: Int, expanded: Binding<Bool>) -> some View {
        Button { expanded.wrappedValue.toggle() } label: {
            HStack(spacing: 4) {
                Image(systemName: expanded.wrappedValue ? "chevron.down" : "chevron.right")
                    .font(.system(size: 12, weight: .semibold)).foregroundStyle(.secondary)
                    .frame(width: 10)
                Text(title).font(.system(size: 11, weight: .medium)).foregroundStyle(.secondary)
                Text("\(count)").font(.system(size: 11)).foregroundStyle(.secondary)
                    .padding(.horizontal, 5).padding(.vertical, 1)
                    .background(Capsule().fill(Color.secondary.opacity(0.12)))
                Spacer(minLength: 0)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    // Existing guest links (revocable), a "New link" button (mints + copies the URL),
    // and — right after minting — the fresh link, shown + selectable so the host can
    // re-copy it to send to a collaborator.
    @ViewBuilder private var shareGuestLinks: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 6) {
                if share.guests.isEmpty {
                    Text(l10n.tr("Share links", "分享链接"))
                        .font(.system(size: 11, weight: .medium)).foregroundStyle(.secondary)
                } else {
                    collapseHeader(l10n.tr("Share links", "分享链接"),
                                   count: share.guests.count, expanded: $linksExpanded)
                }
                Spacer(minLength: 8)
                // One-step creation: name + per-link scope in the same sheet.
                Button(l10n.tr("New share…", "新建分享…")) {
                    share.lastError = nil
                    showNewShareSheet = true
                }
                    .disabled(share.busy)
            }
            if share.guests.isEmpty {
                Text(l10n.tr("No share links. Create a link to grant access.",
                             "暂无分享链接。创建链接以授予访问权限。"))
                    .font(.system(size: 11)).foregroundStyle(.tertiary)
            } else if linksExpanded {
                ForEach(share.guests) { g in
                    VStack(alignment: .leading, spacing: 4) {
                        HStack(spacing: 8) {
                            Button {
                                expandedLink = (expandedLink == g.id) ? "" : g.id
                            } label: {
                                HStack(spacing: 8) {
                                    Image(systemName: expandedLink == g.id ? "chevron.down" : "chevron.right")
                                        .font(.system(size: 12, weight: .semibold)).foregroundStyle(.secondary)
                                        .frame(width: 10)
                                    Image(systemName: "link").font(.system(size: 12))
                                        .foregroundStyle(.secondary).frame(width: 14)
                                    VStack(alignment: .leading, spacing: 1) {
                                        Text(g.label.isEmpty ? l10n.tr("Share link", "分享链接") : g.label)
                                            .font(.system(size: 12))
                                        Text(shareLinkAge(g.enrolledAt) + "  ·  " + linkScopeSummary(g))
                                            .font(.system(size: 11)).foregroundStyle(.secondary)
                                        // WHO used it. The rows above say what the link PERMITS;
                                        // a link handed to someone else is only really answered by
                                        // whether anyone walked through it, and from where.
                                        Text(g.usage(now: Int(Date().timeIntervalSince1970), tr: l10n.tr))
                                            .font(.system(size: 11)).foregroundStyle(.secondary)
                                    }
                                    Spacer(minLength: 4)
                                }
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            // Show + Revoke as ONE tidy trailing group with matching
                            // chrome (both bordered). "Show" re-opens the full delivery
                            // panel (QR + browser + terminal, each with its own copy) for
                            // this link — a far stronger hand-off than a bare URL copy.
                            HStack(spacing: 6) {
                                Button {
                                    let lbl = g.label.isEmpty ? l10n.tr("Share link", "分享链接") : g.label
                                    share.fetchLink(g.id) { link in
                                        if let link = link {
                                            deliverLink = DeliverLink(linkID: g.id, link: link, label: lbl)
                                        }
                                    }
                                } label: {
                                    Image(systemName: "qrcode")
                                }
                                .buttonStyle(.bordered)
                                .disabled(share.busy)
                                .help(l10n.tr("Show the link: QR, browser, terminal", "展示链接：二维码 / 浏览器 / 终端"))
                                Button(l10n.tr("Revoke", "撤销")) {
                                    revokeTarget = .share(id: g.id,
                                                          label: g.label.isEmpty ? l10n.tr("Share link", "分享链接") : g.label)
                                }
                                    .buttonStyle(.bordered)
                                    .disabled(share.busy)
                            }
                        }
                        if expandedLink == g.id {
                            linkScopeEditor(g)
                                .padding(.leading, 24)
                        }
                    }
                }
            }
            if let err = share.lastError, !err.isEmpty {
                Text(err)
                    .font(.system(size: 11))
                    .foregroundStyle(warningTextColor)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .textSelection(.enabled)
            }
            if let link = share.lastMintedLink, !link.isEmpty {
                Divider()
                VStack(alignment: .leading, spacing: 4) {
                    HStack(spacing: 8) {
                        Text(l10n.tr("New link, copied to clipboard:", "新链接，已复制到剪贴板："))
                            .font(.system(size: 10)).foregroundStyle(.secondary)
                        Spacer()
                        Button(copiedMintedLink ? l10n.tr("Copied", "已复制") : l10n.tr("Copy", "复制")) {
                            NSPasteboard.general.clearContents()
                            NSPasteboard.general.setString(link, forType: .string)
                            copiedMintedLink = true
                            DispatchQueue.main.asyncAfter(deadline: .now() + 2) { copiedMintedLink = false }
                        }
                        .buttonStyle(.link)
                        .font(.system(size: 10))
                        Button {
                            share.clearLastMintedLink()
                        } label: {
                            Image(systemName: "xmark")
                                .font(.system(size: 12))
                                .foregroundStyle(.secondary)
                        }
                        .buttonStyle(.plain)
                        .help(l10n.tr("Dismiss", "关闭"))
                    }
                    Text(link).font(.system(size: 11, design: .monospaced))
                        .foregroundStyle(.secondary).textSelection(.enabled)
                        .lineLimit(2).truncationMode(.middle)
                }
            }
        }.frame(maxWidth: .infinity, alignment: .leading)
    }

    // ── PAIR section (your own devices, full control) ────────────────────────

    @ViewBuilder private var pairSection: some View {
        if pairStore.devices.isEmpty {
            Text(l10n.tr("No paired devices yet. Pair your phone, a browser, or another computer's terminal.",
                         "还没有配对设备。可以配对你的手机、浏览器，或另一台电脑的终端。"))
                .font(.system(size: 11)).foregroundStyle(.secondary)
        } else {
            ForEach(pairStore.devices) { d in
                HStack(spacing: 8) {
                    Image(systemName: d.kind).font(.system(size: 12))
                        .foregroundStyle(.secondary).frame(width: 16)
                    VStack(alignment: .leading, spacing: 1) {
                        Text(d.displayName).font(.system(size: 12))
                            .help(d.platform.isEmpty ? l10n.tr("Reconnect this device to update its client details.", "重新连接此设备后，可更新客户端信息。") : d.platform)
                        Text(pairLastSeen(d))
                            .font(.system(size: 11)).foregroundStyle(.secondary)
                    }
                    Spacer(minLength: 0)
                    Button { renameDevice = d } label: {
                        Image(systemName: "pencil").font(.system(size: 12))
                    }
                    .accessibilityLabel(l10n.tr("Edit name", "编辑名称"))
                    .help(l10n.tr("Edit the name shown in your paired devices", "修改已配对设备中的显示名称"))
                    .disabled(pairStore.busy)
                    Button(l10n.tr("Revoke", "撤销")) {
                        revokeTarget = .pair(id: d.id, name: d.displayName, detail: pairLastSeen(d))
                    }
                        .disabled(pairStore.busy)
                }
            }
        }
        if let err = pairStore.lastError, !err.isEmpty {
            Text(err)
                .font(.system(size: 11))
                .foregroundStyle(warningTextColor)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
        HStack {
            Button(l10n.tr("Access history…", "访问历史…")) { AccessHistoryController.shared.show(l10n: l10n) }
            Spacer()
            Button(l10n.tr("Pair a device…", "配对新设备…")) { showPairSheet = true }
        }
    }

    /// The row's second line. It used to be the last-seen time ALONE, while the phone app
    /// had been showing the platform for months off the same payload the menu bar simply
    /// did not decode — two surfaces, one dataset, different answers. One builder now,
    /// living next to the model so neither surface can drift from it again.
    private func pairLastSeen(_ d: PairedDevice) -> String {
        d.subtitle(now: Int(Date().timeIntervalSince1970), tr: l10n.tr)
    }

    // ── per-link scope editor (SHARE section) ─────────────────────────────────

    // linkScopeSummary renders a link's grant: "2 View · 1 Type" (+ expiry).
    static func linkScopeSummary(_ g: GuestLink, l10n: L10n, now: Int = Int(Date().timeIntervalSince1970)) -> String {
        var s = l10n.tr("\(g.viewPanes.count) View · \(g.inputPanes.count) Type",
                        "\(g.viewPanes.count) 可查看 · \(g.inputPanes.count) 可输入")
        if g.expiresAt > 0 {
            let left = g.expiresAt - now
            s += left <= 0 ? l10n.tr(" · expired", " · 已过期")
                           : l10n.tr(" · expires in ", " · 剩 ") + relativeTime(now - left, now: now)
        }
        return s
    }

    private func linkScopeSummary(_ g: GuestLink) -> String {
        Self.linkScopeSummary(g, l10n: l10n)
    }

    // linkScopeEditor edits ONE link's See/Type per session — `share set`, never
    // the legacy global (broadcast) forms.
    @ViewBuilder private func linkScopeEditor(_ g: GuestLink) -> some View {
        let panes = store.shareablePanes
        if panes.isEmpty {
            Text(l10n.tr("No shareable tmux panes.", "暂无可分享的 tmux 窗格。"))
                .font(.system(size: 11)).foregroundStyle(.secondary)
        } else {
            VStack(alignment: .leading, spacing: 4) {
                ForEach(panes) { a in
                    HStack(spacing: 8) {
                        AgentAvatar(agent: a)
                        VStack(alignment: .leading, spacing: 1) {
                            Text(a.primary.isEmpty ? (a.agent.isEmpty ? a.paneID : a.agent) : a.primary)
                                .font(Theme.Font.session).lineLimit(1).truncationMode(.tail)
                            Text(a.secondary)
                                .font(Theme.Font.window).foregroundStyle(.secondary)
                                .lineLimit(1).truncationMode(.tail)
                        }
                        Spacer(minLength: 10)
                        permissionCell(icon: "eye", label: l10n.tr("View", "查看"),
                                       isOn: linkViewBinding(g, a.paneID), disabled: false,
                                       help: l10n.tr("Grant this link view access", "授予此链接查看权限"))
                        Divider().frame(height: 16)
                        permissionCell(icon: "keyboard", label: l10n.tr("Type", "输入"),
                                       isOn: linkTypeBinding(g, a.paneID),
                                       disabled: !g.viewPanes.contains(a.paneID),
                                       help: l10n.tr("Grant this link input access", "授予此链接输入权限"))
                    }
                    .disabled(share.busy)
                }
            }
        }
    }

    private func linkViewBinding(_ g: GuestLink, _ pane: String) -> Binding<Bool> {
        Binding(get: { g.viewPanes.contains(pane) }, set: { on in
            var view = Set(g.viewPanes)
            var input = Set(g.inputPanes)
            if on { view.insert(pane) } else {
                view.remove(pane)
                input.remove(pane) // removing See drops Type
            }
            share.setLinkScope(g.id, view: view.sorted(), input: input.sorted())
        })
    }

    private func linkTypeBinding(_ g: GuestLink, _ pane: String) -> Binding<Bool> {
        Binding(get: { g.inputPanes.contains(pane) }, set: { on in
            var view = Set(g.viewPanes)
            var input = Set(g.inputPanes)
            if on {
                input.insert(pane)
                view.insert(pane) // Type implies See
            } else {
                input.remove(pane)
            }
            share.setLinkScope(g.id, view: view.sorted(), input: input.sorted())
        })
    }

    // "created 5m ago" from the link's enroll time (relativeTime is the shared
    // formatter used across the popover).
    private func shareLinkAge(_ enrolledAt: Int) -> String {
        guard enrolledAt > 0 else { return "" }
        let ago = relativeTime(enrolledAt, now: Int(Date().timeIntervalSince1970))
        return l10n.tr("created \(ago) ago", "\(ago)前创建")
    }

    // confirmAnywhere shows the standing-exposure warning before enabling the
    // always-on tunnel (the CLI's own prompt is skipped via --yes since we confirm
    // here). Reached only when Pro is unlocked.
    private func confirmAnywhere() {
        if confirmAnywhereAccess(l10n: l10n) {
            remote.enableAnywhere()
        } else {
            remote.objectWillChange.send() // snap the picker back
        }
    }
}

// MARK: tab-alert (terminal-tab attention marker)
//
// The state lives in tmux's own `set-titles-string`, so the CLI is the single reader and
// writer. `gtmux config tab-alert` prints a line that BEGINS with a stable token in both
// languages — `tab-alert = on` / `tab-alert = off` — which is what this parses; the prose
// after it is localized and deliberately not depended on.
extension PreferencesView {
    private static func readTabAlertOn() -> Bool {
        guard let out = GtmuxCLI.capturePoll(["config", "tab-alert"], timeout: 4),
              let s = String(data: out, encoding: .utf8) else { return false }
        return s.hasPrefix("tab-alert = on")
    }

    func refreshTabAlert() {
        DispatchQueue.global(qos: .userInitiated).async {
            let actual = Self.readTabAlertOn()
            DispatchQueue.main.async {
                tabAlertOn = actual
            }
        }
    }

    /// Writes through the CLI, then RE-READS rather than trusting the write. Enabling can
    /// legitimately fail (no tmux server) and disabling deliberately refuses when the user
    /// has edited the title format since — in both cases the switch must show what tmux
    /// has, not what was asked for.
    func setTabAlert(_ on: Bool) {
        tabAlertBusy = true
        tabAlertError = nil
        DispatchQueue.global(qos: .userInitiated).async {
            let res = GtmuxCLI.captureResult(["config", "tab-alert", on ? "on" : "off"])
            let actual = Self.readTabAlertOn()
            DispatchQueue.main.async {
                tabAlertOn = actual
                tabAlertBusy = false
                if res.status != 0 {
                    let msg = res.stderr.trimmingCharacters(in: .whitespacesAndNewlines)
                    tabAlertError = msg.isEmpty
                        ? l10n.tr("Could not update tmux tab marker.", "无法更新 tmux 标签标记。")
                        : msg
                } else {
                    tabAlertError = nil
                }
            }
        }
    }
}
