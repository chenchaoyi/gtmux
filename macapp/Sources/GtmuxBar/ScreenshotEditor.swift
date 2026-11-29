import AppKit
import Combine
import SwiftUI

/// The annotation window. A plain titled window, not the palette's hide-on-resign panel:
/// a colour menu, the target menu or the save sheet taking focus must not close it. Its
/// unified title bar carries the brand mark and title, the capture's size, and Copy and
/// Save as icons.
final class ScreenshotEditorController: NSObject, NSWindowDelegate, NSToolbarDelegate {
    static let shared = ScreenshotEditorController()

    private(set) var window: NSWindow?
    private(set) var model: ScreenshotEditorModel?
    private var sendState: AnyCancellable?
    private(set) var renderedFile: URL?
    private weak var resumeResponder: NSResponder?
    private weak var agentStore: AgentStore?
    var onClose: () -> Void = {}
    var deliver: (String, String, String, URL, @escaping (ScreenshotSendResult) -> Void) -> Void = ScreenshotSender.send
    var rememberTarget: (ScreenshotTarget) -> Void = { $0.save() }
    var scheduleDeliveryClose: (TimeInterval, @escaping () -> Void) -> Void = { delay, action in
        DispatchQueue.main.asyncAfter(deadline: .now() + delay, execute: action)
    }

    /// Whether `w` is still this controller's editor — a late callback from an earlier
    /// editor must not act on a newer one.
    func isCurrent(_ w: NSWindow?) -> Bool { w != nil && window === w }

    /// Open means this document's window exists, minimised or not. The registry gives
    /// another capture its own controller rather than replacing this document.
    var isOpen: Bool { window != nil }

    func bringToFront() {
        guard let w = window else { return }
        if w.isMiniaturized { w.deminiaturize(nil) }
        NSApp.activate(ignoringOtherApps: true)
        w.makeKeyAndOrderFront(nil)
    }

    func show(doc: ScreenshotDocument, captureFile: URL, target: String?, recentPane: String? = nil,
              store: AgentStore, l10n: L10n) {
        close(discarding: true)
        agentStore = store
        let model = ScreenshotEditorModel(doc: doc, captureFile: captureFile, target: target, recentPane: recentPane)
        model.targetSession = store.shareablePanes.first { $0.paneID == target }?.session
        let screen = NSScreen.screens.first { NSMouseInRect(NSEvent.mouseLocation, $0.frame, false) } ?? NSScreen.main
        let visible = screen?.visibleFrame ?? NSRect(x: 0, y: 0, width: 1280, height: 800)
        let view = ScreenshotEditorView(model: model, store: store, l10n: l10n,
                                        onSend: { [weak self] in self?.send() },
                                        onCancel: { [weak self] in self?.requestClose() },
                                        onShowPane: { pane in GtmuxCLI.spawn(["focus", pane]) })
        let host = NSHostingController(rootView: view)
        // The window's title, subtitle and tool bar are AppKit's here; SwiftUI bridging them
        // would replace the subtitle with an empty navigation subtitle.
        host.sceneBridgingOptions = []
        host.sizingOptions = []
        let content = ScreenshotLayout.windowSize(display: doc.pointSize, within: visible.size)
        let w = ScreenshotEditorWindow(contentRect: NSRect(origin: .zero, size: content),
                         styleMask: [.titled, .closable, .miniaturizable, .resizable],
                         backing: .buffered, defer: false)
        w.title = ScreenshotLayout.title(l10n)
        w.subtitle = ScreenshotLayout.subtitle(pixelWidth: doc.image.width, pixelHeight: doc.image.height, l10n: l10n)
        let toolbar = NSToolbar(identifier: "gtmux.screenshot")
        toolbar.delegate = self
        toolbar.displayMode = .iconOnly
        toolbar.allowsUserCustomization = false
        w.toolbar = toolbar
        w.toolbarStyle = .unified
        // The brand mark before the title, so the window reads as gtmux's at a glance.
        let mark = NSTitlebarAccessoryViewController()
        mark.view = NSHostingView(rootView: GtmuxLogo(size: 18).padding(.leading, 4).frame(height: 28))
        mark.view.frame = NSRect(x: 0, y: 0, width: 26, height: 28)
        mark.layoutAttribute = .leading
        w.addTitlebarAccessoryViewController(mark)
        w.contentViewController = host
        w.setContentSize(content)
        let titleBarHeight = w.frame.height - (w.contentView?.frame.height ?? content.height)
        w.setContentSize(ScreenshotLayout.windowSize(display: doc.pointSize, within: visible.size, titleBarHeight: titleBarHeight))
        w.minSize = CGSize(width: min(ScreenshotLayout.minWidth, visible.width),
                           height: min(visible.height, ScreenshotLayout.chromeHeight + titleBarHeight + 120))
        w.isReleasedWhenClosed = false
        w.delegate = self
        w.setFrameOrigin(NSPoint(x: visible.midX - w.frame.width / 2, y: visible.midY - w.frame.height / 2))
        doc.undoManager = w.undoManager
        w.editorModel = model
        self.window = w
        self.model = model
        sendState = model.$status.removeDuplicates().sink { [weak self] status in
            self?.updateDeliveryInteraction(status)
        }
        NSApp.activate(ignoringOtherApps: true)
        w.makeKeyAndOrderFront(nil)
        // The canvas takes the keys first, so A / R / T and 1 2 3 work before any click.
        DispatchQueue.main.async { [weak w] in
            guard let w, let canvas = Self.canvas(in: w.contentView) else { return }
            w.makeFirstResponder(canvas)
        }
    }

