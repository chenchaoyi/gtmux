import AppKit
import Combine
import SwiftUI

/// A borderless floating panel that can become key (for the search and quick-reply fields).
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
            titleEn: "Settings", titleZh: "设置",
            subtitleEn: "Language, notifications, remote sharing, and updates",
            subtitleZh: "语言、通知、远程共享与更新设置",
            shortcut: nil,
            keywords: ["preferences", "settings", "config", "options", "偏好", "设置"]),
    ]

    static func emptyFleetDefaults() -> [PaletteCommand] {
        let wanted: [PaletteCommandID] = [.newSession, .restore, .hqWorkspace, .browsePanes, .preferences]
        return wanted.compactMap { id in all.first { $0.id == id } }
    }

    static func hqCommands() -> [PaletteCommand] {
        let wanted: [PaletteCommandID] = [.hqWorkspace, .hqBoard, .hqKnowledge, .hqUsage]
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

// MARK: - Scope slices (Tab / Shift+Tab and prefix filters)

enum PaletteScope: Int, CaseIterable, Equatable {
    case all
    case attention
    case working
    case hq

    func next(_ delta: Int) -> PaletteScope {
        let all = Self.allCases
        let idx = (rawValue + delta + all.count) % all.count
        return all[idx]
    }

    func title(_ l10n: L10n) -> String {
        switch self {
        case .all: return l10n.tr("All", "全部")
        case .attention: return l10n.tr("Attention", "需关注")
        case .working: return l10n.tr("Working", "运行中")
        case .hq: return "HQ"
        }
    }
}

// MARK: - Unified navigable entry

enum PaletteEntry: Identifiable, Equatable {
    case agent(Agent)
    case hqMatter(PaletteHQMatterItem)
    case hqProposal(HQProposal)
    case command(PaletteCommand)

    var id: String {
        switch self {
        case let .agent(a): return "agent:\(a.id)"
        case let .hqMatter(m): return "hqm:\(m.id)"
        case let .hqProposal(p): return "hqp:\(p.id)"
        case let .command(c): return "cmd:\(c.id.rawValue)"
        }
    }

    var agent: Agent? {
        if case let .agent(a) = self { return a }
        return nil
    }

    var hqMatter: PaletteHQMatterItem? {
        if case let .hqMatter(m) = self { return m }
        return nil
    }

    var hqProposal: HQProposal? {
        if case let .hqProposal(p) = self { return p }
        return nil
    }

    var command: PaletteCommand? {
        if case let .command(c) = self { return c }
        return nil
    }

    /// Secondary action availability for Cmd+Return.
    var supportsSecondary: Bool {
        switch self {
        case let .agent(a):
            return a.isSupervisor || (a.readableConversation && !a.sessionID.isEmpty)
        case let .hqMatter(m):
            return m.primaryLinkedPane != nil
        case .hqProposal, .command:
            return false
        }
    }

    /// Value copied on Cmd+C when no search text is selected.
    var copyValue: String? {
        switch self {
        case let .agent(a):
            if !a.paneID.isEmpty { return a.paneID }
            if !a.sessionID.isEmpty { return a.sessionID }
            if !a.loc.isEmpty { return a.loc }
            return nil
        case let .hqMatter(m):
            return m.primaryLinkedPane ?? m.matter.id
        case let .hqProposal(p):
            return p.id
        case .command:
            return nil
        }
    }
}

// MARK: - Pure keyboard router (unit-tested without real NSEvent)

enum CommandPaletteKeyRouter {
    struct KeyInput {
        let keyCode: UInt16
        let charactersIgnoringModifiers: String?
        var characters: String? = nil
        let modifiers: NSEvent.ModifierFlags
        let hasMarkedText: Bool
        let searchSelectionLength: Int
        let query: String
        let entryCount: Int
        let selectedWaitingPane: Bool
        let loadedReplyNumbers: Set<Int>
        var scope: PaletteScope = .all
        var quickReplyActive: Bool = false
        var selectedCanQuickReply: Bool = false
        var selectedProposal: Bool = false
        var selectedTmuxPane: Bool = false
        var selectedReviewableTmuxPane: Bool? = nil
        var hasReviewFlags: Bool = false
        var hasMRUTarget: Bool = false
    }

    enum KeyDecision: Equatable {
        case passThrough
        case move(Int)
        case moveSection(Int)
        case cycleScope(Int)
        case clearQuery
        case resetScope
        case hide
        case activatePrimary
        case activateSecondary
        case directActivate(Int)
        case copySelected
        case sendReply(Int)
        case togglePreview
        case toggleReviewFlag
        case clearAllReviewFlags
        case acceptProposal
        case dismissProposal
        case toggleQuickReply
        case exitQuickReply
        case submitQuickReply
        case jumpLastSession
    }

    static func route(_ input: KeyInput) -> KeyDecision {
        // Never intercept keys while an IME has active marked text (e.g. CJK composition).
        if input.hasMarkedText { return .passThrough }

        let mods = input.modifiers.intersection([.command, .option, .control, .shift])
        let chars = input.charactersIgnoringModifiers?.lowercased()

        // While the inline quick-reply bar is active, keep text editing completely native.
        if input.quickReplyActive {
            if input.keyCode == 53 { return .exitQuickReply }
            if (input.keyCode == 36 || input.keyCode == 76) && mods.isEmpty { return .submitQuickReply }
            if mods == .command, chars == "r" { return .toggleQuickReply }
            if mods == .command, chars == "\\" { return .togglePreview }
            return .passThrough
        }

        // Tab / Shift+Tab cycles panorama scope slices.
        if input.keyCode == 48 {
            if mods.isEmpty { return .cycleScope(1) }
            if mods == .shift { return .cycleScope(-1) }
            return .passThrough
        }

        // Ctrl+P / Ctrl+N navigation for terminal/tmux muscle memory.
        if mods == .control {
            if chars == "n" { return .move(1) }
            if chars == "p" { return .move(-1) }
        }

        switch input.keyCode {
        case 126: // up arrow (Option+Up jumps section)
            if mods == .option { return input.entryCount > 0 ? .moveSection(-1) : .passThrough }
            return mods.isEmpty ? .move(-1) : .passThrough
        case 125: // down arrow (Option+Down jumps section)
            if mods == .option { return input.entryCount > 0 ? .moveSection(1) : .passThrough }
            return mods.isEmpty ? .move(1) : .passThrough
        case 36, 76: // return / keypad enter
            if mods == .command { return input.entryCount > 0 ? .activateSecondary : .passThrough }
            if mods.isEmpty { return input.entryCount > 0 ? .activatePrimary : .passThrough }
            return .passThrough
        case 53: // escape: clear query -> reset non-default scope -> hide
            if !input.query.isEmpty { return .clearQuery }
            if input.scope != .all { return .resetScope }
            return .hide
        default:
            break
        }

        // Cmd+\ toggles dual-pane preview vs compact single-pane.
        if mods == .command, chars == "\\" {
            return .togglePreview
        }

        // Strict Cmd+1..9 direct jump (ignore if Shift/Option/Control are also held).
        if mods == .command, let s = input.charactersIgnoringModifiers,
           let n = Int(s), (1...9).contains(n) {
            return (n - 1) < input.entryCount ? .directActivate(n - 1) : .passThrough
        }

        // Safe Cmd+C copies the selected entry's pane/session/matter ID only when the
        // search box has no highlighted text selection.
        if mods == .command, chars == "c", input.searchSelectionLength == 0, input.entryCount > 0 {
            return .copySelected
        }

        // Cmd+U toggles Needs review on a reviewable worker tmux pane; Cmd+Shift+U clears all.
        let canToggleReview = input.selectedReviewableTmuxPane ?? input.selectedTmuxPane
        if mods == .command, chars == "u", canToggleReview {
            return .toggleReviewFlag
        }
        if mods == [.command, .shift], chars == "u", input.hasReviewFlags {
            return .clearAllReviewFlags
        }

        // Cmd+Y / Cmd+D approves or dismisses the selected HQ Proposal.
        if mods == .command, chars == "y", input.selectedProposal {
            return .acceptProposal
        }
        if mods == .command, chars == "d", input.selectedProposal {
            return .dismissProposal
        }

        // Cmd+R opens inline quick reply for the selected tmux pane.
        if mods == .command, chars == "r", input.selectedCanQuickReply {
            return .toggleQuickReply
        }

        // Cmd+L jumps directly to the previously visited live session (MRU toggle).
        if mods == .command, chars == "l", input.hasMRUTarget {
            return .jumpLastSession
        }

        // Option+1..9 sends an in-place reply when the selected row is a waiting tmux agent
        // and that exact numbered option has loaded. Unmodified digits 1..9 always pass through
        // to the focused search TextField so typing session numbers never sends a live reply.
        if mods == .option, input.selectedWaitingPane {
            let rawDigit = (input.charactersIgnoringModifiers?.isEmpty == false
                ? input.charactersIgnoringModifiers
                : nil) ?? input.characters
            if let s = rawDigit, let n = Int(s), (1...9).contains(n),
               input.loadedReplyNumbers.contains(n) {
                return .sendReply(n)
            }
        }

        return .passThrough
    }
}

// MARK: - Pure screen-relative layout geometry helpers (aligned with PanelMetrics)

enum PaletteLayout {
    static let dualPaneMinScreenWidth: CGFloat = 960
    static let minDualWidth: CGFloat = 820
    static let maxDualWidth: CGFloat = 1120
    static let dualWidthFraction: CGFloat = 0.62

    static let minSingleWidth: CGFloat = 560
    static let maxSingleWidth: CGFloat = 720
    static let singleWidthFraction: CGFloat = 0.50

    static let minListColumnWidth: CGFloat = 410
    static let maxListColumnWidth: CGFloat = 560
    static let listColumnFraction: CGFloat = 0.52

    static let topInsetFraction: CGFloat = 0.08
    static let screenMargin: CGFloat = 16
    static let bottomMargin: CGFloat = 24
    static let maxPanelHeightCap: CGFloat = 840
    static let maxPanelHeightFraction: CGFloat = 0.78
    static let minBodyCap: CGFloat = 220

    /// Legacy constant retained for reference; live sizing uses `panelWidth(...)`.
    static let panelWidth: CGFloat = 960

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

    static func canShowDualPane(visibleFrameWidth: CGFloat) -> Bool {
        visibleFrameWidth >= dualPaneMinScreenWidth
    }

    static func isDualPane(visibleFrameWidth: CGFloat, preferred: Bool) -> Bool {
        preferred && canShowDualPane(visibleFrameWidth: visibleFrameWidth)
    }

    /// Proportional panel width relative to target display's `visibleFrame.width`.
    static func panelWidth(visibleFrameWidth: CGFloat, dualPanePreferred: Bool) -> CGFloat {
        let usableMax = max(420, visibleFrameWidth - screenMargin * 2)
        if isDualPane(visibleFrameWidth: visibleFrameWidth, preferred: dualPanePreferred) {
            let scaled = round(visibleFrameWidth * dualWidthFraction)
            let clamped = min(max(scaled, minDualWidth), maxDualWidth)
            return min(clamped, usableMax)
        } else {
            let scaled = round(visibleFrameWidth * singleWidthFraction)
            let clamped = min(max(scaled, minSingleWidth), maxSingleWidth)
            return min(clamped, usableMax)
        }
    }

    static func listColumnWidth(panelWidth: CGFloat) -> CGFloat {
        let scaled = round(panelWidth * listColumnFraction)
        return min(max(scaled, minListColumnWidth), maxListColumnWidth)
    }

    static func maxPanelHeight(visibleScreenHeight: CGFloat) -> CGFloat {
        let topInset = max(24, round(visibleScreenHeight * topInsetFraction))
        let room = max(360, visibleScreenHeight - topInset - bottomMargin)
        let target = min(round(visibleScreenHeight * maxPanelHeightFraction), maxPanelHeightCap)
        return min(target, room)
    }

    /// Maximum scrolling body height given target display height and measured chrome.
    static func bodyCap(visibleScreenHeight: CGFloat, chrome: CGFloat) -> CGFloat {
        max(minBodyCap, maxPanelHeight(visibleScreenHeight: visibleScreenHeight) - chrome)
    }

    static func bodyHeight(
        content: CGFloat,
        chrome: CGFloat,
        visibleScreenHeight: CGFloat,
        dualPane: Bool,
        hasEntries: Bool
    ) -> CGFloat {
        if !hasEntries { return 120 }
        let cap = bodyCap(visibleScreenHeight: visibleScreenHeight, chrome: chrome)
        if dualPane {
            let previewFloor = min(cap, max(360, round(visibleScreenHeight * 0.44)))
            return min(max(content, previewFloor), cap)
        }
        return min(max(content, 44), cap)
    }

    static func listHeight(content: CGFloat, visibleScreenHeight: CGFloat) -> CGFloat {
        let cap = bodyCap(visibleScreenHeight: visibleScreenHeight, chrome: 132)
        return min(max(content, 44), cap)
    }

    /// Initial centered frame on the target display, ~8% down from the visible top edge.
    static func initialFrame(size: CGSize, visibleFrame: CGRect) -> CGRect {
        let x = round(visibleFrame.midX - size.width / 2)
        let topInset = max(24, round(visibleFrame.height * topInsetFraction))
        let idealTop = visibleFrame.maxY - topInset
        let y = round(idealTop - size.height)
        return clamp(CGRect(origin: CGPoint(x: x, y: y), size: size), to: visibleFrame)
    }

    /// Resize while pinning the panel's top edge (maxY) so the search box never shifts
    /// vertically while typing, filtering, or toggling the preview column.
    static func anchoredFrame(current: CGRect, newSize: CGSize, visibleFrame: CGRect) -> CGRect {
        let topY = current.maxY
        let x: CGFloat
        if abs(current.width - newSize.width) >= 1 {
            x = round(current.midX - newSize.width / 2)
        } else {
            x = current.origin.x
        }
        let origin = CGPoint(x: x, y: round(topY - newSize.height))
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

/// PaletteModel drives the Command Deck (DESIGN §4 B): menubar-aligned panorama ordering,
/// HQ Attention (Blocking + Proposals), Needs review parity, Tab/prefix scope slicing,
/// Pinyin-aware relevance ranking, smart initial focus, inline quick reply, and stable
/// selection across live refreshes.
final class PaletteModel: ObservableObject {
    static let dualPaneDefaultsKey = "commandPalette.dualPane"
    static let idleCollapseFleetThreshold = 10
    static let idleCollapsedLimit = 3

    @Published var query = ""
    @Published var scope: PaletteScope = .all
    @Published var selected = 0
    @Published var focusNonce = 0
    @Published var copyToast: String?
    @Published var idleExpanded = false
    @Published var quickReplyActive = false
    @Published var quickReplyDraft = ""
    @Published var quickReplyFocusNonce = 0
    @Published var dualPanePreferred: Bool {
        didSet {
            UserDefaults.standard.set(dualPanePreferred, forKey: Self.dualPaneDefaultsKey)
        }
    }

    @Published private(set) var scrollNonce = 0
    // Retained for backward-compatible unit assertions; ScrollViewReader triggers off `scrollNonce`.
    var followScroll = false
    private(set) var selectionMovedByUser = false
    private(set) var hoverSuppressAnchor: CGPoint?
    var mouseLocationProvider: () -> CGPoint = { NSEvent.mouseLocation }
    private(set) var isDirtyWhileHidden = false
    private(set) var selectedEntryID: String?
    @Published private(set) var loadedOptionsByPane: [String: Set<Int>] = [:]
    let store: AgentStore
    let context: PaletteContextStore
    let visibility: SurfaceVisibility
    private var cancellables: Set<AnyCancellable> = []

    init(
        store: AgentStore,
        context: PaletteContextStore? = nil,
        visibility: SurfaceVisibility = SurfaceVisibility(visible: true)
    ) {
        self.store = store
        self.context = context ?? PaletteContextStore()
        self.visibility = visibility
        if UserDefaults.standard.object(forKey: Self.dualPaneDefaultsKey) == nil {
            self.dualPanePreferred = true
        } else {
            self.dualPanePreferred = UserDefaults.standard.bool(forKey: Self.dualPaneDefaultsKey)
        }

        store.objectWillChange.sink { [weak self] in
            DispatchQueue.main.async {
                guard let self else { return }
                guard self.visibility.visible else {
                    self.isDirtyWhileHidden = true
                    return
                }
                self.syncSelection()
                self.objectWillChange.send()
            }
        }.store(in: &cancellables)

        self.context.objectWillChange.sink { [weak self] in
            DispatchQueue.main.async {
                guard let self else { return }
                guard self.visibility.visible else {
                    self.isDirtyWhileHidden = true
                    return
                }
                self.syncSelection()
                self.objectWillChange.send()
            }
        }.store(in: &cancellables)

        self.visibility.$visible.dropFirst().sink { [weak self] isVisible in
            guard let self, isVisible else { return }
            if self.isDirtyWhileHidden {
                self.isDirtyWhileHidden = false
                self.syncSelection()
                self.objectWillChange.send()
            }
        }.store(in: &cancellables)
    }

    var trimmedQuery: String { query.trimmingCharacters(in: .whitespaces) }

    /// Leading `>` puts the palette in command-only mode (Raycast / VS Code style).
    var isCommandMode: Bool { trimmedQuery.hasPrefix(">") }

    /// Leading `!` filters to Attention scope; leading `?` filters to HQ scope.
    var activePrefixScope: PaletteScope? {
        if trimmedQuery.hasPrefix("!") { return .attention }
        if trimmedQuery.hasPrefix("?") { return .hq }
        return nil
    }

    var effectiveScope: PaletteScope {
        activePrefixScope ?? scope
    }

    /// Query text with any leading mode prefix (`>`, `!`, `?`) stripped.
    var effectiveQuery: String {
        if isCommandMode || activePrefixScope != nil {
            return String(trimmedQuery.dropFirst()).trimmingCharacters(in: .whitespaces)
        }
        return trimmedQuery
    }

    var commandQuery: String {
        isCommandMode ? effectiveQuery : trimmedQuery
    }

    var shouldCollapseIdleTail: Bool {
        trimmedQuery.isEmpty && effectiveScope == .all && !idleExpanded
            && store.agents.count > Self.idleCollapseFleetThreshold
    }

    // MARK: - Section data (aligned 100% with MenuView ordering)

    var hqMatch: Agent? {
        guard !isCommandMode, effectiveScope == .all || effectiveScope == .hq else { return nil }
        return store.matchingSupervisor(query: effectiveQuery)
    }

    var blockingMatterMatches: [PaletteHQMatterItem] {
        guard !isCommandMode, effectiveScope == .all || effectiveScope == .attention || effectiveScope == .hq else {
            return []
        }
        let all = context.blockingMatters
        let q = effectiveQuery
        if q.isEmpty { return all }
        let scored = all.enumerated().compactMap { (idx, item) -> (PaletteHQMatterItem, Int, Int)? in
            let score = AgentStore.textSearchScore(
                primary: [item.matter.title],
                keywords: [item.subtitle, item.matter.userInput?.why ?? "", item.matter.userInput?.impact ?? ""]
                    + item.linkedPaneIDs + item.linkedWorkerNames + ["hq", "blocking", "待决"],
                query: q
            )
            return score > 0 ? (item, score, idx) : nil
        }
        return scored.sorted { l, r in
            if l.1 != r.1 { return l.1 > r.1 }
            return l.2 < r.2
        }.map(\.0)
    }

    var proposalMatches: [HQProposal] {
        guard !isCommandMode, effectiveScope == .all || effectiveScope == .attention || effectiveScope == .hq else {
            return []
        }
        let all = context.activeProposals
        let q = effectiveQuery
        if q.isEmpty { return all }
        let scored = all.enumerated().compactMap { (idx, prop) -> (HQProposal, Int, Int)? in
            let score = AgentStore.textSearchScore(
                primary: [prop.summary],
                keywords: [prop.whyNow, prop.proposedAction, prop.project ?? "", prop.category, "hq", "proposal", "建议"],
                query: q
            )
            return score > 0 ? (prop, score, idx) : nil
        }
        return scored.sorted { l, r in
            if l.1 != r.1 { return l.1 > r.1 }
            return l.2 < r.2
        }.map(\.0)
    }

    /// Radar agent sections in exact MenuView order:
    /// Waiting -> Errored -> Working -> Idle (unread rows float to top of Idle and stay
    /// above any collapsed Idle tail).
    var sections: [(status: Status, errored: Bool, agents: [Agent], hiddenIdleCount: Int)] {
        if isCommandMode || effectiveScope == .hq { return [] }
        let q = effectiveQuery
        let raw = store.radarSections(query: "")
        var out: [(Status, Bool, [Agent], Int)] = []
        for sec in raw {
            var scopedAgents = sec.agents
            switch effectiveScope {
            case .attention:
                if sec.status == .waiting || sec.errored {
                    break
                } else if sec.status == .idle && !sec.errored {
                    scopedAgents = scopedAgents.filter(\.needsReview)
                } else {
                    continue
                }
            case .working:
                guard sec.status == .working else { continue }
            case .all, .hq:
                break
            }
            let filtered = q.isEmpty ? scopedAgents : scopedAgents.filter { store.matches($0, q) }
            guard !filtered.isEmpty else { continue }
            let ranked = store.rankBySearch(filtered, query: q)
            let isNormalIdle = sec.status == .idle && !sec.errored
            if isNormalIdle && shouldCollapseIdleTail {
                let unreadCount = ranked.filter(\.needsReview).count
                let visibleLimit = max(Self.idleCollapsedLimit, unreadCount)
                if ranked.count > visibleLimit {
                    let visible = Array(ranked.prefix(visibleLimit))
                    let hidden = ranked.count - visible.count
                    out.append((sec.status, sec.errored, visible, hidden))
                    continue
                }
            }
            out.append((sec.status, sec.errored, ranked, 0))
        }
        return out
    }

    var watchedMatches: [Agent] {
        guard !isCommandMode, effectiveScope == .all || effectiveScope == .working else { return [] }
        return store.rankBySearch(store.watchedPanes(query: effectiveQuery), query: effectiveQuery)
    }

    /// Non-desktop native sessions ("Elsewhere / 不在 tmux") — ordered BEFORE External to match MenuView.
    var nativeMatches: [Agent] {
        guard !isCommandMode, effectiveScope == .all else { return [] }
        return store.rankBySearch(store.nativeSessions(query: effectiveQuery, desktop: false), query: effectiveQuery)
    }

    /// Desktop native sessions ("External sessions / 外部会话") — ordered AFTER Elsewhere to match MenuView.
    var externalMatches: [Agent] {
        guard !isCommandMode, effectiveScope == .all else { return [] }
        return store.rankBySearch(store.nativeSessions(query: effectiveQuery, desktop: true), query: effectiveQuery)
    }

    /// Matching agents in exact visual order (kept as [Agent] for compatibility).
    var results: [Agent] {
        if isCommandMode { return [] }
        var out: [Agent] = []
        if let hq = hqMatch { out.append(hq) }
        out.append(contentsOf: sections.flatMap { $0.agents })
        out.append(contentsOf: watchedMatches)
        out.append(contentsOf: nativeMatches)
        out.append(contentsOf: externalMatches)
        return out
    }

    /// Built-in quick commands shown in `>` mode, non-empty search, `.hq` scope, or empty fleet fallback.
    var commands: [PaletteCommand] {
        if isCommandMode {
            return PaletteCommand.matching(query: commandQuery)
        }
        if !effectiveQuery.isEmpty {
            return PaletteCommand.matching(query: effectiveQuery)
        }
        if effectiveScope == .hq {
            return PaletteCommand.hqCommands()
        }
        if store.agents.isEmpty && context.hqAttentionCount == 0 && effectiveScope == .all {
            return PaletteCommand.emptyFleetDefaults()
        }
        return []
    }

    /// Full flattened navigable entry list in exact MenuView-aligned display order.
    var entries: [PaletteEntry] {
        var out: [PaletteEntry] = []
        if let hq = hqMatch { out.append(.agent(hq)) }
        out.append(contentsOf: blockingMatterMatches.map { .hqMatter($0) })
        out.append(contentsOf: proposalMatches.map { .hqProposal($0) })
        for sec in sections {
            out.append(contentsOf: sec.agents.map { .agent($0) })
        }
        out.append(contentsOf: watchedMatches.map { .agent($0) })
        out.append(contentsOf: nativeMatches.map { .agent($0) })
        out.append(contentsOf: externalMatches.map { .agent($0) })
        out.append(contentsOf: commands.map { .command($0) })
        return out
    }

    /// Starting entry index of every visible section, powering `⌥↑` / `⌥↓` section jumping.
    var sectionStartIndices: [Int] {
        var starts: [Int] = []
        var idx = 0
        if hqMatch != nil {
            starts.append(idx)
            idx += 1
        }
        let hqItemsCount = blockingMatterMatches.count + proposalMatches.count
        if hqItemsCount > 0 {
            starts.append(idx)
            idx += hqItemsCount
        }
        for sec in sections where !sec.agents.isEmpty {
            starts.append(idx)
            idx += sec.agents.count
        }
        if !watchedMatches.isEmpty {
            starts.append(idx)
            idx += watchedMatches.count
        }
        if !nativeMatches.isEmpty {
            starts.append(idx)
            idx += nativeMatches.count
        }
        if !externalMatches.isEmpty {
            starts.append(idx)
            idx += externalMatches.count
        }
        if !commands.isEmpty {
            starts.append(idx)
            idx += commands.count
        }
        return starts
    }

    // MARK: - Panorama counts for top scope bar

    var attentionCount: Int {
        let agentsNeed = store.agents.filter { a in
            !a.isSupervisor && !a.watched && !a.isNative
                && (a.state == .waiting || a.errored || a.needsReview)
        }.count
        return agentsNeed + context.hqAttentionCount
    }

    var needsReviewCount: Int {
        store.agents.filter { !$0.isSupervisor && !$0.watched && !$0.isNative && $0.needsReview }.count
    }

    var workingCount: Int {
        store.working + store.watchedPanes(query: "").count
    }

    var totalAllCount: Int {
        store.agents.count + context.hqAttentionCount
    }

    // MARK: - Selection & capabilities

    var selectedEntry: PaletteEntry? {
        let all = entries
        guard selected >= 0, selected < all.count else { return nil }
        return all[selected]
    }

    static func isReviewableTmuxAgent(_ a: Agent) -> Bool {
        !a.isNative && !a.paneID.isEmpty && !a.watched && !a.isSupervisor
    }

    var isSelectedWaitingTmuxAgent: Bool {
        guard case let .agent(a) = selectedEntry else { return false }
        return !a.isNative && !a.paneID.isEmpty && !a.watched && a.state == .waiting
    }

    var isSelectedTmuxAgent: Bool {
        guard case let .agent(a) = selectedEntry else { return false }
        return !a.isNative && !a.paneID.isEmpty
    }

    var isSelectedQuickReplyTmuxAgent: Bool {
        guard case let .agent(a) = selectedEntry else { return false }
        return !a.isNative && !a.paneID.isEmpty && !a.watched
    }

    var isSelectedReviewableTmuxAgent: Bool {
        guard case let .agent(a) = selectedEntry else { return false }
        return Self.isReviewableTmuxAgent(a)
    }

    var isSelectedProposal: Bool {
        if case .hqProposal = selectedEntry { return true }
        return false
    }

    var activeWaitingReplyNumbers: Set<Int> {
        guard case let .agent(a) = selectedEntry,
              !a.isNative, !a.paneID.isEmpty, !a.watched, a.state == .waiting else { return [] }
        return loadedOptionsByPane[a.paneID] ?? []
    }

    func select(_ index: Int, followScroll: Bool, userInitiated: Bool = false) {
        let all = entries
        guard !all.isEmpty else {
            selected = 0
            selectedEntryID = nil
            quickReplyActive = false
            return
        }
        let clamped = max(0, min(all.count - 1, index))
        self.followScroll = followScroll
        if followScroll {
            hoverSuppressAnchor = mouseLocationProvider()
            scrollNonce &+= 1
        }
        if userInitiated {
            selectionMovedByUser = true
        }
        if selectedEntryID != all[clamped].id {
            quickReplyActive = false
        }
        selected = clamped
        selectedEntryID = all[clamped].id
    }

    /// Selects a row from mouse hover, ignoring stationary `.onHover(true)` callbacks fired when
    /// keyboard scrolling moves rows underneath an unmoved pointer (`< 1pt` travel).
    func selectByHover(_ index: Int) {
        let currentMouse = mouseLocationProvider()
        if let anchor = hoverSuppressAnchor {
            if hypot(currentMouse.x - anchor.x, currentMouse.y - anchor.y) < 1.0 {
                return
            }
            hoverSuppressAnchor = nil
        }
        select(index, followScroll: false, userInitiated: true)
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
        selectionMovedByUser = true
        hoverSuppressAnchor = mouseLocationProvider()
        scrollNonce &+= 1
        quickReplyActive = false
        let next = (selected + delta + n) % n
        selected = next
        selectedEntryID = all[next].id
    }

    /// Jump to the first entry of the next (`+1`) or previous (`-1`) section with wrap-around.
    func moveSection(_ delta: Int) {
        let starts = sectionStartIndices
        guard !starts.isEmpty else { return }
        let target: Int
        if delta > 0 {
            target = starts.first(where: { $0 > selected }) ?? starts[0]
        } else {
            target = starts.last(where: { $0 < selected }) ?? starts[starts.count - 1]
        }
        select(target, followScroll: true, userInitiated: true)
    }

    func setScope(_ newScope: PaletteScope) {
        if isCommandMode || activePrefixScope != nil {
            query = effectiveQuery
        }
        scope = newScope
        quickReplyActive = false
        selectionMovedByUser = true
        if newScope == .all && trimmedQuery.isEmpty {
            selectSmartInitial()
            selectionMovedByUser = true
        } else {
            select(0, followScroll: true, userInitiated: true)
        }
    }

    func cycleScope(_ delta: Int) {
        setScope(scope.next(delta))
    }

    /// Smart initial focus: lands on the highest-priority actionable entry so
    /// `⌘⌥G` -> `⏎` jumps straight to what needs you most.
    func selectSmartInitial() {
        let all = entries
        guard !all.isEmpty else {
            selected = 0
            selectedEntryID = nil
            return
        }

        let targetIdx: Int =
            all.firstIndex { if case let .agent(a) = $0 { return !a.isSupervisor && !a.isNative && !a.watched && a.state == .waiting }; return false }
            ?? all.firstIndex { if case .hqMatter = $0 { return true }; return false }
            ?? all.firstIndex { if case let .agent(a) = $0 { return !a.isSupervisor && !a.isNative && !a.watched && a.errored }; return false }
            ?? all.firstIndex { if case let .agent(a) = $0 { return !a.isSupervisor && !a.isNative && !a.watched && a.needsReview }; return false }
            ?? all.firstIndex { if case .hqProposal = $0 { return true }; return false }
            ?? all.firstIndex { if case let .agent(a) = $0 { return !a.isSupervisor && !a.isNative && !a.watched && a.state == .working }; return false }
            ?? all.firstIndex { if case let .agent(a) = $0 { return a.isSupervisor }; return false }
            ?? 0

        followScroll = true
        hoverSuppressAnchor = mouseLocationProvider()
        scrollNonce &+= 1
        selected = targetIdx
        selectedEntryID = all[targetIdx].id
    }

    func toggleQuickReply() {
        guard isSelectedQuickReplyTmuxAgent else {
            quickReplyActive = false
            return
        }
        quickReplyActive.toggle()
        if quickReplyActive {
            quickReplyFocusNonce &+= 1
        } else {
            quickReplyDraft = ""
            focusNonce &+= 1
        }
    }

    func exitQuickReply() {
        quickReplyActive = false
        quickReplyDraft = ""
        focusNonce &+= 1
    }

    /// Keep selection pinned to the same entry ID across live store refreshes,
    /// clamping cleanly if the previously selected entry disappeared.
    func syncSelection() {
        let all = entries
        guard !all.isEmpty else {
            selected = 0
            selectedEntryID = nil
            quickReplyActive = false
            return
        }
        if let id = selectedEntryID, let idx = all.firstIndex(where: { $0.id == id }) {
            if selected != idx { selected = idx }
        } else {
            let clamped = max(0, min(all.count - 1, selected))
            selected = clamped
            selectedEntryID = all[clamped].id
            quickReplyActive = false
        }
    }

    func onQueryChanged() {
        quickReplyActive = false
        if !trimmedQuery.isEmpty {
            selectionMovedByUser = true
        }
        if trimmedQuery.isEmpty && scope == .all {
            selectSmartInitial()
        } else {
            select(0, followScroll: true)
        }
    }

    func recordOptions(_ options: [ReplyOption], for paneID: String) {
        guard !paneID.isEmpty else { return }
        loadedOptionsByPane[paneID] = Set(options.map(\.n))
    }

    func reset() {
        isDirtyWhileHidden = false
        query = ""
        scope = .all
        idleExpanded = false
        quickReplyActive = false
        quickReplyDraft = ""
        loadedOptionsByPane.removeAll()
        copyToast = nil
        selectSmartInitial()
        selectionMovedByUser = false
        focusNonce &+= 1
    }
}

// MARK: - Controller

/// CommandPaletteController owns the screen-centered responsive Command Deck
/// (DESIGN §4 B), summoned by the global hotkey `⌘⌥G`.
final class CommandPaletteController {
    static let shared = CommandPaletteController()

    private var panel: KeyablePanel?
    private var model: PaletteModel?
    private let contextStore = PaletteContextStore()
    private let visibility = SurfaceVisibility(visible: false)
    private var mru = PaletteMRUHistory()
    private var monitor: Any?
    private var resignObserver: Any?
    private var toastResetWork: DispatchWorkItem?

    private var jump: ((Agent) -> Void)?
    private var secondary: ((Agent) -> Void)?
    private var send: ((Agent, Int) -> Void)?
    private var sendText: ((Agent, String) -> Void)?
    private var runCommand: ((PaletteCommandID) -> Void)?
    private var openHQMatter: ((HQMatter) -> Void)?
    private var openHQWorkspace: (() -> Void)?
    private var jumpPaneID: ((String) -> Void)?
    private var toggleReview: ((Agent) -> Void)?
    private var clearAllReview: (() -> Void)?
    private var unwatch: ((Agent) -> Void)?

    private var currentVisibleFrame: CGRect = NSScreen.main.map(ScreenshotLayout.safeVisibleFrame(for:))
        ?? CGRect(x: 0, y: 0, width: 1440, height: 900)
    private var currentL10n: L10n = .shared

    func toggle(
        store: AgentStore,
        l10n: L10n,
        onJump: @escaping (Agent) -> Void,
        onSecondary: ((Agent) -> Void)? = nil,
        onSend: @escaping (Agent, Int) -> Void = { _, _ in },
        onSendText: @escaping (Agent, String) -> Void = { _, _ in },
        onCommand: @escaping (PaletteCommandID) -> Void = { _ in },
        onOpenHQMatter: @escaping (HQMatter) -> Void = { _ in },
        onOpenHQWorkspace: (() -> Void)? = nil,
        onJumpPaneID: @escaping (String) -> Void = { _ in },
        onToggleReview: @escaping (Agent) -> Void = { _ in },
        onClearAllReview: @escaping () -> Void = {},
        onUnwatch: ((Agent) -> Void)? = nil
    ) {
        self.jump = onJump
        self.secondary = onSecondary ?? onJump
        self.send = onSend
        self.sendText = onSendText
        self.runCommand = onCommand
        self.openHQMatter = onOpenHQMatter
        self.openHQWorkspace = onOpenHQWorkspace
        self.jumpPaneID = onJumpPaneID
        self.toggleReview = onToggleReview
        self.clearAllReview = onClearAllReview
        self.unwatch = onUnwatch
        self.currentL10n = l10n

        if let panel, panel.isVisible { hide(); return }

        let target = resolveTargetScreen()
        if let target {
            currentVisibleFrame = ScreenshotLayout.safeVisibleFrame(for: target)
        }
        if panel == nil { build(store: store, l10n: l10n) }
        guard let panel = panel else { return }

        visibility.setVisible(true)
        store.refresh()
        contextStore.startVisiblePolling()
        model?.reset()
        sizeAndPlaceInitial(panel, visibleFrame: currentVisibleFrame)
        installMonitor()
        NSApp.activate(ignoringOtherApps: true)
        panel.makeKeyAndOrderFront(nil)
        DispatchQueue.main.async { [weak self] in
            self?.model?.focusNonce &+= 1
        }
        dbg("palette shown visible=\(panel.isVisible) key=\(panel.isKeyWindow) frame=\(panel.frame)")
    }

    private func resolveTargetScreen() -> NSScreen? {
        let screens = NSScreen.screens
        let boxes = screens.map {
            PaletteLayout.ScreenBox(frame: $0.frame, visibleFrame: ScreenshotLayout.safeVisibleFrame(for: $0))
        }
        let mainIdx = NSScreen.main.flatMap { main in screens.firstIndex(where: { $0 == main }) }
        guard let idx = PaletteLayout.targetScreenIndex(
            mouseLocation: NSEvent.mouseLocation, screens: boxes, mainIndex: mainIdx) else {
            return NSScreen.main
        }
        return screens[idx]
    }

    private var activeVisibleFrame: CGRect {
        if let panel, panel.isVisible, let screen = panel.screen {
            let safe = ScreenshotLayout.safeVisibleFrame(for: screen)
            currentVisibleFrame = safe
            return safe
        }
        return currentVisibleFrame
    }

    private var currentPanelWidth: CGFloat {
        PaletteLayout.panelWidth(
            visibleFrameWidth: activeVisibleFrame.width,
            dualPanePreferred: model?.dualPanePreferred ?? true)
    }

    private func sizeAndPlaceInitial(_ panel: NSPanel, visibleFrame: CGRect) {
        guard let host = panel.contentViewController else { return }
        host.view.layoutSubtreeIfNeeded()
        var s = host.view.fittingSize
        s.width = PaletteLayout.panelWidth(
            visibleFrameWidth: visibleFrame.width,
            dualPanePreferred: model?.dualPanePreferred ?? true
        )
        let maxH = PaletteLayout.maxPanelHeight(visibleScreenHeight: visibleFrame.height)
        if s.height < 180 { s.height = min(460, maxH) }
        s.height = min(s.height, maxH)
        let frame = PaletteLayout.initialFrame(size: s, visibleFrame: visibleFrame)
        panel.setFrame(frame, display: true)
    }

    private func updateAnchoredSize(width: CGFloat, height: CGFloat) {
        guard let panel = panel, panel.isVisible, height >= 80 else { return }
        let vf = panel.screen.map(ScreenshotLayout.safeVisibleFrame(for:)) ?? currentVisibleFrame
        currentVisibleFrame = vf
        let maxH = PaletteLayout.maxPanelHeight(visibleScreenHeight: vf.height)
        let newSize = NSSize(width: round(width), height: min(round(height), maxH))
        guard abs(panel.frame.height - newSize.height) >= 1 || abs(panel.frame.width - newSize.width) >= 1 else { return }
        let next = PaletteLayout.anchoredFrame(
            current: panel.frame, newSize: newSize, visibleFrame: vf)
        panel.setFrame(next, display: true)
    }

    private func build(store: AgentStore, l10n: L10n) {
        let model = PaletteModel(store: store, context: contextStore, visibility: visibility)
        self.model = model
        let view = CommandPaletteView(
            model: model,
            context: contextStore,
            l10n: l10n,
            visibility: visibility,
            visibleScreenFrame: { [weak self] in self?.activeVisibleFrame ?? CGRect(x: 0, y: 0, width: 1440, height: 900) },
            onJump: { [weak self] a in self?.activatePrimary(.agent(a)) },
            onSecondary: { [weak self] a in self?.activateSecondary(.agent(a)) },
            onSend: { [weak self] a, n in
                self?.mru.record(a.id)
                self?.send?(a, n)
                self?.hide()
            },
            onSendText: { [weak self] a, text in self?.deliverQuickReply(a, text: text) },
            onCommand: { [weak self] cmd in self?.activatePrimary(.command(cmd)) },
            onOpenHQMatter: { [weak self] m in self?.hide(); self?.openHQMatter?(m) },
            onOpenHQWorkspace: { [weak self] in self?.hide(); self?.showHQProposalOverview() },
            onJumpPaneID: { [weak self] pane in self?.hide(); self?.jumpPaneID?(pane) },
            onActProposal: { [weak self] prop, action in
                guard let self else { return }
                self.contextStore.actOnProposal(prop, action: action, l10n: self.currentL10n)
            },
            onToggleReview: { [weak self] a in self?.performToggleReview(a) },
            onClearAllReview: { [weak self] in self?.performClearAllReview() },
            onUnwatch: { [weak self] a in self?.performUnwatch(a) },
            onSizeChange: { [weak self] w, h in self?.updateAnchoredSize(width: w, height: h) })
        let initW = PaletteLayout.panelWidth(visibleFrameWidth: currentVisibleFrame.width, dualPanePreferred: model.dualPanePreferred)
        let panel = KeyablePanel(
            contentRect: NSRect(x: 0, y: 0, width: initW, height: 480),
            styleMask: [.borderless, .fullSizeContentView], backing: .buffered, defer: false)
        let host = NSHostingController(rootView: view)
        panel.contentViewController = host
        panel.isFloatingPanel = true
        panel.level = .floating
        panel.backgroundColor = .clear
        panel.isOpaque = false
        panel.hasShadow = true
        panel.hidesOnDeactivate = false
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .transient]
        panel.isMovableByWindowBackground = true
        self.panel = panel

        resignObserver = NotificationCenter.default.addObserver(
            forName: NSWindow.didResignKeyNotification, object: panel, queue: .main
        ) { [weak self] _ in self?.hide() }
    }

    private func activatePrimary(_ entry: PaletteEntry) {
        switch entry {
        case let .agent(a):
            mru.record(a.id)
            hide()
            jump?(a)
        case let .hqMatter(item):
            hide()
            openHQMatter?(item.matter)
        case .hqProposal:
            hide()
            showHQProposalOverview()
        case let .command(c):
            hide()
            runCommand?(c.id)
        }
    }

    private func activateSecondary(_ entry: PaletteEntry) {
        switch entry {
        case let .agent(a):
            mru.record(a.id)
            hide()
            secondary?(a)
        case let .hqMatter(item):
            if let pane = item.primaryLinkedPane {
                hide()
                jumpPaneID?(pane)
            } else {
                hide()
                openHQMatter?(item.matter)
            }
        case .hqProposal:
            hide()
            showHQProposalOverview()
        case let .command(c):
            hide()
            runCommand?(c.id)
        }
    }

    private func showHQProposalOverview() {
        if let openHQWorkspace {
            openHQWorkspace()
        } else {
            let l10n = currentL10n
            Task { @MainActor in
                HQWorkspaceController.shared.show(l10n: l10n, selection: .overview)
            }
        }
    }

    private func deliverQuickReply(_ agent: Agent, text: String) {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        mru.record(agent.id)
        sendText?(agent, trimmed)
        model?.quickReplyDraft = ""
        model?.quickReplyActive = false
        hide()
    }

    private func performToggleReview(_ agent: Agent) {
        guard PaletteModel.isReviewableTmuxAgent(agent) else { return }
        toggleReview?(agent)
        showToast(agent.needsReview
            ? currentL10n.tr("Cleared review flag", "已清除待回看")
            : currentL10n.tr("Marked for review", "已标记待回看"))
    }

    private func performClearAllReview() {
        clearAllReview?()
        showToast(currentL10n.tr("Cleared all review flags", "已清空全部待回看"))
    }

    private func performUnwatch(_ agent: Agent) {
        guard agent.watched, !agent.paneID.isEmpty else { return }
        if let unwatch {
            unwatch(agent)
        } else {
            GtmuxCLI.spawn(["panes", "unwatch", agent.paneID])
            let store = model?.store
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) {
                store?.refresh()
            }
        }
        showToast(currentL10n.tr("Stopped watching \(agent.paneID)", "已取消关注 \(agent.paneID)"))
    }

    private func jumpLastSession() {
        guard let model = model else { return }
        let currentSelectedAgentID = model.selectedEntry?.agent?.id
        guard let target = mru.targetForPalette(
            selectedAgentID: currentSelectedAgentID,
            selectionMovedByUser: model.selectionMovedByUser,
            among: model.store.agents
        ) else {
            return
        }
        activatePrimary(.agent(target))
    }

    private func copySelected() {
        guard let model = model, let entry = model.selectedEntry,
              let value = entry.copyValue, !value.isEmpty else { return }
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(value, forType: .string)
        showToast(currentL10n.tr("Copied \(value)", "已复制 \(value)"))
    }

    private func showToast(_ message: String) {
        model?.copyToast = message
        toastResetWork?.cancel()
        let work = DispatchWorkItem { [weak self] in self?.model?.copyToast = nil }
        toastResetWork = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.6, execute: work)
    }

    private func hide() {
        toastResetWork?.cancel()
        toastResetWork = nil
        contextStore.cancel()
        model?.quickReplyActive = false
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
            let mruTarget = self.mru.targetForPalette(
                selectedAgentID: model.selectedEntry?.agent?.id,
                selectionMovedByUser: model.selectionMovedByUser,
                among: model.store.agents
            )

            let input = CommandPaletteKeyRouter.KeyInput(
                keyCode: event.keyCode,
                charactersIgnoringModifiers: event.charactersIgnoringModifiers,
                characters: event.characters,
                modifiers: event.modifierFlags,
                hasMarkedText: hasMarked,
                searchSelectionLength: selectionLen,
                query: model.query,
                entryCount: all.count,
                selectedWaitingPane: model.isSelectedWaitingTmuxAgent,
                loadedReplyNumbers: model.activeWaitingReplyNumbers,
                scope: model.scope,
                quickReplyActive: model.quickReplyActive,
                selectedCanQuickReply: model.isSelectedQuickReplyTmuxAgent,
                selectedProposal: model.isSelectedProposal,
                selectedTmuxPane: model.isSelectedTmuxAgent,
                selectedReviewableTmuxPane: model.isSelectedReviewableTmuxAgent,
                hasReviewFlags: model.needsReviewCount > 0,
                hasMRUTarget: mruTarget != nil
            )

            switch CommandPaletteKeyRouter.route(input) {
            case .passThrough:
                return event
            case let .move(delta):
                model.move(delta)
                return nil
            case let .moveSection(delta):
                model.moveSection(delta)
                return nil
            case let .cycleScope(delta):
                model.cycleScope(delta)
                return nil
            case .clearQuery:
                model.query = ""
                model.onQueryChanged()
                return nil
            case .resetScope:
                model.setScope(.all)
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
                    self.mru.record(a.id)
                    self.send?(a, n)
                    self.hide()
                }
                return nil
            case .togglePreview:
                model.dualPanePreferred.toggle()
                return nil
            case .toggleReviewFlag:
                if case let .agent(a) = model.selectedEntry {
                    self.performToggleReview(a)
                }
                return nil
            case .clearAllReviewFlags:
                self.performClearAllReview()
                return nil
            case .acceptProposal:
                if case let .hqProposal(p) = model.selectedEntry {
                    self.contextStore.actOnProposal(p, action: "approve", l10n: self.currentL10n)
                }
                return nil
            case .dismissProposal:
                if case let .hqProposal(p) = model.selectedEntry {
                    self.contextStore.actOnProposal(p, action: "dismiss", l10n: self.currentL10n)
                }
                return nil
            case .toggleQuickReply:
                if model.isSelectedQuickReplyTmuxAgent {
                    if !model.dualPanePreferred && PaletteLayout.canShowDualPane(visibleFrameWidth: self.activeVisibleFrame.width) {
                        model.dualPanePreferred = true
                    }
                    model.toggleQuickReply()
                }
                return nil
            case .exitQuickReply:
                model.exitQuickReply()
                return nil
            case .submitQuickReply:
                if case let .agent(a) = model.selectedEntry {
                    self.deliverQuickReply(a, text: model.quickReplyDraft)
                }
                return nil
            case .jumpLastSession:
                self.jumpLastSession()
                return nil
            }
        }
    }
}

