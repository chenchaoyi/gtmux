import AppKit
import Combine
import SwiftUI

/// A borderless floating panel that can become key (for the search field).
final class KeyablePanel: NSPanel {
    override var canBecomeKey: Bool { true }
    override var canBecomeMain: Bool { false }
}

// MARK: - Built-in quick commands

enum PaletteCommandID: String, CaseIterable, Equatable {
    case newSession
    case screenshot
    case hqWorkspace
    case hqBoard
    case hqKnowledge
    case hqUsage
    case browsePanes
    case restore
    case doctor
    case pairPhone
    case preferences
}

struct PaletteCommand: Identifiable, Equatable {
    let id: PaletteCommandID
    let symbol: String
    let titleEn: String
    let titleZh: String
    let subtitleEn: String
    let subtitleZh: String
    let shortcut: String?
    let keywords: [String]

    func title(_ l10n: L10n) -> String { l10n.tr(titleEn, titleZh) }
    func subtitle(_ l10n: L10n) -> String { l10n.tr(subtitleEn, subtitleZh) }

    static let all: [PaletteCommand] = [
        PaletteCommand(
            id: .newSession, symbol: "plus.square",
            titleEn: "New session", titleZh: "新建会话",
            subtitleEn: "Start a new tmux session in your terminal",
            subtitleZh: "在终端里新建一个 tmux 会话",
            shortcut: nil,
            keywords: ["new", "session", "create", "tmux", "tab", "新建", "创建", "会话"]),
        PaletteCommand(
            id: .screenshot, symbol: "camera.viewfinder",
            titleEn: "Screenshot to agent", titleZh: "截图发给 agent",
            subtitleEn: "Capture, annotate, and deliver to an agent pane",
            subtitleZh: "框选标注并直接投递到指定 agent",
            shortcut: "⌥⌘4",
            keywords: ["screenshot", "capture", "snap", "image", "mark", "截图", "截屏", "标注"]),
        PaletteCommand(
            id: .hqWorkspace, symbol: "square.grid.2x2",
            titleEn: "Open HQ Workspace", titleZh: "打开 HQ 工作台",
            subtitleEn: "Overview, live HQ conversation, and active matters",
            subtitleZh: "查看 HQ 概览、实时对话与当前事项",
            shortcut: nil,
            keywords: ["hq", "workspace", "overview", "matters", "工作台", "概览", "事项"]),
        PaletteCommand(
            id: .hqBoard, symbol: "doc.plaintext",
            titleEn: "Open HQ Handoff Snapshot", titleZh: "查看 HQ 交接快照",
            subtitleEn: "Read the persistent HQ situation board",
            subtitleZh: "阅读 HQ 常驻态势板与交接快照",
            shortcut: nil,
            keywords: ["board", "handoff", "snapshot", "notes", "hq", "态势板", "看板", "交接"]),
        PaletteCommand(
            id: .hqKnowledge, symbol: "book",
            titleEn: "Open HQ Knowledge", titleZh: "打开 HQ 知识库",
            subtitleEn: "Browse lessons, policies, and encrypted vault entries",
            subtitleZh: "浏览沉淀经验、守则与加密敏感知识",
            shortcut: nil,
            keywords: ["knowledge", "kb", "vault", "memory", "hq", "知识库", "经验", "加密"]),
        PaletteCommand(
            id: .hqUsage, symbol: "chart.bar",
            titleEn: "Usage & Limits", titleZh: "查看用量与额度",
            subtitleEn: "Inspect token usage and subscription quota windows",
            subtitleZh: "查看多 Agent 用量统计与订阅额度窗口",
            shortcut: nil,
            keywords: ["usage", "limits", "quota", "tokens", "cost", "用量", "额度", "配额"]),
        PaletteCommand(
            id: .browsePanes, symbol: "rectangle.split.2x2",
            titleEn: "Browse All Panes", titleZh: "浏览全部窗格",
            subtitleEn: "Inspect or watch any tmux pane, including plain shells",
            subtitleZh: "查看或关注任意 tmux 窗格（含普通 shell）",
            shortcut: nil,
            keywords: ["panes", "all", "browser", "watch", "tmux", "窗格", "全部", "关注"]),
        PaletteCommand(
            id: .restore, symbol: "arrow.counterclockwise",
            titleEn: "Restore Sessions", titleZh: "恢复会话",
            subtitleEn: "Reopen saved or detached tmux working sets",
            subtitleZh: "恢复上次保存或分离的 tmux 会话工作集",
            shortcut: nil,
            keywords: ["restore", "recover", "resurrect", "恢复", "重开"]),
        PaletteCommand(
            id: .doctor, symbol: "stethoscope",
            titleEn: "Environment Check", titleZh: "环境检查 (Doctor)",
            subtitleEn: "Inspect hooks, tmux setup, storage, and HQ health",
            subtitleZh: "检查 hook、tmux 配置、存储与 HQ 运行状态",
            shortcut: nil,
            keywords: ["doctor", "health", "check", "diag", "诊断", "检查", "环境"]),
        PaletteCommand(
            id: .pairPhone, symbol: "iphone",
            titleEn: "Pair Phone & Remote Access", titleZh: "配对手机 / 远程访问",
            subtitleEn: "Show pairing QR code and manage remote devices",
            subtitleZh: "展示配对二维码并管理远程访问设备",
            shortcut: nil,
            keywords: ["pair", "phone", "ipad", "qr", "remote", "tunnel", "配对", "手机", "平板", "远程"]),
        PaletteCommand(
            id: .preferences, symbol: "gearshape",
            titleEn: "Preferences", titleZh: "偏好设置",
            subtitleEn: "Language, notifications, remote sharing, and updates",
            subtitleZh: "语言、通知、远程共享与更新设置",
            shortcut: nil,
            keywords: ["preferences", "settings", "config", "options", "偏好", "设置"]),
    ]

    static func emptyFleetDefaults() -> [PaletteCommand] {
        let wanted: [PaletteCommandID] = [.newSession, .restore, .hqWorkspace, .browsePanes, .preferences]
        return wanted.compactMap { id in all.first { $0.id == id } }
    }

    static func matching(query: String) -> [PaletteCommand] {
        let q = query.trimmingCharacters(in: .whitespaces)
        if q.isEmpty { return all }
        let scored = all.compactMap { cmd -> (PaletteCommand, Int)? in
            let score = AgentStore.textSearchScore(
                primary: [cmd.titleEn, cmd.titleZh],
                keywords: cmd.keywords + [cmd.subtitleEn, cmd.subtitleZh],
                query: q)
            return score > 0 ? (cmd, score) : nil
        }
        return scored.sorted { l, r in
            if l.1 != r.1 { return l.1 > r.1 }
            return l.0.titleEn < r.0.titleEn
        }.map(\.0)
    }
}