    static func canvas(in view: NSView?) -> AnnotationCanvasView? {
        guard let view else { return nil }
        if let c = view as? AnnotationCanvasView { return c }
        for sub in view.subviews { if let c = canvas(in: sub) { return c } }
        return nil
    }

    // MARK: tool bar — Copy and Save, with their keys

    static let copyItem = NSToolbarItem.Identifier("gtmux.screenshot.copy")
    static let saveItem = NSToolbarItem.Identifier("gtmux.screenshot.save")

    func toolbarDefaultItemIdentifiers(_ toolbar: NSToolbar) -> [NSToolbarItem.Identifier] {
        [.flexibleSpace, Self.copyItem, Self.saveItem]
    }

    func toolbarAllowedItemIdentifiers(_ toolbar: NSToolbar) -> [NSToolbarItem.Identifier] {
        toolbarDefaultItemIdentifiers(toolbar)
    }

    func toolbar(_ toolbar: NSToolbar, itemForItemIdentifier id: NSToolbarItem.Identifier,
                 willBeInsertedIntoToolbar flag: Bool) -> NSToolbarItem? {
        let l = L10n.shared
        let copy = id == Self.copyItem
        guard copy || id == Self.saveItem else { return nil }
        let title = copy ? l.tr("Copy Image", "拷贝图片") : l.tr("Save…", "存储…")
        let symbol = copy ? "doc.on.doc" : "square.and.arrow.down"
        // Icons only: the symbols are the system's own for copy and save, and the tooltip
        // names each with its key. The words beside them said the same thing twice.
        let image = NSImage(systemSymbolName: symbol, accessibilityDescription: title) ?? NSImage()
        let button = NSButton(image: image, target: self, action: copy ? #selector(copyImage) : #selector(saveImage))
        button.title = "" // before the position: setting a title resets it
        button.imagePosition = .imageOnly
        button.bezelStyle = .toolbar
        button.setAccessibilityLabel(title)
        // ⇧⌘C, not ⌘C: ⌘C has to keep copying text out of the note and a text mark. An
        // NSButton spells Shift as the capital letter; a .shift in the mask is ignored, so
        // "c" + [.command, .shift] answered plain ⌘C and took the text copy over (#1291 M1).
        button.keyEquivalent = copy ? "C" : "s"
        button.keyEquivalentModifierMask = [.command]
        let item = NSToolbarItem(itemIdentifier: id)
        item.view = button
        item.label = title
        item.toolTip = copy ? l.tr("Copy the marked image (⇧⌘C)", "拷贝标注后的图片（⇧⌘C）")
                            : l.tr("Save as PNG (⌘S)", "存成 PNG（⌘S）")
        button.toolTip = item.toolTip
        button.isEnabled = model?.editingBlocked != true
        return item
    }

    /// Where Copy puts the image; a test swaps in a private pasteboard.
    var pasteboard: NSPasteboard = .general
    private var retainedExports: Set<URL> = []
    /// Stands in for the copy in a test, which cannot make the pasteboard refuse.
    var copyForTesting: (() -> Bool)?

    /// A completed export consumes this editing task. Failed copies preserve it.
    @objc func copyImage() {
        guard let model, !model.editingBlocked else { return }
        guard copyForTesting?() ?? model.copy(to: pasteboard) else { return }
        let text = L10n.shared.tr("Copied", "已复制")
        NSAccessibility.post(element: window as Any, notification: .announcementRequested,
                             userInfo: [.announcement: text, .priority: NSAccessibilityPriorityLevel.high.rawValue])
        close(discarding: true)
    }
    /// Replaces the save panel in a test, which cannot answer a sheet.
    var saveForTesting: (() -> Void)?
    @objc func saveImage() {
        guard model?.editingBlocked == false else { return }
        if let t = saveForTesting { t() } else { save() }
    }

    // MARK: actions

    private func save() {
        guard let window, let model, !model.editingBlocked else { return }
        let panel = NSSavePanel()
        panel.allowedContentTypes = [.png]
        panel.canCreateDirectories = true
        panel.nameFieldStringValue = ScreenshotLayout.saveName()
        panel.beginSheetModal(for: window) { [weak self, weak window] response in
            guard response == .OK, let window, let url = panel.url else { return }
            self?.finishSaving(to: url, from: window)
        }
    }

    /// Ignore late results from a replaced editor; the chosen file must survive
    /// temporary-capture cleanup even if the user saves over the original path.
    func finishSaving(to url: URL, from expectedWindow: NSWindow) {
        guard isCurrent(expectedWindow), let model, !model.editingBlocked else { return }
        guard model.write(to: url) else { model.status = .error(url.path); return }
        retainedExports.insert(url.standardizedFileURL.resolvingSymlinksInPath())
        model.status = .saved(url.path)
        close(discarding: true)
    }

    func send() {
        guard let model, model.canSend, let pane = model.targetID else { return }
        model.commitPendingText()
        guard let cg = model.flattened(), let png = AnnotationRenderer.pngData(cg, pointSize: model.doc.pointSize) else {
            model.status = .error(L10n.shared.tr("Could not render the image.", "无法生成图片。"))
            return
        }
        // A file of its own for the send: --attach copies it into the uploads dir under a
        // name taken from its content, so the same picture is the same message on a retry.
        // Captures share the app's temporary directory. A fixed screenshot.png would
        // let one window overwrite or delete another window's in-flight attachment.
        let file = renderedFile ?? model.captureFile.deletingLastPathComponent()
            .appendingPathComponent("gtmux-send-\(UUID().uuidString).png")
        renderedFile = file
        do {
            try png.write(to: file, options: .atomic)
        } catch {
            model.status = .error(error.localizedDescription)
            return
        }
        let agent = agentStore?.shareablePanes.first { $0.paneID == pane }
        if let session = model.targetSession, agent?.session != session {
            model.status = .result(.paneGone)
            return
        }
        let target = ScreenshotSendTarget(
            paneID: pane, session: agent?.session ?? "",
            name: agent?.primary ?? pane)
        model.sendingTarget = target
        model.status = .sending
        let sentFrom = window
        deliver(target.paneID, target.session, model.note, file) { [weak self, weak model] result in
            guard let model else { return }
            model.status = .result(result)
            guard result.isSuccess else { return }
            if !target.session.isEmpty {
                self?.rememberTarget(ScreenshotTarget(paneID: target.paneID, session: target.session))
            }
            // The receipt is announced immediately; leave just one short visual beat.
            // A late receipt must never dismiss a newer editor.
            self?.scheduleDeliveryClose(0.18) { [weak self, weak model] in
                guard let self, self.isCurrent(sentFrom), let model, self.model === model else { return }
                self.close(discarding: true)
            }
        }
    }

    private func requestClose() {
        guard let window else { return }
        if windowShouldClose(window) { close(discarding: true) }
    }

    private func updateDeliveryInteraction(_ status: ScreenshotStatus) {
        guard let window else { return }
        let blocked = ScreenshotEditorModel.blocksEditing(status)
        if blocked {
            if resumeResponder == nil { resumeResponder = window.firstResponder }
            window.makeFirstResponder(nil)
        } else if let responder = resumeResponder {
            resumeResponder = nil
            DispatchQueue.main.async { [weak self, weak window, weak responder] in
                guard let self, let window, let responder, self.isCurrent(window),
                      self.model?.editingBlocked == false, window.isKeyWindow,
                      window.firstResponder == nil || window.firstResponder === window else { return }
                window.makeFirstResponder(responder)
            }
        }
        for item in window.toolbar?.items ?? [] where [Self.copyItem, Self.saveItem].contains(item.itemIdentifier) {
            item.isEnabled = !blocked
            (item.view as? NSButton)?.isEnabled = !blocked
        }
        window.standardWindowButton(.closeButton)?.isEnabled = status != .sending
        if window.isKeyWindow {
            switch status {
            case .sending, .result:
                let message = ScreenshotStatusText.text(status, target: model?.sendingTarget?.name ?? "", l10n: .shared)
                NSAccessibility.post(element: window, notification: .announcementRequested,
                                     userInfo: [.announcement: message, .priority: NSAccessibilityPriorityLevel.high.rawValue])
            default: break
            }
        }
    }

    func windowShouldClose(_ sender: NSWindow) -> Bool {
        guard let model, model.hasWork, !(model.status == .sending) else { return model?.sending != true }
        if case .result(let r) = model.status, r.isSuccess { return true }
        let alert = NSAlert()
        alert.messageText = L10n.shared.tr("Discard this screenshot?", "放弃这张截图？")
        alert.informativeText = L10n.shared.tr("Its marks and note will be lost.", "上面的标注和说明都会丢掉。")
        alert.addButton(withTitle: L10n.shared.tr("Discard", "放弃"))
        alert.addButton(withTitle: L10n.shared.tr("Keep Editing", "继续编辑"))
        return alert.runModal() == .alertFirstButtonReturn
    }

    func windowWillClose(_ notification: Notification) {
        cleanUp()
    }

    private func close(discarding: Bool) {
        guard let w = window else { return }
        w.delegate = nil
        w.orderOut(nil)
        cleanUp()
    }

    /// The capture lives in the app's temporary directory; the uploads dir keeps its own
    /// copy of what was sent, pruned with everything else there.
    private func cleanUp() {
        sendState?.cancel()
        sendState = nil
        resumeResponder = nil
        if let model {
            for url in [model.captureFile, renderedFile].compactMap({ $0 }) {
                if !retainedExports.contains(url.standardizedFileURL.resolvingSymlinksInPath()) {
                    try? FileManager.default.removeItem(at: url)
                }
            }
        }
        retainedExports.removeAll()
        renderedFile = nil
        window = nil
        model = nil
        agentStore = nil
        onClose()
    }
}

enum ScreenshotLayout {
    /// The capture's edge: light on the dark backdrop, dark on the light one.
    static let edge = NSColor(name: nil) { appearance in
        appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
            ? NSColor(white: 1, alpha: 0.16)
            : NSColor(white: 0, alpha: 0.12)
    }
    /// The quiet surface the capture sits on: a step darker than the window, in either
    /// appearance (the system's under-page grey is too heavy in light mode).
    static let backdrop = NSColor(name: nil) { appearance in
        appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
            ? NSColor(srgbRed: 0.14, green: 0.14, blue: 0.15, alpha: 1)
            : NSColor(srgbRed: 0.89, green: 0.89, blue: 0.91, alpha: 1)
    }
    /// Room above the capture for the floating tools, below it for the key hints (right under
    /// the capture's edge), and beside it.
    static let stageTop: CGFloat = 56
    static let hintGap: CGFloat = 8
    static let stageBottom: CGFloat = 30
    static let stageSide: CGFloat = 32
    /// The "Send to" row, tall enough for the chip and for two lines of status beside it.
    static let targetRowHeight: CGFloat = 46
    /// Everything in the content area that is not the capture: the stage's margins, the
    /// composer (target, note and Send, status).
    static let chromeHeight: CGFloat = stageTop + stageBottom + 1 + composerHeight
    /// A fixed multiline composer; longer notes scroll without moving the capture.
    static let messageHeight: CGFloat = 64
    static let sendHeight: CGFloat = 28
    static let composerHeight: CGFloat = 10 + targetRowHeight + 8 + messageHeight + 12
    static let titleBarHeight: CGFloat = 52
    static let minWidth: CGFloat = 680