// MARK: - View (Responsive Dual-Pane Command Deck)

private struct PaletteRootHeight: PreferenceKey {
    static var defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        value = max(value, nextValue())
    }
}

struct CommandPaletteView: View {
    @ObservedObject var model: PaletteModel
    @ObservedObject var context: PaletteContextStore
    @ObservedObject var l10n: L10n
    var visibility: SurfaceVisibility = .inactive
    var visibleScreenFrame: () -> CGRect = { NSScreen.main?.visibleFrame ?? CGRect(x: 0, y: 0, width: 1440, height: 900) }
    var onJump: (Agent) -> Void
    var onSecondary: (Agent) -> Void = { _ in }
    var onSend: (Agent, Int) -> Void = { _, _ in }
    var onSendText: (Agent, String) -> Void = { _, _ in }
    var onCommand: (PaletteCommand) -> Void = { _ in }
    var onOpenHQMatter: (HQMatter) -> Void = { _ in }
    var onOpenHQWorkspace: () -> Void = {}
    var onJumpPaneID: (String) -> Void = { _ in }
    var onActProposal: (HQProposal, String) -> Void = { _, _ in }
    var onToggleReview: (Agent) -> Void = { _ in }
    var onClearAllReview: () -> Void = {}
    var onUnwatch: (Agent) -> Void = { _ in }
    var onSizeChange: (CGFloat, CGFloat) -> Void = { _, _ in }