// MARK: - Unified navigable entry

enum PaletteEntry: Identifiable, Equatable {
    case agent(Agent)
    case command(PaletteCommand)

    var id: String {
        switch self {
        case let .agent(a): return "agent:\(a.id)"
        case let .command(c): return "cmd:\(c.id.rawValue)"
        }
    }

    var agent: Agent? {
        if case let .agent(a) = self { return a }
        return nil
    }

    var command: PaletteCommand? {
        if case let .command(c) = self { return c }
        return nil
    }

    /// Secondary action availability for Cmd+Return.
    var supportsSecondary: Bool {
        guard case let .agent(a) = self else { return false }
        return a.isSupervisor || (a.readableConversation && !a.sessionID.isEmpty)
    }

    /// Value copied on Cmd+C when no search text is selected.
    var copyValue: String? {
        guard case let .agent(a) = self else { return nil }
        if !a.paneID.isEmpty { return a.paneID }
        if !a.sessionID.isEmpty { return a.sessionID }
        if !a.loc.isEmpty { return a.loc }
        return nil
    }
}

// MARK: - Pure keyboard router (unit-tested without real NSEvent)

enum CommandPaletteKeyRouter {
    struct KeyInput {
        let keyCode: UInt16
        let charactersIgnoringModifiers: String?
        let modifiers: NSEvent.ModifierFlags
        let hasMarkedText: Bool
        let searchSelectionLength: Int
        let query: String
        let entryCount: Int
        let selectedWaitingPane: Bool
        let loadedReplyNumbers: Set<Int>
    }

    enum KeyDecision: Equatable {
        case passThrough
        case move(Int)
        case clearQuery
        case hide
        case activatePrimary
        case activateSecondary
        case directActivate(Int)
        case copySelected
        case sendReply(Int)
    }

    static func route(_ input: KeyInput) -> KeyDecision {
        // Never intercept keys while an IME has active marked text (e.g. CJK composition).
        if input.hasMarkedText { return .passThrough }

        let mods = input.modifiers.intersection([.command, .option, .control, .shift])
        let chars = input.charactersIgnoringModifiers?.lowercased()

        // Ctrl+P / Ctrl+N navigation for terminal/tmux muscle memory.
        if mods == .control {
            if chars == "n" { return .move(1) }
            if chars == "p" { return .move(-1) }
        }

        switch input.keyCode {
        case 126: // up arrow
            return mods.isEmpty ? .move(-1) : .passThrough
        case 125: // down arrow
            return mods.isEmpty ? .move(1) : .passThrough
        case 36, 76: // return / keypad enter
            if mods == .command { return input.entryCount > 0 ? .activateSecondary : .passThrough }
            if mods.isEmpty { return input.entryCount > 0 ? .activatePrimary : .passThrough }
            return .passThrough
        case 53: // escape: clear non-empty query first, hide on second press
            if !input.query.isEmpty { return .clearQuery }
            return .hide
        default:
            break
        }

        // Strict Cmd+1..9 direct jump (ignore if Shift/Option/Control are also held).
        if mods == .command, let s = input.charactersIgnoringModifiers,
           let n = Int(s), (1...9).contains(n) {
            return (n - 1) < input.entryCount ? .directActivate(n - 1) : .passThrough
        }

        // Safe Cmd+C copies the selected agent's pane/session ID only when the search
        // box has no highlighted text selection.
        if mods == .command, chars == "c", input.searchSelectionLength == 0, input.entryCount > 0 {
            return .copySelected
        }

        // Plain 1..9 sends an in-place reply ONLY when the query is empty, the selected
        // row is a waiting tmux agent, and that exact numbered option has loaded.
        if mods.isEmpty, input.query.isEmpty, input.selectedWaitingPane,
           let s = input.charactersIgnoringModifiers, let n = Int(s), (1...9).contains(n),
           input.loadedReplyNumbers.contains(n) {
            return .sendReply(n)
        }

        return .passThrough
    }
}

// MARK: - Pure layout geometry helpers

enum PaletteLayout {
    static let panelWidth: CGFloat = 640
    static let minListCap: CGFloat = 260
    static let maxListCap: CGFloat = 480
    static let topInsetFraction: CGFloat = 0.16
    static let screenMargin: CGFloat = 16

    struct ScreenBox: Equatable {
        let frame: CGRect
        let visibleFrame: CGRect
    }

    /// Pick the display containing the mouse pointer, falling back to mainScreen.
    static func targetScreenIndex(mouseLocation: CGPoint, screens: [ScreenBox], mainIndex: Int?) -> Int? {
        if let idx = screens.firstIndex(where: { $0.frame.contains(mouseLocation) }) {
            return idx
        }
        if let m = mainIndex, m >= 0, m < screens.count { return m }
        return screens.isEmpty ? nil : 0
    }

    static func listCap(visibleScreenHeight: CGFloat) -> CGFloat {
        min(max(visibleScreenHeight * 0.52, minListCap), maxListCap)
    }

    static func listHeight(content: CGFloat, visibleScreenHeight: CGFloat) -> CGFloat {
        let cap = listCap(visibleScreenHeight: visibleScreenHeight)
        return min(max(content, 44), cap)
    }

    /// Initial centered frame on the target display, ~16% down from the visible top edge.
    static func initialFrame(size: CGSize, visibleFrame: CGRect) -> CGRect {
        let x = round(visibleFrame.midX - size.width / 2)
        let idealTop = visibleFrame.maxY - visibleFrame.height * topInsetFraction
        let y = round(idealTop - size.height)
        return clamp(CGRect(origin: CGPoint(x: x, y: y), size: size), to: visibleFrame)
    }

    /// Resize while pinning the panel's top edge (maxY) so the search box never shifts
    /// vertically while typing or expanding reply options.
    static func anchoredFrame(current: CGRect, newSize: CGSize, visibleFrame: CGRect) -> CGRect {
        let topY = current.maxY
        let origin = CGPoint(x: current.origin.x, y: round(topY - newSize.height))
        return clamp(CGRect(origin: origin, size: newSize), to: visibleFrame)
    }