    /// Fit the actual canvas, including explicit user enlargements. Coordinates stay
    /// in image points; only the view transform changes.
    static func displaySize(image: CGSize, within viewport: CGSize) -> CGSize {
        guard image.width > 0, image.height > 0 else { return CGSize(width: 1, height: 1) }
        let k = min(max(1, viewport.width) / image.width, max(1, viewport.height) / image.height)
        return CGSize(width: image.width * k, height: image.height * k)
    }

    /// Prefer the original point size; clamp the window, not an arbitrary percentage
    /// of the display. The live canvas fits the image to the remaining space.
    static func windowSize(display: CGSize, within screen: CGSize? = nil,
                           titleBarHeight: CGFloat = titleBarHeight) -> CGSize {
        let desired = CGSize(width: max(display.width + 2 * stageSide, minWidth), height: display.height + chromeHeight)
        guard let screen else { return desired }
        return CGSize(width: min(desired.width, max(1, screen.width)),
                      height: min(desired.height, max(1, screen.height - titleBarHeight)))
    }

    /// The window's subtitle: the capture's size in pixels, the image Copy and Save hand
    /// out. It used to read "1174 × 631 · @2x", points and a scale, a developer's notation
    /// the user had to ask about (2026-10-05).
    static func subtitle(pixelWidth: Int, pixelHeight: Int, l10n: L10n) -> String {
        "\(pixelWidth) × \(pixelHeight) " + l10n.tr("px", "像素")
    }