    @Environment(\.colorScheme) private var scheme
    @FocusState private var searchFocused: Bool
    @State private var measuredListHeight: CGFloat = 240
    @State private var measuredChromeHeight: CGFloat = 132
    private var p: Theme.Palette { .of(scheme) }

    /// Backwards-compatible initializer for callers/tests omitting `context`.
    init(
        model: PaletteModel,
        context: PaletteContextStore? = nil,
        l10n: L10n,
        visibility: SurfaceVisibility = .inactive,
        visibleScreenFrame: @escaping () -> CGRect = { NSScreen.main.map(ScreenshotLayout.safeVisibleFrame(for:)) ?? CGRect(x: 0, y: 0, width: 1440, height: 900) },
        onJump: @escaping (Agent) -> Void,
        onSecondary: @escaping (Agent) -> Void = { _ in },
        onSend: @escaping (Agent, Int) -> Void = { _, _ in },
        onSendText: @escaping (Agent, String) -> Void = { _, _ in },
        onCommand: @escaping (PaletteCommand) -> Void = { _ in },
        onOpenHQMatter: @escaping (HQMatter) -> Void = { _ in },
        onOpenHQWorkspace: @escaping () -> Void = {},
        onJumpPaneID: @escaping (String) -> Void = { _ in },
        onActProposal: @escaping (HQProposal, String) -> Void = { _, _ in },
        onToggleReview: @escaping (Agent) -> Void = { _ in },
        onClearAllReview: @escaping () -> Void = {},
        onUnwatch: @escaping (Agent) -> Void = { _ in },
        onSizeChange: @escaping (CGFloat, CGFloat) -> Void = { _, _ in }
    ) {
        self.model = model
        self.context = context ?? model.context
        self.l10n = l10n
        self.visibility = visibility
        self.visibleScreenFrame = visibleScreenFrame
        self.onJump = onJump
        self.onSecondary = onSecondary
        self.onSend = onSend
        self.onSendText = onSendText
        self.onCommand = onCommand
        self.onOpenHQMatter = onOpenHQMatter
        self.onOpenHQWorkspace = onOpenHQWorkspace
        self.onJumpPaneID = onJumpPaneID
        self.onActProposal = onActProposal
        self.onToggleReview = onToggleReview
        self.onClearAllReview = onClearAllReview
        self.onUnwatch = onUnwatch
        self.onSizeChange = onSizeChange
    }