    static func clamp(_ rect: CGRect, to visibleFrame: CGRect) -> CGRect {
        var r = rect
        let minX = visibleFrame.minX + screenMargin
        let maxX = max(minX, visibleFrame.maxX - r.width - screenMargin)
        r.origin.x = min(max(r.origin.x, minX), maxX)
        let minY = visibleFrame.minY + screenMargin
        let maxY = max(minY, visibleFrame.maxY - r.height - screenMargin)
        r.origin.y = min(max(r.origin.y, minY), maxY)
        return r
    }

    /// Calibrated outer hairline stroke: subtle white in dark mode, subtle dark in light mode.
    static func borderColor(for scheme: ColorScheme) -> Color {
        scheme == .dark ? Color.white.opacity(0.14) : Color.black.opacity(0.12)
    }
}

// MARK: - Model

/// PaletteModel drives the command palette (DESIGN §4 B): query, relevance-ranked
/// session discovery (HQ + status sections + watched + external/native), built-in
/// quick commands, stable selection across refreshes, and verified waiting replies.
final class PaletteModel: ObservableObject {
    @Published var query = ""
    @Published var selected = 0
    @Published var focusNonce = 0
    @Published var copyToast: String?
    // Set true ONLY just before a keyboard-driven selection change (↑↓ / Ctrl+N/P / filter
    // reset), so the list scrolls that row into view. Hover-driven changes leave it false.
    var followScroll = false
    private(set) var selectedEntryID: String?
    @Published private(set) var loadedOptionsByPane: [String: Set<Int>] = [:]
    let store: AgentStore
    private var cancellable: AnyCancellable?

    init(store: AgentStore) {
        self.store = store
        // Re-render and keep selection stable when the agent list refreshes while open.
        cancellable = store.objectWillChange.sink { [weak self] in
            DispatchQueue.main.async {
                guard let self else { return }
                self.syncSelection()
                self.objectWillChange.send()
            }
        }
    }

    var trimmedQuery: String { query.trimmingCharacters(in: .whitespaces) }

    /// Leading `>` puts the palette in command-only mode (Raycast / VS Code style).
    var isCommandMode: Bool { trimmedQuery.hasPrefix(">") }

    var commandQuery: String {
        isCommandMode ? String(trimmedQuery.dropFirst()).trimmingCharacters(in: .whitespaces) : trimmedQuery
    }

    var hqMatch: Agent? {
        isCommandMode ? nil : store.matchingSupervisor(query: trimmedQuery)
    }

    var sections: [(status: Status, errored: Bool, agents: [Agent])] {
        if isCommandMode { return [] }
        let q = trimmedQuery
        return store.sections(query: q).map { sec in
            (sec.status, sec.errored, store.rankBySearch(sec.agents, query: q))
        }
    }

    var watchedMatches: [Agent] {
        isCommandMode ? [] : store.rankBySearch(store.watchedPanes(query: trimmedQuery), query: trimmedQuery)
    }

    var externalMatches: [Agent] {
        isCommandMode ? [] : store.rankBySearch(store.nativeSessions(query: trimmedQuery, desktop: true), query: trimmedQuery)
    }

    var nativeMatches: [Agent] {
        isCommandMode ? [] : store.rankBySearch(store.nativeSessions(query: trimmedQuery, desktop: false), query: trimmedQuery)
    }

    /// Matching agents in exact visual order (kept as [Agent] for compatibility).
    var results: [Agent] {
        if isCommandMode { return [] }
        var out: [Agent] = []
        if let hq = hqMatch { out.append(hq) }
        out.append(contentsOf: sections.flatMap { $0.agents })
        out.append(contentsOf: watchedMatches)
        out.append(contentsOf: externalMatches)
        out.append(contentsOf: nativeMatches)
        return out
    }

    /// Built-in quick commands shown in `>` mode, when matching a non-empty search, or
    /// as actionable defaults when the fleet is completely empty.
    var commands: [PaletteCommand] {
        if isCommandMode {
            return PaletteCommand.matching(query: commandQuery)
        }
        if !trimmedQuery.isEmpty {
            return PaletteCommand.matching(query: trimmedQuery)
        }
        if store.agents.isEmpty {
            return PaletteCommand.emptyFleetDefaults()
        }
        return []
    }

    /// Full flattened navigable entry list in exact display order.
    var entries: [PaletteEntry] {
        var out = results.map { PaletteEntry.agent($0) }
        out.append(contentsOf: commands.map { PaletteEntry.command($0) })
        return out
    }

    var selectedEntry: PaletteEntry? {
        let all = entries
        guard selected >= 0, selected < all.count else { return nil }
        return all[selected]
    }

    var isSelectedWaitingTmuxAgent: Bool {
        guard case let .agent(a) = selectedEntry else { return false }
        return !a.isNative && !a.paneID.isEmpty && a.state == .waiting
    }

    var activeWaitingReplyNumbers: Set<Int> {
        guard trimmedQuery.isEmpty, case let .agent(a) = selectedEntry,
              !a.isNative, !a.paneID.isEmpty, a.state == .waiting else { return [] }
        return loadedOptionsByPane[a.paneID] ?? []
    }

    func select(_ index: Int, followScroll: Bool) {
        let all = entries
        guard !all.isEmpty else {
            selected = 0
            selectedEntryID = nil
            return
        }
        let clamped = max(0, min(all.count - 1, index))
        self.followScroll = followScroll
        selected = clamped
        selectedEntryID = all[clamped].id
    }

    func move(_ delta: Int) {
        let all = entries
        let n = all.count
        guard n > 0 else {
            selected = 0
            selectedEntryID = nil
            return
        }
        followScroll = true
        let next = (selected + delta + n) % n
        selected = next
        selectedEntryID = all[next].id
    }

    /// Keep selection pinned to the same entry ID across live store refreshes,
    /// clamping cleanly if the previously selected entry disappeared.
    func syncSelection() {
        let all = entries
        guard !all.isEmpty else {
            selected = 0
            selectedEntryID = nil
            return
        }
        if let id = selectedEntryID, let idx = all.firstIndex(where: { $0.id == id }) {
            if selected != idx { selected = idx }
        } else {
            let clamped = max(0, min(all.count - 1, selected))
            selected = clamped
            selectedEntryID = all[clamped].id
        }
    }

    func onQueryChanged() {
        followScroll = true
        let all = entries
        selected = 0
        selectedEntryID = all.first?.id
    }

    func recordOptions(_ options: [ReplyOption], for paneID: String) {
        guard !paneID.isEmpty else { return }
        loadedOptionsByPane[paneID] = Set(options.map(\.n))
    }