    /// The window's title: the product's name for this tool, not a generic "Screenshot".
    static func title(_ l10n: L10n) -> String { l10n.tr("gtmux shot", "gtmux 截图") }

    /// The default name in the save panel: short, sortable, and plainly gtmux's —
    /// `gtmux-shot-1004-210046.png`, month and day then the time to the second.
    static func saveName(now: Date = Date()) -> String {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "MMdd-HHmmss"
        return "gtmux-shot-\(f.string(from: now)).png"
    }
}

struct ScreenshotEditorView: View {
    @ObservedObject var model: ScreenshotEditorModel
    @ObservedObject var store: AgentStore
    @ObservedObject var l10n: L10n
    let onSend: () -> Void
    let onCancel: () -> Void
    let onShowPane: (String) -> Void
    @FocusState private var textFocused: Bool
    @State private var pickingTarget = false

    var body: some View {
        ZStack {
            VStack(spacing: 0) {
                stage
                Divider()
                composer
            }
            .disabled(model.editingBlocked)
            .allowsHitTesting(!model.editingBlocked)
            .accessibilityHidden(model.editingBlocked)
            .blur(radius: model.editingBlocked ? 4 : 0)
            if model.editingBlocked {
                ScreenshotDeliveryOverlay(status: model.status, target: model.sendingTarget, l10n: l10n)
            }
        }
        .background(Color(nsColor: .windowBackgroundColor))
        .onChange(of: model.editingBlocked) { _, blocked in
            if blocked { pickingTarget = false; textFocused = false }
        }
        .onExitCommand {
            guard !model.editingBlocked else { return }
            model.textAt != nil ? model.cancelText() : onCancel()
        }
    }

    // MARK: stage — the capture on a quiet backdrop, the tools floating over its top edge