    private var screenFrame: CGRect { visibleScreenFrame() }
    private var canDualPane: Bool { PaletteLayout.canShowDualPane(visibleFrameWidth: screenFrame.width) }
    private var isDualPane: Bool { PaletteLayout.isDualPane(visibleFrameWidth: screenFrame.width, preferred: model.dualPanePreferred) }
    private var panelW: CGFloat { PaletteLayout.panelWidth(visibleFrameWidth: screenFrame.width, dualPanePreferred: model.dualPanePreferred) }
    private var leftW: CGFloat { PaletteLayout.listColumnWidth(panelWidth: panelW) }

    var body: some View {
        VStack(spacing: 0) {
            VStack(spacing: 0) {
                search
                Rectangle().fill(p.divider).frame(height: 0.5)
                scopeBar
                Rectangle().fill(p.divider).frame(height: 0.5)
            }
            .background(GeometryReader { g in
                Color.clear.preference(key: ChromeHeight.self, value: g.size.height)
            })

            deckBody

            VStack(spacing: 0) {
                bottomBar
            }
            .background(GeometryReader { g in
                Color.clear.preference(key: ChromeHeight.self, value: g.size.height)
            })
        }
        .frame(width: panelW)
        .onPreferenceChange(ChromeHeight.self) { h in
            let r = h.rounded()
            if r >= 40, abs(r - measuredChromeHeight) >= 1 {
                measuredChromeHeight = r
            }
        }
        .background(GeometryReader { g in
            Color.clear.preference(key: PaletteRootHeight.self, value: g.size.height)
        })
        .onPreferenceChange(PaletteRootHeight.self) { h in
            let r = h.rounded()
            if r >= 80 { onSizeChange(panelW, r) }
        }
        .onChange(of: model.dualPanePreferred) { _, _ in
            onSizeChange(panelW, measuredChromeHeight + computedBodyHeight)
        }
        .background { ZStack { VisualEffectWindow(); bg }.ignoresSafeArea() }
        .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .stroke(PaletteLayout.borderColor(for: scheme), lineWidth: 0.75)
        )
        .environment(\.surfaceVisibility, visibility)
        .onAppear { searchFocused = !model.quickReplyActive }
        .onChange(of: model.focusNonce) { _, _ in searchFocused = true }
        .onChange(of: model.quickReplyActive) { _, active in
            if active { searchFocused = false }
        }
    }

    private var computedBodyHeight: CGFloat {
        PaletteLayout.bodyHeight(
            content: measuredListHeight,
            chrome: measuredChromeHeight,
            visibleScreenHeight: screenFrame.height,
            dualPane: isDualPane,
            hasEntries: !model.entries.isEmpty
        )
    }

    // MARK: - Search row

    private var search: some View {
        HStack(spacing: 12) {
            GtmuxLogo(size: 18)
            TextField(
                l10n.tr(
                    "Jump to session, HQ item, or type ! attention · ? HQ · > commands…",
                    "跳到会话或 HQ 事项（支持拼音首字母），或输入 ! 需关注 · ? HQ · > 指令…"
                ),
                text: $model.query
            )
            .textFieldStyle(.plain)
            .font(.system(size: 16))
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
            }

            if canDualPane {
                Button {
                    model.dualPanePreferred.toggle()
                } label: {
                    Image(systemName: isDualPane ? "sidebar.right" : "rectangle")
                        .font(.system(size: 14, weight: .medium))
                        .foregroundStyle(isDualPane ? p.fg : p.fg3)
                        .frame(width: 26, height: 24)
                        .background(
                            RoundedRectangle(cornerRadius: 6, style: .continuous)
                                .fill(isDualPane ? p.fg.opacity(0.08) : .clear)
                        )
                }
                .buttonStyle(.plain)
                .help(l10n.tr("Toggle preview pane (⌘\\)", "切换双栏预览（⌘\\）"))
            }

            Text("⌘⌥G")
                .font(.system(size: 11, design: .monospaced))
                .foregroundStyle(p.fg3)
                .padding(.horizontal, 6).padding(.vertical, 3)
                .overlay(RoundedRectangle(cornerRadius: 5).stroke(p.divider, lineWidth: 0.5))
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
    }

    @ViewBuilder private var fleetSummaryBadges: some View {
        let w = model.store.waiting
        let rev = model.needsReviewCount
        let hqAtt = context.hqAttentionCount
        if w > 0 || rev > 0 || hqAtt > 0 {
            HStack(spacing: 6) {
                if w > 0 {
                    summaryPill(count: w, color: Theme.Status.waiting, label: l10n.tr("waiting", "待处理"))
                }
                if hqAtt > 0 {
                    summaryPill(count: hqAtt, color: Theme.Status.errored, label: l10n.tr("HQ", "HQ待决"))
                }
                if rev > 0 {
                    summaryPill(count: rev, color: Theme.Status.working, label: l10n.tr("review", "待回看"))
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
        .padding(.horizontal, 7).padding(.vertical, 2.5)
        .background(Capsule().fill(color.opacity(scheme == .dark ? 0.16 : 0.12)))
    }

    // MARK: - Top panorama scope strip (symmetric padding per UI-CRAFT.md)

    private var scopeBar: some View {
        HStack(spacing: 6) {
            ForEach(PaletteScope.allCases, id: \.self) { sc in
                let active = !model.isCommandMode && model.effectiveScope == sc
                let count = scopeCount(sc)
                Button {
                    model.setScope(sc)
                    searchFocused = true
                } label: {
                    HStack(spacing: 5) {
                        if sc == .attention && count > 0 {
                            Circle().fill(Theme.Status.waiting).frame(width: 6, height: 6)
                        } else if sc == .hq && context.hqAttentionCount > 0 {
                            Circle().fill(Theme.Status.errored).frame(width: 6, height: 6)
                        } else if sc == .working && count > 0 {
                            Circle().fill(Theme.Status.working).frame(width: 6, height: 6)
                        }
                        Text(sc.title(l10n))
                            .font(.system(size: 11.5, weight: active ? .semibold : .medium))
                            .foregroundStyle(active ? p.fg : p.fg2)
                        if count > 0 {
                            Text("\(count)")
                                .font(.system(size: 10.5, weight: .semibold, design: .monospaced))
                                .foregroundStyle(active ? p.fg : p.fg3)
                                .monospacedDigit()
                        }
                    }
                    .padding(.horizontal, 10)
                    .padding(.vertical, 5)
                    .background(
                        RoundedRectangle(cornerRadius: 7, style: .continuous)
                            .fill(active
                                  ? (scheme == .dark ? Color.white.opacity(0.12) : Color.black.opacity(0.08))
                                  : .clear)
                    )
                }
                .buttonStyle(.plain)
            }

            Spacer(minLength: 4)

            if model.needsReviewCount > 0 {
                Button {
                    onClearAllReview()
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "checkmark.circle")
                            .font(.system(size: 12))
                        Text(l10n.tr("Clear review", "清空待回看"))
                            .font(.system(size: 11, weight: .medium))
                    }
                    .foregroundStyle(p.fg2)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 4)
                    .background(
                        RoundedRectangle(cornerRadius: 6, style: .continuous)
                            .fill(scheme == .dark ? Color.white.opacity(0.06) : Color.black.opacity(0.04))
                    )
                }
                .buttonStyle(.plain)
                .help(l10n.tr("Clear all review flags (⌘⇧U)", "清空全部待回看（⌘⇧U）"))
            }

            Text(l10n.tr("Tab switch", "Tab 切换"))
                .font(.system(size: 10.5, design: .monospaced))
                .foregroundStyle(p.fg3)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 8)
    }

    private func scopeCount(_ sc: PaletteScope) -> Int {
        switch sc {
        case .all: return model.totalAllCount
        case .attention: return model.attentionCount
        case .working: return model.workingCount
        case .hq: return (model.store.supervisor != nil ? 1 : 0) + context.hqAttentionCount
        }
    }

    // MARK: - Main deck body (left list + optional right preview)

    @ViewBuilder
    private var deckBody: some View {
        if model.entries.isEmpty {
            emptyResults
        } else if isDualPane {
            HStack(spacing: 0) {
                resultsList
                    .frame(width: leftW)
                Rectangle().fill(p.divider).frame(width: 0.5)
                PalettePreviewView(
                    model: model,
                    context: context,
                    l10n: l10n,
                    onJump: onJump,
                    onSecondary: onSecondary,
                    onSendReplyOption: onSend,
                    onSendQuickReply: onSendText,
                    onToggleReview: onToggleReview,
                    onUnwatch: onUnwatch,
                    onOpenHQMatter: onOpenHQMatter,
                    onOpenHQWorkspace: onOpenHQWorkspace,
                    onJumpPaneID: onJumpPaneID,
                    onActProposal: onActProposal,
                    onCommand: onCommand
                )
                .frame(maxWidth: .infinity)
            }
            .frame(height: computedBodyHeight)
        } else {
            resultsList
                .frame(height: computedBodyHeight)
        }
    }

    private var emptyResults: some View {
        VStack(spacing: 8) {
            Text(model.isCommandMode
                 ? l10n.tr("No matching commands", "没有匹配的指令")
                 : (model.effectiveScope == .attention
                    ? l10n.tr("Nothing needs your attention right now", "当前没有需要你关注的会话或事项")
                    : l10n.tr("No matching sessions, HQ items, or commands", "没有匹配的会话、HQ 事项或指令")))
                .font(.system(size: 13.5, weight: .medium))
                .foregroundStyle(p.fg2)
            Text(l10n.tr("Press Esc to reset, Tab to switch slice, or > to browse commands",
                         "按 Esc 重置，按 Tab 切换视图，或输入 > 浏览快捷指令"))
                .font(.system(size: 11.5))
                .foregroundStyle(p.fg3)
        }
        .frame(maxWidth: .infinity)
        .frame(height: 120)
    }

    // MARK: - Left panorama list

    private var resultsList: some View {
        let all = model.entries
        return ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 2) {
                    if model.store.agents.isEmpty && context.hqAttentionCount == 0 && model.trimmedQuery.isEmpty {
                        emptyFleetBanner
                    }
                    ForEach(items) { item in
                        switch item {
                        case .hqHeader:
                            customHeader(title: "HQ", count: 1, accent: nil)
                        case let .hqAttentionHeader(count):
                            customHeader(
                                title: l10n.tr("HQ Attention", "HQ 待你关注"),
                                count: count,
                                accent: context.blockingMatters.isEmpty ? Theme.Status.working : Theme.Status.waiting
                            )
                        case let .header(st, errored, count, hiddenIdle):
                            sectionHeader(st, errored: errored, count: count, hiddenIdle: hiddenIdle)
                        case let .watchedHeader(count):
                            customHeader(title: l10n.tr("Watched", "关注"), count: count, accent: nil)
                        case let .nativeHeader(count):
                            customHeader(title: l10n.tr("Elsewhere", "不在 tmux"), count: count, accent: nil)
                        case let .externalHeader(count):
                            customHeader(title: l10n.tr("External sessions", "外部会话"), count: count, accent: nil)
                        case let .commandsHeader(count):
                            customHeader(
                                title: model.store.agents.isEmpty && model.trimmedQuery.isEmpty
                                    ? l10n.tr("Get started", "快速开始")
                                    : l10n.tr("Quick actions", "快捷指令"),
                                count: count, accent: nil)
                        case let .agent(a, i):
                            agentRow(a, i)
                        case let .hqMatter(m, i):
                            hqMatterRow(m, i)
                        case let .hqProposal(prop, i):
                            hqProposalRow(prop, i)
                        case let .command(cmd, i):
                            commandRow(cmd, i)
                        }
                    }
                }
                .padding(.horizontal, 10).padding(.top, 6).padding(.bottom, 10)
                .background(GeometryReader { g in
                    Color.clear.preference(key: ListContentHeight.self, value: g.size.height)
                })
            }
            .onPreferenceChange(ListContentHeight.self) { h in
                let r = h.rounded()
                if r >= 1, abs(r - measuredListHeight) >= 1 {
                    measuredListHeight = r
                }
            }
            .onChange(of: model.scrollNonce) { _, _ in
                let s = model.selected
                let currentEntries = model.entries
                if s >= 0, s < currentEntries.count {
                    let targetID = entryRowID(currentEntries[s])
                    proxy.scrollTo(targetID, anchor: .center)
                }
                model.followScroll = false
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

    // MARK: - Flattened visual items (exact MenuView ordering + stable IDs)

    enum Item: Identifiable {
        case hqHeader
        case hqAttentionHeader(Int)
        case header(Status, Bool, Int, Int) // status, errored, totalCount, hiddenIdleCount
        case watchedHeader(Int)
        case nativeHeader(Int)
        case externalHeader(Int)
        case commandsHeader(Int)
        case agent(Agent, Int)
        case hqMatter(PaletteHQMatterItem, Int)
        case hqProposal(HQProposal, Int)
        case command(PaletteCommand, Int)

        var id: String {
            switch self {
            case .hqHeader: return "hhq"
            case .hqAttentionHeader: return "hhq-attention"
            // Preserve exact "h<status>-<errored>" format (asserted by UICopyPolishTests).
            case let .header(s, errored, _, _):
                return "h\(s.rawValue)-\(errored)"
            case .watchedHeader: return "hwatched"
            case .nativeHeader: return "hnative"
            case .externalHeader: return "hexternal"
            case .commandsHeader: return "hcommands"
            case let .agent(a, _): return "a\(a.id):\(a.status):\(a.needsReview ? (a.reviewSource ?? "auto") : "0")"
            case let .hqMatter(m, _): return "hqm:\(m.id)"
            case let .hqProposal(p, _): return "hqp:\(p.id)"
            case let .command(c, _): return "c:\(c.id.rawValue)"
            }
        }
    }

    private func entryRowID(_ entry: PaletteEntry) -> String {
        switch entry {
        case let .agent(a): return "a\(a.id):\(a.status):\(a.needsReview ? (a.reviewSource ?? "auto") : "0")"
        case let .hqMatter(m): return "hqm:\(m.id)"
        case let .hqProposal(p): return "hqp:\(p.id)"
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

        let matters = model.blockingMatterMatches
        let proposals = model.proposalMatches
        if !matters.isEmpty || !proposals.isEmpty {
            out.append(.hqAttentionHeader(matters.count + proposals.count))
            for m in matters {
                out.append(.hqMatter(m, idx))
                idx += 1
            }
            for prop in proposals {
                out.append(.hqProposal(prop, idx))
                idx += 1
            }
        }

        for s in model.sections {
            let total = s.agents.count + s.hiddenIdleCount
            out.append(.header(s.status, s.errored, total, s.hiddenIdleCount))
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

        // Elsewhere before External — exact parity with MenuView.swift.
        let native = model.nativeMatches
        if !native.isEmpty {
            out.append(.nativeHeader(native.count))
            for a in native {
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

    // MARK: - Section headers

    private func sectionHeader(_ st: Status, errored: Bool, count: Int, hiddenIdle: Int) -> some View {
        let accent: Color? = errored
            ? Theme.Status.errored
            : (st == .waiting ? Theme.Status.waiting : nil)
        return HStack(spacing: 6) {
            Text(sectionTitle(st, errored: errored).uppercased())
                .font(.system(size: 10.5, weight: .bold))
                .kerning(0.6)
                .foregroundStyle(accent ?? p.fg3)
            Text("\(count)")
                .font(.system(size: 10, weight: .semibold, design: .monospaced))
                .foregroundStyle(p.fg3)
                .monospacedDigit()
            Spacer()
            if hiddenIdle > 0 {
                Button {
                    model.idleExpanded = true
                } label: {
                    HStack(spacing: 3) {
                        Text(l10n.tr("+\(hiddenIdle) more", "展开其余 \(hiddenIdle) 个"))
                            .font(.system(size: 10.5, weight: .medium))
                        Image(systemName: "chevron.down")
                            .font(.system(size: 12, weight: .semibold))
                    }
                    .foregroundStyle(p.fg2)
                }
                .buttonStyle(.plain)
            }
        }
        .padding(.horizontal, 12).padding(.top, 8).padding(.bottom, 4)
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

    // MARK: - Rows

    private func agentRow(_ a: Agent, _ i: Int) -> some View {
        let selected = i == model.selected
        // Only render inline WaitingReplyView inside the left list in single-pane mode;
        // in dual-pane mode it lives steadily in the right preview pane.
        let showInlineReply = !isDualPane && selected && !a.isNative && !a.paneID.isEmpty && a.state == .waiting
        return VStack(spacing: 0) {
            HStack(spacing: 10) {
                shortcutKeycap(index: i)
                rowAvatar(a)
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 5) {
                        Text(a.isSupervisor ? "HQ" : a.primary)
                            .font(.system(size: 14, weight: .semibold))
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
                        } else if a.needsReview {
                            let isManual = a.reviewSource == "manual"
                            statusPill(
                                isManual ? l10n.tr("pinned", "手动") : l10n.tr("unread", "待看"),
                                color: Theme.Status.working
                            )
                        } else if a.bg {
                            let n = a.bgCount > 1 ? "\(a.bgCount) " : ""
                            let allSubagents = !a.bgItems.isEmpty && a.bgItems.allSatisfy { $0.kind == "subagent" }
                            let suffix = allSubagents
                                ? l10n.tr(a.bgCount > 1 ? "subagents" : "subagent", "子代理")
                                : l10n.tr("bg", "后台")
                            statusPill("⧗ " + n + suffix, color: Theme.Status.errored)
                        } else if a.latest {
                            statusPill(l10n.tr("latest", "最近"), color: Theme.Status.idle)
                        }
                        if a.detached {
                            neutralPill(l10n.tr("no window", "无窗口"))
                        }
                        Spacer(minLength: 0)
                    }
                    rowSubtitle(a)
                }
                Spacer(minLength: 6)
                Text(a.relativeTimeLabel)
                    .font(.system(size: 11, design: .monospaced))
                    .foregroundStyle(p.fg3)
                    .monospacedDigit()
                    .lineLimit(1)
                if selected && !isDualPane {
                    actionBadge(primaryActionLabel(for: a))
                }
            }
            .padding(.horizontal, 10).padding(.vertical, 8)
            .frame(minHeight: 44)
            .contentShape(Rectangle())
            .onTapGesture { onJump(a) }

            if showInlineReply {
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
        .onHover { if $0 { model.selectByHover(i) } }
    }

    private func hqMatterRow(_ item: PaletteHQMatterItem, _ i: Int) -> some View {
        let selected = i == model.selected
        return HStack(spacing: 10) {
            shortcutKeycap(index: i)
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(Theme.Status.waiting.opacity(scheme == .dark ? 0.2 : 0.14))
                .frame(width: Theme.Size.avatar, height: Theme.Size.avatar)
                .overlay(
                    Image(systemName: "exclamationmark.circle.fill")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(Theme.Status.waiting)
                )
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                    Text(item.matter.title)
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(p.fg)
                        .lineLimit(1)
                        .truncationMode(.tail)
                    statusPill(l10n.tr("blocking", "待决"), color: Theme.Status.waiting)
                    if let pane = item.primaryLinkedPane {
                        neutralPill(pane)
                    }
                    Spacer(minLength: 0)
                }
                Text(item.subtitle)
                    .font(.system(size: 12))
                    .foregroundStyle(p.fg2)
                    .lineLimit(1)
                    .truncationMode(.tail)
            }
            Spacer(minLength: 6)
            if selected && !isDualPane {
                actionBadge(l10n.tr("⏎ open", "⏎ 处理"))
            }
        }
        .padding(.horizontal, 10).padding(.vertical, 8)
        .frame(minHeight: 44)
        .background(
            ZStack {
                p.waitingRowTint
                if selected { p.rowSelected }
            }
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        )
        .contentShape(Rectangle())
        .onTapGesture { onOpenHQMatter(item.matter) }
        .onHover { if $0 { model.selectByHover(i) } }
    }

    private func hqProposalRow(_ prop: HQProposal, _ i: Int) -> some View {
        let selected = i == model.selected
        return HStack(spacing: 10) {
            shortcutKeycap(index: i)
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(Theme.Status.working.opacity(scheme == .dark ? 0.18 : 0.12))
                .frame(width: Theme.Size.avatar, height: Theme.Size.avatar)
                .overlay(
                    Image(systemName: prop.categorySymbol)
                        .font(.system(size: 13.5, weight: .semibold))
                        .foregroundStyle(Theme.Status.working)
                )
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                    Text(prop.summary)
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(p.fg)
                        .lineLimit(1)
                        .truncationMode(.tail)
                    statusPill(prop.categoryLabel(l10n), color: Theme.Status.working)
                    neutralPill(prop.autonomyLevel)
                    Spacer(minLength: 0)
                }
                Text(prop.whyNow.isEmpty ? prop.proposedAction : prop.whyNow)
                    .font(.system(size: 12))
                    .foregroundStyle(p.fg2)
                    .lineLimit(1)
                    .truncationMode(.tail)
            }
            Spacer(minLength: 6)
            if selected && !isDualPane {
                actionBadge(l10n.tr("⌘Y approve", "⌘Y 批准"))
            }
        }
        .padding(.horizontal, 10).padding(.vertical, 8)
        .frame(minHeight: 44)
        .background(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .fill(selected ? p.rowSelected : .clear)
        )
        .contentShape(Rectangle())
        .onTapGesture { onOpenHQWorkspace() }
        .onHover { if $0 { model.selectByHover(i) } }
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
        let blocking = context.blockingMatters.count
        let suggestions = context.activeProposals.count
        if blocking > 0 {
            return suggestions > 0
                ? l10n.tr("\(blocking) blocking · \(suggestions) suggestions · ⌘⏎ Workspace",
                          "\(blocking) 项阻塞待决 · \(suggestions) 条建议 · ⌘⏎ 工作台")
                : l10n.tr("\(blocking) blocking decision\(blocking == 1 ? "" : "s") · ⌘⏎ Workspace",
                          "\(blocking) 项阻塞待决 · ⌘⏎ 打开工作台")
        }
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
            if suggestions > 0 {
                return l10n.tr("\(suggestions) HQ suggestion\(suggestions == 1 ? "" : "s") · ⌘⏎ Workspace",
                               "\(suggestions) 条 HQ 建议 · ⌘⏎ 工作台")
            }
            return l10n.tr("All normal · ⌘⏎ opens HQ Workspace", "都正常 · 按 ⌘⏎ 打开 HQ 工作台")
        }
    }

    private var hqSubtitleColor: Color {
        if !context.blockingMatters.isEmpty { return Theme.Status.waiting }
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

    // MARK: - Command row

    private func commandRow(_ cmd: PaletteCommand, _ i: Int) -> some View {
        let selected = i == model.selected
        return HStack(spacing: 10) {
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
            Spacer(minLength: 6)
            if let sc = cmd.shortcut {
                Text(sc)
                    .font(.system(size: 11, design: .monospaced))
                    .foregroundStyle(p.fg3)
                    .padding(.horizontal, 5).padding(.vertical, 2)
                    .overlay(RoundedRectangle(cornerRadius: 4).stroke(p.divider, lineWidth: 0.5))
            }
            if selected && !isDualPane {
                actionBadge(l10n.tr("⏎ run", "⏎ 执行"))
            }
        }
        .padding(.horizontal, 10).padding(.vertical, 8)
        .frame(minHeight: 44)
        .background(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .fill(selected ? p.rowSelected : .clear)
        )
        .contentShape(Rectangle())
        .onTapGesture { onCommand(cmd) }
        .onHover { if $0 { model.selectByHover(i) } }
    }

    // MARK: - Small chrome helpers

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
            .font(.system(size: 9.5, weight: .semibold))
            .foregroundStyle(p.fg2)
            .padding(.horizontal, 5).padding(.vertical, 1.5)
            .background(RoundedRectangle(cornerRadius: 4).fill(p.fg.opacity(0.08)))
    }

    private func statusPill(_ text: String, color: Color) -> some View {
        Text(text)
            .font(.system(size: 9.5, weight: .semibold))
            .foregroundStyle(color)
            .padding(.horizontal, 5).padding(.vertical, 1.5)
            .background(RoundedRectangle(cornerRadius: 4).fill(color.opacity(0.16)))
    }

    // MARK: - Dynamic bottom shortcut bar

    private var bottomBar: some View {
        let activeToast = model.copyToast ?? context.toastMessage
        return HStack(spacing: 12) {
            if let toast = activeToast {
                HStack(spacing: 5) {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.Status.idle)
                    Text(toast)
                        .font(.system(size: 11, weight: .medium, design: .monospaced))
                        .foregroundStyle(Theme.Status.idle)
                }
            } else {
                kbd("↑↓ " + l10n.tr("move", "移动"))
                kbd("⌥↑↓ " + l10n.tr("group", "跳组"))
                kbd("⏎ " + primaryHintWord)
                if !model.activeWaitingReplyNumbers.isEmpty {
                    let maxN = model.activeWaitingReplyNumbers.max() ?? 1
                    let rangeLabel = maxN > 1 ? "⌥1–\(maxN)" : "⌥1"
                    kbd("\(rangeLabel) " + l10n.tr("reply", "回应"))
                } else if model.isSelectedProposal {
                    kbd("⌘Y " + l10n.tr("approve", "批准"))
                    kbd("⌘D " + l10n.tr("dismiss", "忽略"))
                } else if let entry = model.selectedEntry, entry.supportsSecondary {
                    kbd("⌘⏎ " + secondaryHintLabel(for: entry))
                }
                if model.isSelectedQuickReplyTmuxAgent {
                    kbd("⌘R " + l10n.tr("quick reply", "快回"))
                }
                if model.isSelectedReviewableTmuxAgent {
                    kbd("⌘U " + l10n.tr("review", "待回看"))
                }
                kbd("⌘L " + l10n.tr("last", "上个"))
            }
            Spacer(minLength: 8)
            kbd("gtmux \(appVersion)")
        }
        .padding(.horizontal, 16).padding(.vertical, 9)
        .background(scheme == .dark ? Color.white.opacity(0.04) : Color.black.opacity(0.03))
        .overlay(Rectangle().fill(p.divider).frame(height: 0.5), alignment: .top)
    }

    private func secondaryHintLabel(for entry: PaletteEntry) -> String {
        if case let .hqMatter(m) = entry, let pane = m.primaryLinkedPane {
            return pane
        }
        if entry.agent?.isSupervisor == true {
            return l10n.tr("workspace", "工作台")
        }
        return l10n.tr("reader", "阅读")
    }

    private var primaryHintWord: String {
        switch model.selectedEntry {
        case .command: return l10n.tr("run", "执行")
        case .hqMatter: return l10n.tr("open HQ", "处理")
        case .hqProposal: return l10n.tr("HQ", "查看")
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
        scheme == .dark ? Color(hex: 0x18181B, opacity: 0.90) : Color(hex: 0xF6F6F8, opacity: 0.94)
    }
}