    func reset() {
        query = ""
        selected = 0
        selectedEntryID = entries.first?.id
        loadedOptionsByPane.removeAll()
        copyToast = nil
        followScroll = true
        focusNonce &+= 1
    }
}

// MARK: - Controller

/// CommandPaletteController owns the screen-centered Raycast-style panel
/// (DESIGN §4 B), summoned by the global hotkey. Keyboard-first: ↑↓ / ^N^P select,
/// ⏎ jump/run, ⌘⏎ secondary open, ⌘1–9 direct, ⌘C copy ID, ⎋ clear/close.
final class CommandPaletteController {
    static let shared = CommandPaletteController()

    private var panel: KeyablePanel?
    private var model: PaletteModel?
    private let visibility = SurfaceVisibility(visible: false)
    private var monitor: Any?
    private var resignObserver: Any?
    private var toastResetWork: DispatchWorkItem?
    private var jump: ((Agent) -> Void)?
    private var secondary: ((Agent) -> Void)?
    private var send: ((Agent, Int) -> Void)?
    private var runCommand: ((PaletteCommandID) -> Void)?
    private var currentVisibleFrame: CGRect = NSScreen.main?.visibleFrame ?? CGRect(x: 0, y: 0, width: 1440, height: 900)

    func toggle(store: AgentStore, l10n: L10n,
                onJump: @escaping (Agent) -> Void,
                onSecondary: ((Agent) -> Void)? = nil,
                onSend: @escaping (Agent, Int) -> Void = { _, _ in },
                onCommand: @escaping (PaletteCommandID) -> Void = { _ in }) {
        self.jump = onJump
        self.secondary = onSecondary ?? onJump
        self.send = onSend
        self.runCommand = onCommand

        if panel == nil { build(store: store, l10n: l10n) }
        guard let panel = panel else { return }
        if panel.isVisible { hide(); return }

        let target = resolveTargetScreen()
        currentVisibleFrame = target?.visibleFrame ?? currentVisibleFrame

        store.refresh()
        model?.reset()
        visibility.setVisible(true)
        sizeAndPlaceInitial(panel, visibleFrame: currentVisibleFrame)
        installMonitor()
        NSApp.activate(ignoringOtherApps: true)
        panel.makeKeyAndOrderFront(nil)
        // Re-assert focus after the panel becomes key so repeat openings always land
        // the caret in the search box.
        DispatchQueue.main.async { [weak self] in
            self?.model?.focusNonce &+= 1
        }
        dbg("palette shown visible=\(panel.isVisible) key=\(panel.isKeyWindow) frame=\(panel.frame)")
    }

    private func resolveTargetScreen() -> NSScreen? {
        let screens = NSScreen.screens
        let boxes = screens.map { PaletteLayout.ScreenBox(frame: $0.frame, visibleFrame: $0.visibleFrame) }
        let mainIdx = NSScreen.main.flatMap { main in screens.firstIndex(where: { $0 == main }) }
        guard let idx = PaletteLayout.targetScreenIndex(
            mouseLocation: NSEvent.mouseLocation, screens: boxes, mainIndex: mainIdx) else {
            return NSScreen.main
        }
        return screens[idx]
    }

    private func sizeAndPlaceInitial(_ panel: NSPanel, visibleFrame: CGRect) {
        guard let host = panel.contentViewController else { return }
        host.view.layoutSubtreeIfNeeded()
        var s = host.view.fittingSize
        s.width = PaletteLayout.panelWidth
        if s.height < 120 { s.height = 240 }
        let frame = PaletteLayout.initialFrame(size: s, visibleFrame: visibleFrame)
        panel.setFrame(frame, display: true)
    }

    private func updateAnchoredHeight(_ height: CGFloat) {
        guard let panel = panel, panel.isVisible, height >= 80 else { return }
        let newSize = NSSize(width: PaletteLayout.panelWidth, height: round(height))
        guard abs(panel.frame.height - newSize.height) >= 1 else { return }
        let next = PaletteLayout.anchoredFrame(
            current: panel.frame, newSize: newSize, visibleFrame: currentVisibleFrame)
        panel.setFrame(next, display: true)
    }

    private func build(store: AgentStore, l10n: L10n) {
        let model = PaletteModel(store: store)
        self.model = model
        let view = CommandPaletteView(
            model: model,
            l10n: l10n,
            visibility: visibility,
            visibleScreenHeight: { [weak self] in self?.currentVisibleFrame.height ?? 900 },
            onJump: { [weak self] a in self?.activatePrimary(.agent(a)) },
            onSecondary: { [weak self] a in self?.activateSecondary(.agent(a)) },
            onSend: { [weak self] a, n in self?.send?(a, n); self?.hide() },
            onCommand: { [weak self] cmd in self?.activatePrimary(.command(cmd)) },
            onHeightChange: { [weak self] h in self?.updateAnchoredHeight(h) })
        let panel = KeyablePanel(
            contentRect: NSRect(x: 0, y: 0, width: PaletteLayout.panelWidth, height: 360),
            styleMask: [.borderless, .fullSizeContentView], backing: .buffered, defer: false)
        let host = NSHostingController(rootView: view)
        panel.contentViewController = host
        panel.isFloatingPanel = true
        panel.level = .floating
        panel.backgroundColor = .clear
        panel.isOpaque = false
        panel.hasShadow = true
        // NOT hidesOnDeactivate: dismiss explicitly on key loss (Spotlight-style) so
        // activating the status-item popover never restores a hidden palette.
        panel.hidesOnDeactivate = false
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .transient]
        panel.isMovableByWindowBackground = true
        self.panel = panel