    private var stage: some View {
        GeometryReader { geometry in
            let display = ScreenshotLayout.displaySize(image: model.doc.pointSize,
                within: CGSize(width: geometry.size.width - 2 * ScreenshotLayout.stageSide,
                               height: geometry.size.height - ScreenshotLayout.stageTop - ScreenshotLayout.stageBottom))
            ZStack(alignment: .top) {
                Color(nsColor: ScreenshotLayout.backdrop)
                VStack(alignment: .leading, spacing: ScreenshotLayout.hintGap) {
                    canvas(display: display)
                    Text(Self.hints(l10n))
                        .font(.system(size: 11.5))
                        .foregroundStyle(.tertiary)
                        .lineLimit(1)
                        .truncationMode(.tail)
                        .frame(width: display.width, alignment: .leading)
                }
                .padding(.top, ScreenshotLayout.stageTop)
                .padding(.horizontal, ScreenshotLayout.stageSide)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
                ScreenshotToolPill(model: model, doc: model.doc, l10n: l10n)
                    .padding(.top, 12)
            }
        }
    }

    static func hints(_ l10n: L10n) -> String {
        l10n.tr("A arrow · L line · R box · O oval · M mosaic · T text · 1–3 colour · [ ] width · ⌘Z undo · Esc close",
                "A 箭头 · L 画线 · R 矩形 · O 椭圆 · M 马赛克 · T 文字 · 1–3 颜色 · [ ] 粗细 · ⌘Z 撤销 · Esc 关闭")
    }

    private func canvas(display displaySize: CGSize) -> some View {
        let factor = AnnotationCanvasView.factor(doc: model.doc, display: displaySize)
        return ZStack(alignment: .topLeading) {
            AnnotationCanvas(model: model, displaySize: displaySize, onCancel: onCancel)
            if let at = model.textAt {
                TextField(l10n.tr("Type, then Return", "输入后按回车"), text: $model.textValue)
                    .textFieldStyle(.roundedBorder)
                    .font(.system(size: model.width.fontSize * factor, weight: .bold))
                    .frame(width: max(160, min(displaySize.width - at.x * factor, 360)))
                    .offset(x: at.x * factor, y: at.y * factor)
                    .focused($textFocused)
                    .onSubmit { model.commitText() }
                    .onExitCommand { model.cancelText() }
                    .onAppear { textFocused = true }
            }
        }
        .frame(width: displaySize.width, height: displaySize.height)
        // The shadow sits on a shape behind the canvas: an AppKit view does not take one.
        .background(
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(Color.black)
                .shadow(color: .black.opacity(0.32), radius: 16, y: 8))
        // A hairline just outside the capture, behind it: a dark terminal screenshot on the dark
        // backdrop needs an edge, and a line outside can never cover a mark or move the canvas.
        .background(
            RoundedRectangle(cornerRadius: 9, style: .continuous)
                .strokeBorder(Color(nsColor: ScreenshotLayout.edge), lineWidth: 1)
                .padding(-1))
    }

    // MARK: composer — where it goes, what to say, Send

    private var composer: some View {
        VStack(alignment: .leading, spacing: 8) {
            // The status lives in this row, beside the target it is about, so the composer
            // keeps no empty band for it (it used to hold two blank lines under the note).
            HStack(spacing: 10) {
                Text(l10n.tr("Send to", "发给"))
                    .font(.system(size: 12.5))
                    .foregroundStyle(.secondary)
                targetChip
                if !statusText.isEmpty {
                    statusInline.frame(maxWidth: .infinity, alignment: .leading)
                } else {
                    if let hint = targetHint {
                        Text(hint).font(.system(size: 12)).foregroundStyle(.tertiary).lineLimit(1)
                    }
                    Spacer(minLength: 0)
                }
            }
            .frame(height: ScreenshotLayout.targetRowHeight)
            HStack(alignment: .bottom, spacing: 10) {
                ZStack(alignment: .topLeading) {
                    if model.note.isEmpty {
                        Text(messagePrompt).font(Theme.Font.session.weight(.regular))
                            .foregroundStyle(.tertiary).padding(.horizontal, 12).padding(.top, 7)
                            .allowsHitTesting(false)
                    }
                    ScreenshotMessageField(text: $model.note, label: messagePrompt,
                        help: l10n.tr("Return for a new line; ⌘↩ to send", "回车换行，⌘↩发送"),
                        canSend: { model.canSend }, onSend: requestSend)
                }
                .frame(height: ScreenshotLayout.messageHeight)
                .background(RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(Color(nsColor: .textBackgroundColor)))
                .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .strokeBorder(Color.primary.opacity(0.12)))
                Button(action: requestSend) {
                    HStack(spacing: 8) {
                        Text(sendTitle).fontWeight(.semibold)
                        Text("⌘↩").opacity(0.7)
                    }
                    .padding(.horizontal, 4)
                }
                .keyboardShortcut(.return, modifiers: .command)
                .buttonStyle(.borderedProminent)
                .controlSize(.large)
                .frame(height: ScreenshotLayout.sendHeight)
                .disabled(!model.canSend)
            }
        }
        .padding(.horizontal, 16)
        .padding(.top, 10)
        .frame(height: ScreenshotLayout.composerHeight, alignment: .top)
    }

    private func requestSend() {
        guard model.canSend, !pickingTarget else { return }
        if let input = NSApp.keyWindow?.firstResponder as? NSTextView, input.hasMarkedText() { return }
        onSend()
    }

    private var target: Agent? {
        store.shareablePanes.first {
            $0.paneID == model.targetID && (model.targetSession == nil || $0.session == model.targetSession)
        }
    }