        resignObserver = NotificationCenter.default.addObserver(
            forName: NSWindow.didResignKeyNotification, object: panel, queue: .main
        ) { [weak self] _ in self?.hide() }
    }

    private func activatePrimary(_ entry: PaletteEntry) {
        hide()
        switch entry {
        case let .agent(a):
            jump?(a)
        case let .command(c):
            runCommand?(c.id)
        }
    }

    private func activateSecondary(_ entry: PaletteEntry) {
        hide()
        switch entry {
        case let .agent(a):
            secondary?(a)
        case let .command(c):
            runCommand?(c.id)
        }
    }

    private func copySelected() {
        guard let model = model, let entry = model.selectedEntry,
              let value = entry.copyValue, !value.isEmpty else { return }
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(value, forType: .string)
        model.copyToast = value
        toastResetWork?.cancel()
        let work = DispatchWorkItem { [weak model] in model?.copyToast = nil }
        toastResetWork = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.4, execute: work)
    }

    private func hide() {
        toastResetWork?.cancel()
        toastResetWork = nil
        visibility.setVisible(false)
        guard let panel = panel, panel.isVisible else { return }
        dbg("palette hide (orderOut)")
        panel.orderOut(nil)
    }

    /// Close the palette if it's open (e.g. when the popover is about to show, so
    /// the two never coexist on screen).
    func dismiss() { hide() }

    private func installMonitor() {
        guard monitor == nil else { return }
        monitor = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { [weak self] event in
            guard let self = self, let panel = self.panel, panel.isKeyWindow,
                  let model = self.model else { return event }
            let editor = panel.firstResponder as? NSTextView
            let hasMarked = editor?.hasMarkedText() ?? false
            let selectionLen = editor?.selectedRange().length ?? 0
            let all = model.entries
            let input = CommandPaletteKeyRouter.KeyInput(
                keyCode: event.keyCode,
                charactersIgnoringModifiers: event.charactersIgnoringModifiers,
                modifiers: event.modifierFlags,
                hasMarkedText: hasMarked,
                searchSelectionLength: selectionLen,
                query: model.query,
                entryCount: all.count,
                selectedWaitingPane: model.isSelectedWaitingTmuxAgent,
                loadedReplyNumbers: model.activeWaitingReplyNumbers)

            switch CommandPaletteKeyRouter.route(input) {
            case .passThrough:
                return event
            case let .move(delta):
                model.move(delta)
                return nil
            case .clearQuery:
                model.query = ""
                model.onQueryChanged()
                return nil
            case .hide:
                self.hide()
                return nil
            case .activatePrimary:
                if let entry = model.selectedEntry { self.activatePrimary(entry) }
                return nil
            case .activateSecondary:
                if let entry = model.selectedEntry { self.activateSecondary(entry) }
                return nil
            case let .directActivate(idx):
                if idx >= 0, idx < all.count { self.activatePrimary(all[idx]) }
                return nil
            case .copySelected:
                self.copySelected()
                return nil
            case let .sendReply(n):
                if case let .agent(a) = model.selectedEntry {
                    self.send?(a, n)
                    self.hide()
                }
                return nil
            }
        }
    }
}

// MARK: - View (matches docs/design/mockup §4 B)

private struct PaletteRootHeight: PreferenceKey {
    static var defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        value = max(value, nextValue())
    }
}

struct CommandPaletteView: View {
    @ObservedObject var model: PaletteModel
    @ObservedObject var l10n: L10n
    var visibility: SurfaceVisibility = .inactive
    var visibleScreenHeight: () -> CGFloat = { NSScreen.main?.visibleFrame.height ?? 900 }
    var onJump: (Agent) -> Void
    var onSecondary: (Agent) -> Void = { _ in }
    var onSend: (Agent, Int) -> Void = { _, _ in }
    var onCommand: (PaletteCommand) -> Void = { _ in }
    var onHeightChange: (CGFloat) -> Void = { _ in }

    @Environment(\.colorScheme) private var scheme
    @FocusState private var searchFocused: Bool
    @State private var measuredListHeight: CGFloat = 140
    private var p: Theme.Palette { .of(scheme) }