    private var targetChip: some View {
        Button { pickingTarget = true } label: {
            HStack(spacing: 8) {
                if let a = target {
                    ScreenshotAgentMark(agent: a, size: 20)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(a.primary).fontWeight(.semibold).lineLimit(1).truncationMode(.middle)
                        Text(ScreenshotTargetSearch.context(a)).font(.system(size: 11.5))
                            .foregroundStyle(.secondary).lineLimit(1).truncationMode(.middle)
                    }.help(a.primary + " · " + ScreenshotTargetSearch.context(a))
                    StatusBadge(status: a.state, size: 13, errored: a.errored)
                } else {
                    Text(store.shareablePanes.isEmpty ? l10n.tr("No available sessions", "暂无可用会话")
                                                      : l10n.tr("Choose a session", "选择目标会话"))
                        .foregroundStyle(.secondary)
                }
                Image(systemName: "chevron.down")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(.tertiary)
            }
            .font(.system(size: 13))
            .padding(.leading, target == nil ? 10 : 5)
            .padding(.trailing, 9)
            .frame(height: 42)
            .frame(maxWidth: 340, alignment: .leading)
            .background(RoundedRectangle(cornerRadius: 8, style: .continuous).fill(Color.primary.opacity(0.06)))
            .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).strokeBorder(Color.primary.opacity(0.1)))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(model.sending || store.shareablePanes.isEmpty)
        .accessibilityLabel(l10n.tr("Send to", "发给") + " " + (target.map(targetLabel) ?? ""))
        .popover(isPresented: $pickingTarget, arrowEdge: .top) {
            ScreenshotTargetList(agents: store.shareablePanes, selected: model.targetID,
                                 recent: model.recentPane, l10n: l10n, dismiss: { pickingTarget = false }) { pane in
                model.targetID = pane
                model.targetSession = store.shareablePanes.first { $0.paneID == pane }?.session
                pickingTarget = false
            }
        }
    }

    /// Why this target is the default, while it still is.
    private var targetHint: String? {
        guard let t = model.targetID, t == model.recentPane else { return nil }
        return l10n.tr("Most recently viewed session", "最近查看的会话")
    }

    /// What the field is: the words that go to the agent with the image.
    private var messagePrompt: String {
        let name = target?.primary ?? ""
        return name.isEmpty ? l10n.tr("Message (optional)", "附言（可选）")
                            : l10n.tr("Message to \(name) (optional)", "给 \(name) 的话（可选）")
    }

    private var sendTitle: String {
        if model.isRetry { return l10n.tr("Retry Send", "重试发送") }
        return l10n.tr("Send Screenshot", "发送截图")
    }

    private func targetLabel(_ a: Agent) -> String {
        let who = a.primary
        let waiting = a.state == .waiting ? l10n.tr(" · waiting on you", " · 待处理") : ""
        return "\(who) · \(a.session) \(a.paneID)\(waiting)"
    }

    // MARK: status — one line, said once

    private var statusText: String {
        ScreenshotStatusText.text(model.status, target: model.sendingTarget?.name ?? targetName, l10n: l10n)
    }

    /// Up to two lines in the target row's height; a longer one is cut short with its whole
    /// text in the tooltip. Nothing grows, so a status appearing never moves the capture.
    private var statusInline: some View {
        HStack(alignment: .center, spacing: 8) {
            statusIcon.frame(width: 14, height: 16)
            Text(statusText)
                .font(.system(size: 12))
                .foregroundStyle(ScreenshotStatusText.isProblem(model.status) ? Theme.Status.waiting : .secondary)
                .lineLimit(2)
                .truncationMode(.tail)
                .help(statusText)
            Spacer(minLength: 0)
            if let pane = ScreenshotStatusText.paneToShow(model.status, target: model.sendingTarget) {
                Button(l10n.tr("View Session", "查看会话")) { onShowPane(pane) }
                    .controlSize(.small)
            }
        }
    }

    @ViewBuilder private var statusIcon: some View {
        switch model.status {
        case .sending:
            ProgressView().controlSize(.mini)
        case .copied, .saved, .result(.delivered), .result(.activeTurnAccepted):
            Image(systemName: "checkmark").font(.system(size: 12, weight: .semibold)).foregroundStyle(.secondary)
        case .result(.refusedWaiting), .result(.heldAfterPaste):
            StatusBadge(status: .waiting, size: 13)
        case .idle:
            EmptyView()
        default:
            Image(systemName: "exclamationmark.triangle.fill").font(.system(size: 12)).foregroundStyle(Theme.Status.waiting)
        }
    }

    private var targetName: String {
        target?.primary ?? ""
    }
}

/// The tools, floating over the top edge of the capture. It watches the document as well as
/// the model, so Undo and Redo follow the marks.
struct ScreenshotToolPill: View {
    @ObservedObject var model: ScreenshotEditorModel
    @ObservedObject var doc: ScreenshotDocument
    @ObservedObject var l10n: L10n