    var body: some View {
        VStack(spacing: 0) {
            search
            Rectangle().fill(p.divider).frame(height: 0.5)
            results
            bottomBar
        }
        .frame(width: PaletteLayout.panelWidth)
        .background(GeometryReader { g in
            Color.clear.preference(key: PaletteRootHeight.self, value: g.size.height)
        })
        .onPreferenceChange(PaletteRootHeight.self) { h in
            let r = h.rounded()
            if r >= 80 { onHeightChange(r) }
        }
        .background { ZStack { VisualEffectWindow(); bg }.ignoresSafeArea() }
        .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .stroke(PaletteLayout.borderColor(for: scheme), lineWidth: 0.75)
        )
        .environment(\.surfaceVisibility, visibility)
        .onAppear { searchFocused = true }
        .onChange(of: model.focusNonce) { _, _ in searchFocused = true }
    }

    // MARK: search row — logo + field + live summary or clear button

    private var search: some View {
        HStack(spacing: 12) {
            GtmuxLogo(size: 18)
            TextField(
                l10n.tr("Jump to agent or type > for commands…", "跳到会话，或输入 > 执行快捷指令…"),
                text: $model.query
            )
            .textFieldStyle(.plain)
            .font(.system(size: 17))
            .foregroundStyle(p.fg)
            .focused($searchFocused)
            .onChange(of: model.query) { _, _ in model.onQueryChanged() }

            if !model.query.isEmpty {
                HStack(spacing: 6) {
                    Text("\(model.entries.count)")
                        .font(.system(size: 11, weight: .semibold, design: .monospaced))
                        .foregroundStyle(p.fg3)
                        .monospacedDigit()
                    Button {
                        model.query = ""
                        model.onQueryChanged()
                        searchFocused = true
                    } label: {
                        Image(systemName: "xmark.circle.fill")
                            .font(.system(size: 14))
                            .foregroundStyle(p.fg3)
                    }
                    .buttonStyle(.plain)
                    .help(l10n.tr("Clear search (Esc)", "清空搜索（Esc）"))
                }
            } else {
                fleetSummaryBadges
                Text("⌘⌥G")
                    .font(.system(size: 11, design: .monospaced))
                    .foregroundStyle(p.fg3)
                    .padding(.horizontal, 6).padding(.vertical, 2)
                    .overlay(RoundedRectangle(cornerRadius: 5).stroke(p.divider, lineWidth: 0.5))
            }
        }
        .padding(.horizontal, 18).padding(.vertical, 15)
    }

    @ViewBuilder private var fleetSummaryBadges: some View {
        let w = model.store.waiting
        let work = model.store.working
        if w > 0 || work > 0 {
            HStack(spacing: 6) {
                if w > 0 {
                    summaryPill(count: w, color: Theme.Status.waiting, label: l10n.tr("waiting", "待处理"))
                }
                if work > 0 {
                    summaryPill(count: work, color: Theme.Status.working, label: l10n.tr("working", "运行中"))
                }
            }
        }
    }

    private func summaryPill(count: Int, color: Color, label: String) -> some View {
        HStack(spacing: 4) {
            Circle().fill(color).frame(width: 6, height: 6)
            Text("\(count) \(label)")
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(color)
                .monospacedDigit()
        }
        .padding(.horizontal, 6).padding(.vertical, 2)
        .background(Capsule().fill(color.opacity(scheme == .dark ? 0.16 : 0.12)))
    }

    // MARK: results — grouped, single flat ForEach, measured height

    @ViewBuilder private var results: some View {
        let all = model.entries
        if all.isEmpty {
            VStack(spacing: 6) {
                Text(model.isCommandMode
                     ? l10n.tr("No matching commands", "没有匹配的指令")
                     : l10n.tr("No matching agents or commands", "没有匹配的会话或指令"))
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(p.fg2)
                Text(l10n.tr("Press Esc to clear search, or type > to browse commands",
                             "按 Esc 清空搜索，或输入 > 浏览快捷指令"))
                    .font(.system(size: 11))
                    .foregroundStyle(p.fg3)
            }
            .frame(maxWidth: .infinity)
            .frame(height: 92)
        } else {
            ScrollViewReader { proxy in
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 2) {
                        if model.store.agents.isEmpty && model.trimmedQuery.isEmpty {
                            emptyFleetBanner
                        }
                        ForEach(items) { item in
                            switch item {
                            case .hqHeader:
                                customHeader(title: "HQ", count: 1, accent: nil)
                            case let .header(st, errored, count):
                                sectionHeader(st, errored: errored, count: count)
                            case let .watchedHeader(count):
                                customHeader(title: l10n.tr("Watched", "关注"), count: count, accent: nil)
                            case let .externalHeader(count):
                                customHeader(title: l10n.tr("External sessions", "外部会话"), count: count, accent: nil)
                            case let .nativeHeader(count):
                                customHeader(title: l10n.tr("Elsewhere", "不在 tmux"), count: count, accent: nil)
                            case let .commandsHeader(count):
                                customHeader(
                                    title: model.store.agents.isEmpty && model.trimmedQuery.isEmpty
                                        ? l10n.tr("Get started", "快速开始")
                                        : l10n.tr("Quick actions", "快捷指令"),
                                    count: count, accent: nil)
                            case let .agent(a, i):
                                agentRow(a, i)
                            case let .command(cmd, i):
                                commandRow(cmd, i)
                            }
                        }
                    }
                    .padding(.horizontal, 10).padding(.top, 4).padding(.bottom, 10)
                    .background(GeometryReader { g in
                        Color.clear.preference(key: ListContentHeight.self, value: g.size.height)
                    })
                }
                .frame(height: PaletteLayout.listHeight(
                    content: measuredListHeight,
                    visibleScreenHeight: visibleScreenHeight()))
                .onPreferenceChange(ListContentHeight.self) { h in
                    let r = h.rounded()
                    if r >= 1, abs(r - measuredListHeight) >= 1 {
                        measuredListHeight = r
                    }
                }
                .onChange(of: model.selected) { _, s in
                    if model.followScroll, s >= 0, s < all.count {
                        let targetID = entryRowID(all[s])
                        proxy.scrollTo(targetID, anchor: .center)
                    }
                    model.followScroll = false
                }
            }
        }
    }

    private var emptyFleetBanner: some View {
        HStack(spacing: 8) {
            Image(systemName: "terminal")
                .font(.system(size: 13))
                .foregroundStyle(p.fg3)
            Text(l10n.tr("No active agent sessions right now", "当前没有运行中的 agent 会话"))
                .font(.system(size: 12))
                .foregroundStyle(p.fg2)
            Spacer()
        }
        .padding(.horizontal, 12).padding(.top, 8).padding(.bottom, 2)
    }

    enum Item: Identifiable {
        case hqHeader
        case header(Status, Bool, Int)
        case watchedHeader(Int)
        case externalHeader(Int)
        case nativeHeader(Int)
        case commandsHeader(Int)
        case agent(Agent, Int)
        case command(PaletteCommand, Int)

        var id: String {
            switch self {
            case .hqHeader: return "hhq"
            // Preserve exact "h<status>-<errored>" format asserted by UICopyPolishTests.
            case let .header(s, errored, _): return "h\(s.rawValue)-\(errored)"
            case .watchedHeader: return "hwatched"
            case .externalHeader: return "hexternal"
            case .nativeHeader: return "hnative"
            case .commandsHeader: return "hcommands"
            case let .agent(a, _): return "a\(a.id):\(a.status)"
            case let .command(c, _): return "c:\(c.id.rawValue)"
            }
        }
    }

    private func entryRowID(_ entry: PaletteEntry) -> String {
        switch entry {
        case let .agent(a): return "a\(a.id):\(a.status)"
        case let .command(c): return "c:\(c.id.rawValue)"
        }
    }

    var items: [Item] {
        var out: [Item] = []
        var idx = 0

        if let hq = model.hqMatch {
            out.append(.hqHeader)
            out.append(.agent(hq, idx))
            idx += 1
        }
        for s in model.sections {
            out.append(.header(s.status, s.errored, s.agents.count))
            for a in s.agents {
                out.append(.agent(a, idx))
                idx += 1
            }
        }
        let watched = model.watchedMatches
        if !watched.isEmpty {
            out.append(.watchedHeader(watched.count))
            for a in watched {
                out.append(.agent(a, idx))
                idx += 1
            }
        }
        let external = model.externalMatches
        if !external.isEmpty {
            out.append(.externalHeader(external.count))
            for a in external {
                out.append(.agent(a, idx))
                idx += 1
            }
        }
        let native = model.nativeMatches
        if !native.isEmpty {
            out.append(.nativeHeader(native.count))
            for a in native {
                out.append(.agent(a, idx))
                idx += 1
            }
        }
        let cmds = model.commands
        if !cmds.isEmpty {
            out.append(.commandsHeader(cmds.count))
            for c in cmds {
                out.append(.command(c, idx))
                idx += 1
            }
        }
        return out
    }

    private func sectionHeader(_ st: Status, errored: Bool, count: Int) -> some View {
        let accent: Color? = errored
            ? Theme.Status.errored
            : (st == .waiting ? Theme.Status.waiting : nil)
        return customHeader(title: sectionTitle(st, errored: errored), count: count, accent: accent)
    }

    private func customHeader(title: String, count: Int, accent: Color?) -> some View {
        HStack(spacing: 6) {
            Text(title.uppercased())
                .font(.system(size: 10.5, weight: .bold))
                .kerning(0.6)
                .foregroundStyle(accent ?? p.fg3)
            Text("\(count)")
                .font(.system(size: 10, weight: .semibold, design: .monospaced))
                .foregroundStyle(p.fg3)
                .monospacedDigit()
            Spacer()
        }
        .padding(.horizontal, 12).padding(.top, 8).padding(.bottom, 4)
    }

    func sectionTitle(_ st: Status, errored: Bool = false) -> String {
        if errored { return l10n.tr("errored", "出错") }
        switch st {
        case .waiting: return l10n.tr("Needs you", "需要你")
        case .working: return l10n.tr("Working", "运行中")
        case .idle:    return l10n.tr("Idle", "空闲")
        case .running: return l10n.tr("Idle", "空闲")
        }
    }

    // MARK: agent row (feature parity with MenuView.AgentRowView)

    private func agentRow(_ a: Agent, _ i: Int) -> some View {
        let selected = i == model.selected
        let showReply = selected && !a.isNative && !a.paneID.isEmpty && a.state == .waiting
        return VStack(spacing: 0) {
            HStack(spacing: 11) {
                shortcutKeycap(index: i)
                rowAvatar(a)
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 5) {
                        Text(a.isSupervisor ? "HQ" : a.primary)
                            .font(.system(size: 14.5, weight: .semibold))
                            .foregroundStyle(p.fg)
                            .lineLimit(1)
                            .truncationMode(.tail)
                            .help(a.primary)
                        if a.isSupervisor {
                            neutralPill(l10n.tr("oversight", "全局"))
                        } else if a.watched {
                            neutralPill(l10n.tr("watched", "关注"))
                        } else if a.readableConversation {
                            neutralPill(l10n.tr("read", "可读"))
                        } else if a.isNative {
                            neutralPill(l10n.tr("native", "原生"))
                        }
                        if a.errored {
                            statusPill(l10n.tr("errored", "报错"), color: Theme.Status.errored)
                        } else if a.bg {
                            let n = a.bgCount > 1 ? "\(a.bgCount) " : ""
                            let allSubagents = !a.bgItems.isEmpty && a.bgItems.allSatisfy { $0.kind == "subagent" }
                            let suffix = allSubagents
                                ? l10n.tr(a.bgCount > 1 ? "subagents" : "subagent", "子代理运行中")
                                : l10n.tr("background", "后台运行中")
                            statusPill("⧗ " + n + suffix, color: Theme.Status.errored)
                        } else if a.latest {
                            statusPill(l10n.tr("latest", "最近完成"), color: Theme.Status.idle)
                        }
                        if a.detached {
                            neutralPill(l10n.tr("no window", "无窗口"))
                        }
                        Spacer(minLength: 0)
                    }
                    rowSubtitle(a)
                }
                Spacer(minLength: 8)
                Text(a.relativeTimeLabel)
                    .font(.system(size: 11, design: .monospaced))
                    .foregroundStyle(p.fg3)
                    .monospacedDigit()
                    .lineLimit(1)
                if selected {
                    actionBadge(primaryActionLabel(for: a))
                }
            }
            .padding(.horizontal, 10).padding(.vertical, 9)
            .contentShape(Rectangle())
            .onTapGesture { onJump(a) }

            if showReply {
                WaitingReplyView(
                    agent: a,
                    l10n: l10n,
                    onSend: { n in onSend(a, n) },
                    onJump: { onJump(a) },
                    showCollapseHint: false,
                    onOptionsLoaded: { opts in model.recordOptions(opts, for: a.paneID) })
                    .padding(.bottom, 4)
            }
        }
        .background(
            ZStack {
                if a.state == .waiting && !a.isNative { p.waitingRowTint }
                if selected { p.rowSelected }
            }
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        )
        .onHover { if $0 { model.select(i, followScroll: false) } }
    }

    @ViewBuilder private func rowAvatar(_ a: Agent) -> some View {
        if a.isSupervisor {
            HQMedallion(
                state: model.store.hqState,
                waitingCount: model.store.workerWaiting,
                size: Theme.Size.avatar,
                badgeBG: scheme == .dark ? Color(hex: 0x18181B) : Color(hex: 0xF6F6F8))
        } else if a.watched {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(scheme == .dark ? Color.white.opacity(0.08) : Color.black.opacity(0.05))
                .frame(width: Theme.Size.avatar, height: Theme.Size.avatar)
                .overlay(
                    Image(systemName: "eye")
                        .font(.system(size: 13))
                        .foregroundStyle(p.fg2)
                )
        } else {
            AgentAvatar(agent: a)
        }
    }

    @ViewBuilder private func rowSubtitle(_ a: Agent) -> some View {
        if a.isSupervisor {
            Text(hqHeadlineText)
                .font(.system(size: 12))
                .foregroundStyle(hqSubtitleColor)
                .lineLimit(1)
                .truncationMode(.tail)
        } else if a.errored, !a.errorText.isEmpty {
            HStack(spacing: 5) {
                if !a.paneID.isEmpty {
                    Text(a.paneID).font(Theme.Font.mono).foregroundStyle(p.fg3).fixedSize()
                }
                Text(a.errorText)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.Status.errored)
                    .lineLimit(1).truncationMode(.tail)
                    .help(a.errorText)
            }
        } else if a.bg, !a.bgText.isEmpty {
            HStack(spacing: 5) {
                if !a.paneID.isEmpty {
                    Text(a.paneID).font(Theme.Font.mono).foregroundStyle(p.fg3).fixedSize()
                }
                Text(a.bgText)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.Status.errored)
                    .lineLimit(1).truncationMode(.tail)
                    .help(a.bgText)
            }
        } else {
            Text(a.watched ? a.loc : a.secondary)
                .font(.system(size: 12))
                .foregroundStyle(p.fg2)
                .lineLimit(1)
                .truncationMode(.tail)
        }
    }

    private var hqHeadlineText: String {
        switch AgentStore.fleetHeadline(state: model.store.hqState, agents: model.store.agents) {
        case .call:
            return l10n.tr("HQ needs confirmation", "HQ 需要确认")
        case let .worker(name, others):
            return others > 0
                ? l10n.tr("\(name) needs attention · \(others) other\(others == 1 ? "" : "s") normal",
                          "\(name) 待处理 · 其余 \(others) 个正常")
                : l10n.tr("\(name) needs attention", "\(name) 待处理")
        case let .workers(n):
            return l10n.tr("\(n) sessions need attention", "\(n) 个会话待处理")
        case .resource:
            return l10n.tr("Machine under resource pressure", "机器资源紧张")
        case .allNormal:
            return l10n.tr("All normal · ⌘⏎ opens HQ Workspace", "都正常 · 按 ⌘⏎ 打开 HQ 工作台")
        }
    }

    private var hqSubtitleColor: Color {
        switch model.store.hqState {
        case .hqCall, .needsYou, .resource: return Theme.Status.waiting
        default: return p.fg2
        }
    }

    private func primaryActionLabel(for a: Agent) -> String {
        if a.readableConversation && !a.sessionID.isEmpty {
            return l10n.tr("⏎ open", "⏎ 查看")
        }
        return l10n.tr("⏎ jump", "⏎ 跳转")
    }

    // MARK: command row

    private func commandRow(_ cmd: PaletteCommand, _ i: Int) -> some View {
        let selected = i == model.selected
        return HStack(spacing: 11) {
            shortcutKeycap(index: i)
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(scheme == .dark ? Color.white.opacity(0.08) : Color.black.opacity(0.05))
                .frame(width: Theme.Size.avatar, height: Theme.Size.avatar)
                .overlay(
                    Image(systemName: cmd.symbol)
                        .font(.system(size: 14, weight: .medium))
                        .foregroundStyle(p.fg2)
                )
            VStack(alignment: .leading, spacing: 2) {
                Text(cmd.title(l10n))
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(p.fg)
                    .lineLimit(1)
                Text(cmd.subtitle(l10n))
                    .font(.system(size: 12))
                    .foregroundStyle(p.fg2)
                    .lineLimit(1)
                    .truncationMode(.tail)
            }
            Spacer(minLength: 8)
            if let sc = cmd.shortcut {
                Text(sc)
                    .font(.system(size: 11, design: .monospaced))
                    .foregroundStyle(p.fg3)
                    .padding(.horizontal, 5).padding(.vertical, 2)
                    .overlay(RoundedRectangle(cornerRadius: 4).stroke(p.divider, lineWidth: 0.5))
            }
            if selected {
                actionBadge(l10n.tr("⏎ run", "⏎ 执行"))
            }
        }
        .padding(.horizontal, 10).padding(.vertical, 9)
        .background(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .fill(selected ? p.rowSelected : .clear)
        )
        .contentShape(Rectangle())
        .onTapGesture { onCommand(cmd) }
        .onHover { if $0 { model.select(i, followScroll: false) } }
    }

    // MARK: small chrome helpers

    private func shortcutKeycap(index i: Int) -> some View {
        Group {
            if i < 9 {
                Text("⌘\(i + 1)")
                    .font(.system(size: 10, weight: .medium, design: .monospaced))
                    .foregroundStyle(p.fg3)
                    .padding(.horizontal, 4).padding(.vertical, 2)
                    .background(
                        RoundedRectangle(cornerRadius: 4, style: .continuous)
                            .fill(scheme == .dark ? Color.white.opacity(0.06) : Color.black.opacity(0.05))
                    )
            } else {
                Color.clear
            }
        }
        .frame(width: 28, alignment: .center)
    }

    private func actionBadge(_ text: String) -> some View {
        Text(text)
            .font(.system(size: 11.5, weight: .medium))
            .foregroundStyle(p.fg)
            .padding(.horizontal, 8).padding(.vertical, 4)
            .background(RoundedRectangle(cornerRadius: 6, style: .continuous).fill(p.fg.opacity(0.09)))
    }

    private func neutralPill(_ text: String) -> some View {
        Text(text)
            .font(.system(size: 9, weight: .semibold))
            .foregroundStyle(p.fg2)
            .padding(.horizontal, 5).padding(.vertical, 1.5)
            .background(RoundedRectangle(cornerRadius: 4).fill(p.fg.opacity(0.08)))
    }

    private func statusPill(_ text: String, color: Color) -> some View {
        Text(text)
            .font(.system(size: 9, weight: .semibold))
            .foregroundStyle(color)
            .padding(.horizontal, 5).padding(.vertical, 1.5)
            .background(RoundedRectangle(cornerRadius: 4).fill(color.opacity(0.16)))
    }

    // MARK: dynamic bottom bar

    private var bottomBar: some View {
        HStack(spacing: 12) {
            if let copied = model.copyToast {
                HStack(spacing: 5) {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.Status.idle)
                    Text(l10n.tr("Copied \(copied)", "已复制 \(copied)"))
                        .font(.system(size: 11, weight: .medium, design: .monospaced))
                        .foregroundStyle(Theme.Status.idle)
                }
            } else {
                kbd("↑↓/^NP " + l10n.tr("move", "选择"))
                kbd("⏎ " + primaryHintWord)
                if !model.activeWaitingReplyNumbers.isEmpty {
                    let maxN = model.activeWaitingReplyNumbers.max() ?? 1
                    kbd("1-\(maxN) " + l10n.tr("reply", "回应"))
                } else if let entry = model.selectedEntry, entry.supportsSecondary {
                    let label = entry.agent?.isSupervisor == true
                        ? l10n.tr("workspace", "工作台")
                        : l10n.tr("reader", "阅读")
                    kbd("⌘⏎ " + label)
                }
                if model.selectedEntry?.copyValue != nil {
                    kbd("⌘C " + l10n.tr("copy", "复制"))
                }
                if !model.isCommandMode {
                    kbd("> " + l10n.tr("commands", "指令"))
                }
            }
            Spacer(minLength: 8)
            kbd("gtmux \(appVersion)")
        }
        .padding(.horizontal, 16).padding(.vertical, 9)
        .background(scheme == .dark ? Color.white.opacity(0.04) : Color.black.opacity(0.03))
        .overlay(Rectangle().fill(p.divider).frame(height: 0.5), alignment: .top)
    }

    private var primaryHintWord: String {
        switch model.selectedEntry {
        case .command: return l10n.tr("run", "执行")
        case let .agent(a) where a.readableConversation && !a.sessionID.isEmpty:
            return l10n.tr("open", "查看")
        default:
            return l10n.tr("jump", "跳转")
        }
    }

    private func kbd(_ s: String) -> some View {
        Text(s).font(.system(size: 11, design: .monospaced)).foregroundStyle(p.fg3).lineLimit(1)
    }

    private var appVersion: String {
        Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "dev"
    }

    private var bg: Color {
        scheme == .dark ? Color(hex: 0x18181B, opacity: 0.88) : Color(hex: 0xF6F6F8, opacity: 0.92)
    }
}