    var body: some View {
        HStack(spacing: 2) {
            tool(.arrow, "arrow.up.right", l10n.tr("Arrow", "箭头"), key: "A")
            tool(.line, "scribble", l10n.tr("Line", "画线"), key: "L", hint: l10n.tr("hold ⇧ for a straight line", "按住 ⇧ 画直线"))
            tool(.rect, "rectangle", l10n.tr("Box", "矩形"), key: "R", hint: l10n.tr("hold ⇧ for a square", "按住 ⇧ 画正方形"))
            tool(.ellipse, "circle", l10n.tr("Oval", "椭圆"), key: "O", hint: l10n.tr("hold ⇧ for a circle", "按住 ⇧ 画圆"))
            tool(.mosaic, "checkerboard.rectangle", l10n.tr("Mosaic", "马赛克"), key: "M",
                 hint: l10n.tr("hides what is under it", "遮住下面的内容"))
            tool(.text, "textformat", l10n.tr("Text", "文字"), key: "T")
            divider
            ForEach(Array(AnnotationColor.allCases.enumerated()), id: \.element) { i, c in
                swatch(c, key: i + 1)
            }
            divider
            ForEach(AnnotationWidth.allCases) { w in weight(w) }
            divider
            icon("arrow.uturn.backward", help: l10n.tr("Undo (⌘Z)", "撤销（⌘Z）"),
                 enabled: doc.undoManager?.canUndo ?? false) { doc.undoManager?.undo() }
            icon("arrow.uturn.forward", help: l10n.tr("Redo (⇧⌘Z)", "重做（⇧⌘Z）"),
                 enabled: doc.undoManager?.canRedo ?? false) { doc.undoManager?.redo() }
        }
        .padding(5)
        .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).strokeBorder(Color.primary.opacity(0.08)))
        .shadow(color: .black.opacity(0.2), radius: 10, y: 4)
    }

    private var divider: some View {
        Rectangle().fill(Color.primary.opacity(0.12)).frame(width: 1, height: 18).padding(.horizontal, 5)
    }

    private func tool(_ t: AnnotationTool, _ symbol: String, _ name: String, key: String, hint: String? = nil) -> some View {
        let on = model.tool == t
        return Button { model.tool = t } label: {
            Image(systemName: symbol)
                .font(.system(size: 14, weight: .medium))
                .foregroundStyle(on ? Color.primary : Color.secondary)
                .frame(width: 34, height: 28)
                .background(RoundedRectangle(cornerRadius: 7, style: .continuous)
                    .fill(Color.primary.opacity(on ? 0.14 : 0)))
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help("\(name) (\(key))" + (hint.map { " — \($0)" } ?? ""))
        .accessibilityLabel(name)
        .accessibilityAddTraits(on ? .isSelected : [])
    }

    /// One of the three widths, drawn as a stroke that heavy.
    private func weight(_ w: AnnotationWidth) -> some View {
        let on = model.width == w
        return Button { model.width = w } label: {
            Capsule()
                .fill(on ? Color.primary : Color.secondary)
                .frame(width: 14, height: [AnnotationWidth.thin: 2, .medium: 3.5, .thick: 6][w] ?? 3)
                .frame(width: 26, height: 28)
                .background(RoundedRectangle(cornerRadius: 7, style: .continuous)
                    .fill(Color.primary.opacity(on ? 0.14 : 0)))
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help("\(widthName(w)) ([ ])")
        .accessibilityLabel(widthName(w))
        .accessibilityAddTraits(on ? .isSelected : [])
    }

    private func widthName(_ w: AnnotationWidth) -> String {
        switch w {
        case .thin: return l10n.tr("Thin", "细")
        case .medium: return l10n.tr("Medium", "中")
        case .thick: return l10n.tr("Thick", "粗")
        }
    }

    private func swatch(_ c: AnnotationColor, key: Int) -> some View {
        let on = model.color == c
        return Button { model.color = c } label: {
            Circle().fill(Color(nsColor: c.nsColor))
                .frame(width: 15, height: 15)
                .overlay(Circle().strokeBorder(Color.primary.opacity(on ? 0.85 : 0), lineWidth: 1.5).padding(-3.5))
                .frame(width: 28, height: 28)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help("\(colorName(c)) (\(key))")
        .accessibilityLabel(colorName(c))
        .accessibilityAddTraits(on ? .isSelected : [])
    }

    private func icon(_ symbol: String, help: String, enabled: Bool, _ action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: symbol)
                .font(.system(size: 13, weight: .medium))
                .frame(width: 30, height: 28)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .foregroundStyle(enabled ? Color.secondary : Color.secondary.opacity(0.4))
        .disabled(!enabled)
        .help(help)
        .accessibilityLabel(help)
    }

    private func colorName(_ c: AnnotationColor) -> String {
        switch c {
        case .red: return l10n.tr("Red", "红")
        case .yellow: return l10n.tr("Yellow", "黄")
        case .blue: return l10n.tr("Blue", "蓝")
        }
    }
}

/// An agent's mark at a small size: its icon, or its monogram.
struct ScreenshotAgentMark: View {
    let agent: Agent
    let size: CGFloat

    var body: some View {
        if let icon = AgentIcons.image(for: agent) {
            Image(nsImage: icon).resizable().interpolation(.high).scaledToFit()
                .frame(width: size, height: size)
                .clipShape(RoundedRectangle(cornerRadius: size * 0.25, style: .continuous))
        } else {
            RoundedRectangle(cornerRadius: size * 0.25, style: .continuous)
                .fill(Color.primary.opacity(0.08))
                .frame(width: size, height: size)
                .overlay(Text(agentMonogram(agent.agent))
                    .font(.system(size: size * 0.45, weight: .semibold, design: .rounded))
                    .foregroundStyle(.secondary))
        }
    }
}

/// The status line's words, in one place so the tests read the same strings.
enum ScreenshotStatusText {
    static func text(_ s: ScreenshotStatus, target: String, l10n: L10n) -> String {
        let who = target.isEmpty ? l10n.tr("the target session", "目标会话") : target
        switch s {
        case .idle: return ""
        case .copied: return l10n.tr("Copied to the clipboard.", "已拷贝到剪贴板。")
        case .saved(let path): return l10n.tr("Saved to \(path)", "已保存至 \(path)")
        case .sending: return l10n.tr("Sending…", "正在发送…")
        case .error(let m): return l10n.tr("Operation failed: \(m)", "操作失败：\(m)")
        case .result(let r):
            switch r {
            case .activeTurnAccepted: return l10n.tr("Added to \(who)'s current task.", "已补充到 \(who) 的当前任务。")
            case .delivered(queued: false): return l10n.tr("Sent to \(who).", "已发送至 \(who)。")
            case .delivered(queued: true):
                return l10n.tr("Queued for \(who).", "已加入 \(who) 的输入队列。")
            case .refusedWaiting:
                return l10n.tr("Not sent: \(who) reports a pending confirmation or question. Check the session first.",
                               "未发送：\(who) 的状态报告有确认或提问待处理，请查看会话。")
            case .refusedUnavailable(let code):
                if ["expected-conversation-changed", "codex-input-target-changed", "input-metadata-mismatch"].contains(code) {
                    return l10n.tr("Not sent: the target session changed. Select the session again.",
                                   "未发送：目标会话已变化，请重新选择。")
                }
                if code == "codex-frontend-unavailable" {
                    return l10n.tr("Not sent: the session input connection is not ready. Your screenshot and message are preserved.",
                                   "未发送：会话输入连接尚未就绪，截图和文字已保留。")
                }
                return l10n.tr("Not sent: the session's input state could not be verified. Your screenshot and message are preserved.",
                               "未发送：暂时无法确认会话能否接收输入，截图和文字已保留。")
            case .heldAfterPaste:
                return l10n.tr("Not submitted: the message and image path may be in \(who)'s input box. Check the draft before retrying.",
                               "尚未提交：文字和图片路径可能已写入 \(who) 的输入框。重试前请检查草稿，避免重复发送。")
            case .paneGone:
                return l10n.tr("Not sent: the selected session is no longer available. Select a session again.", "未发送：所选会话已不可用，请重新选择。")
            case .agentsUnreadable:
                return l10n.tr("Not sent: could not read the agent list, so the target was not checked. Try again.",
                               "未发送：无法读取 Agent 列表，请重试。")
            case .refusedDraft:
                return l10n.tr("Not sent: \(who)'s input box contains an unsent draft. Resolve it before retrying.",
                               "未发送：\(who) 的输入框中有未提交草稿，请处理后重试。")
            case .duplicate:
                return l10n.tr("A matching send was recorded. Check \(who) before sending it again.",
                               "检测到相同内容的发送记录，已拦截重复发送。请先确认 \(who) 的接收情况。")
            case .notConfirmed(let e):
                let detail: String
                switch e {
                case "inconsistent send receipt":
                    detail = l10n.tr("inconsistent send receipt", "发送回执状态不一致")
                case "missing active turn receipt":
                    detail = l10n.tr("missing active turn receipt", "缺少当前轮次接收回执")
                case "refusal-reason-unavailable":
                    detail = l10n.tr("refusal-reason-unavailable", "拒绝原因不可用")
                default:
                    detail = e
                }
                return l10n.tr("Delivery not confirmed. The message may have arrived; check the pane before retrying. \(detail)",
                               "无法确认发送结果。消息可能已送达，重试前请检查窗格。\(detail)")
            case .failed(let m):
                let detail: String
                if m.hasPrefix("gtmux send exited ") {
                    let code = String(m.dropFirst("gtmux send exited ".count))
                    detail = l10n.tr(m, "gtmux send 已退出（状态码 \(code)）")
                } else {
                    detail = m
                }
                return l10n.tr("Send failed: \(detail)", "发送失败：\(detail)")
            }
        }
    }

    /// The pane worth a look after this result, for the status line's "Show the pane": one that
    /// is asking the user, holds text that may not have been submitted, or was not confirmed.
    static func paneToShow(_ s: ScreenshotStatus, target: ScreenshotSendTarget?) -> String? {
        guard case .result(let r) = s, let target else { return nil }
        switch r {
        case .refusedWaiting, .refusedUnavailable, .refusedDraft, .heldAfterPaste, .notConfirmed: return target.paneID
        default: return nil
        }
    }

    static func isProblem(_ s: ScreenshotStatus) -> Bool {
        switch s {
        case .error: return true
        case .result(let r): return !r.isSuccess
        default: return false
        }
    }
}
