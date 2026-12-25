import AppKit
import Combine
import GtmuxScreenshot
import SwiftUI

/// The annotation window. A plain titled window with unified toolbar (Copy/Save) and
/// floating contextual annotation pills above the capture.
final class ScreenshotEditorController: NSObject, NSWindowDelegate, NSToolbarDelegate {
    static let shared = ScreenshotEditorController()

    private(set) var window: NSWindow?
    private(set) var model: ScreenshotEditorModel?
    private var sendState: AnyCancellable?
    private var cropState: AnyCancellable?
    private(set) var renderedFile: URL?
    private weak var resumeResponder: NSResponder?
    private weak var agentStore: AgentStore?
    var onClose: () -> Void = {}
    var deliver: (String, String, String, URL, @escaping (ScreenshotSendResult) -> Void) -> Void = ScreenshotSender.send
    var rememberTarget: (ScreenshotTarget) -> Void = { $0.save() }
    var scheduleDeliveryClose: (TimeInterval, @escaping () -> Void) -> Void = { delay, action in
        DispatchQueue.main.asyncAfter(deadline: .now() + delay, execute: action)
    }

    func isCurrent(_ w: NSWindow?) -> Bool { w != nil && window === w }
    var isOpen: Bool { window != nil }

    func show(doc: ScreenshotDocument, captureFile: URL, target: String?, recentPane: String? = nil,
              store: AgentStore, l10n: L10n) {
        close(discarding: true)
        agentStore = store
        let model = ScreenshotEditorModel(doc: doc, captureFile: captureFile, target: target, recentPane: recentPane)
        model.targetSession = store.shareablePanes.first { $0.paneID == target }?.session
        let screen = NSScreen.screens.first { NSMouseInRect(NSEvent.mouseLocation, $0.frame, false) } ?? NSScreen.main
        let visible = screen.map(ScreenshotLayout.safeVisibleFrame(for:)) ?? NSRect(x: 0, y: 0, width: 1280, height: 800)
        let view = ScreenshotEditorView(model: model, store: store, l10n: l10n,
                                        onSend: { [weak self] in self?.send() },
                                        onCancel: { [weak self] in self?.requestClose() },
                                        onShowPane: { pane in GtmuxCLI.spawn(["focus", pane]) })
        let host = NSHostingController(rootView: view)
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
        w.collectionBehavior = [.moveToActiveSpace, .fullScreenAuxiliary]
        w.delegate = self
        w.setFrameOrigin(ScreenshotLayout.centeredOrigin(windowSize: w.frame.size, within: visible))
        doc.undoManager = w.undoManager
        w.editorModel = model
        self.window = w
        self.model = model
        sendState = model.$status.removeDuplicates().sink { [weak self] status in
            self?.updateDeliveryInteraction(status)
        }
        cropState = doc.$cropRect.sink { [weak w, weak doc] crop in
            guard let w, let doc else { return }
            let pw = Int(((crop?.width ?? doc.pointSize.width) * doc.scale).rounded())
            let ph = Int(((crop?.height ?? doc.pointSize.height) * doc.scale).rounded())
            w.subtitle = ScreenshotLayout.subtitle(pixelWidth: max(1, pw), pixelHeight: max(1, ph), l10n: l10n)
        }
        w.makeKeyAndOrderFront(nil)
        if !NSApp.isActive {
            NSApp.activate(ignoringOtherApps: true)
            w.makeKeyAndOrderFront(nil)
        }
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

    // MARK: toolbar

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
        let image = NSImage(systemSymbolName: symbol, accessibilityDescription: title) ?? NSImage()
        let button = NSButton(image: image, target: self, action: copy ? #selector(copyImage) : #selector(saveImage))
        button.title = ""
        button.imagePosition = .imageOnly
        button.bezelStyle = .toolbar
        button.setAccessibilityLabel(title)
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

    var pasteboard: NSPasteboard = .general
    private var retainedExports: Set<URL> = []
    var copyForTesting: (() -> Bool)?

    @objc func copyImage() {
        guard let model, !model.editingBlocked else { return }
        if let copyOverride = copyForTesting {
            guard copyOverride() else { return }
            let text = L10n.shared.tr("Copied", "已复制")
            NSAccessibility.post(element: window as Any, notification: .announcementRequested,
                                 userInfo: [.announcement: text, .priority: NSAccessibilityPriorityLevel.high.rawValue])
            close(discarding: true)
            return
        }
        model.commitPendingText()
        model.busyExporting = true
        let snapshot = model.renderSnapshot()
        let originWindow = window
        Task.detached(priority: .userInitiated) {
            let rendered = ScreenshotEditorModel.flattenAndEncodePNG(snapshot)
            await MainActor.run { [weak self, weak model] in
                guard let model else { return }
                model.busyExporting = false
                guard let self, self.isCurrent(originWindow), self.model === model else { return }
                guard let (_, png) = rendered else {
                    model.status = .error(L10n.shared.tr("Could not render the image.", "无法生成图片。"))
                    return
                }
                let pb = self.pasteboard
                pb.clearContents()
                guard pb.setData(png, forType: .png) else {
                    model.status = .error(L10n.shared.tr("Could not render the image.", "无法生成图片。"))
                    return
                }
                model.status = .copied
                let text = L10n.shared.tr("Copied", "已复制")
                NSAccessibility.post(element: self.window as Any, notification: .announcementRequested,
                                     userInfo: [.announcement: text, .priority: NSAccessibilityPriorityLevel.high.rawValue])
                self.close(discarding: true)
            }
        }
    }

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

    func finishSaving(to url: URL, from expectedWindow: NSWindow) {
        guard isCurrent(expectedWindow), let model, !model.editingBlocked else { return }
        model.commitPendingText()
        model.busyExporting = true
        let snapshot = model.renderSnapshot()
        Task.detached(priority: .userInitiated) {
            let saved: Bool = {
                guard let (_, png) = ScreenshotEditorModel.flattenAndEncodePNG(snapshot) else { return false }
                do {
                    try png.write(to: url, options: .atomic)
                    return true
                } catch {
                    return false
                }
            }()
            await MainActor.run { [weak self, weak model, weak expectedWindow] in
                guard let model else { return }
                model.busyExporting = false
                guard let self, let expectedWindow, self.isCurrent(expectedWindow), self.model === model else { return }
                guard saved else { model.status = .error(url.path); return }
                self.retainedExports.insert(url.standardizedFileURL.resolvingSymlinksInPath())
                model.status = .saved(url.path)
                self.close(discarding: true)
            }
        }
    }

    func send() {
        guard let model, model.canSend, let pane = model.targetID else { return }
        let agent = agentStore?.shareablePanes.first { $0.paneID == pane }
        if let session = model.targetSession, agent?.session != session {
            model.status = .result(.paneGone)
            return
        }
        model.commitPendingText()
        let target = ScreenshotSendTarget(
            paneID: pane, session: agent?.session ?? "",
            name: agent?.primary ?? pane)
        let file = renderedFile ?? model.captureFile.deletingLastPathComponent()
            .appendingPathComponent("gtmux-send-\(UUID().uuidString).png")
        renderedFile = file
        model.sendingTarget = target
        model.status = .sending
        let sentFrom = window
        let snapshot = model.renderSnapshot()
        let note = model.note
        Task.detached(priority: .userInitiated) {
            let outcome: Result<URL, Error> = {
                guard let (_, png) = ScreenshotEditorModel.flattenAndEncodePNG(snapshot) else {
                    return .failure(NSError(domain: "GtmuxScreenshot", code: 2,
                                            userInfo: [NSLocalizedDescriptionKey: "Could not render the image."]))
                }
                do {
                    try ScreenshotCapture.writeTemporaryPNG(png, to: file)
                    return .success(file)
                } catch {
                    return .failure(error)
                }
            }()
            await MainActor.run { [weak self, weak model, weak sentFrom] in
                guard let self, let model, self.isCurrent(sentFrom), self.model === model else { return }
                switch outcome {
                case .failure(let error):
                    let message = (error as NSError).domain == "GtmuxScreenshot"
                        ? L10n.shared.tr("Could not render the image.", "无法生成图片。")
                        : error.localizedDescription
                    model.status = .error(message)
                case .success(let writtenFile):
                    self.deliver(target.paneID, target.session, note, writtenFile) { [weak self, weak model] result in
                        guard let model else { return }
                        model.status = .result(result)
                        guard result.isSuccess else { return }
                        if !target.session.isEmpty {
                            self?.rememberTarget(ScreenshotTarget(paneID: target.paneID, session: target.session))
                        }
                        self?.scheduleDeliveryClose(0.18) { [weak self, weak model] in
                            guard let self, self.isCurrent(sentFrom), let model, self.model === model else { return }
                            self.close(discarding: true)
                        }
                    }
                }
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

    func windowWillClose(_ notification: Notification) { cleanUp() }

    private func close(discarding: Bool) {
        guard let w = window else { return }
        w.delegate = nil
        w.orderOut(nil)
        cleanUp()
    }

    private func cleanUp() {
        sendState?.cancel()
        sendState = nil
        cropState?.cancel()
        cropState = nil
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
    static let edge = NSColor(name: nil) { appearance in
        appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
            ? NSColor(white: 1, alpha: 0.16)
            : NSColor(white: 0, alpha: 0.12)
    }
    static let backdrop = NSColor(name: nil) { appearance in
        appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
            ? NSColor(srgbRed: 0.14, green: 0.14, blue: 0.15, alpha: 1)
            : NSColor(srgbRed: 0.89, green: 0.89, blue: 0.91, alpha: 1)
    }
    /// Room above the capture for the primary tool pill and contextual style bar.
    static let stageTop: CGFloat = 92
    static let hintGap: CGFloat = 8
    static let stageBottom: CGFloat = 30
    static let stageSide: CGFloat = 32
    static let targetRowHeight: CGFloat = 46
    static let chromeHeight: CGFloat = stageTop + stageBottom + 1 + composerHeight
    static let messageHeight: CGFloat = 64
    static let sendHeight: CGFloat = 28
    static let composerHeight: CGFloat = 10 + targetRowHeight + 8 + messageHeight + 12
    static let titleBarHeight: CGFloat = 52
    static let minWidth: CGFloat = 680

    static func displaySize(image: CGSize, within viewport: CGSize) -> CGSize {
        guard image.width > 0, image.height > 0 else { return CGSize(width: 1, height: 1) }
        let k = min(max(1, viewport.width) / image.width, max(1, viewport.height) / image.height)
        return CGSize(width: image.width * k, height: image.height * k)
    }

    static func safeVisibleFrame(for screen: NSScreen) -> NSRect {
        SelectionGeometry.safeVisibleFrame(
            screenFrame: screen.frame,
            visibleFrame: screen.visibleFrame,
            safeAreaTop: screen.safeAreaInsets.top
        )
    }

    static func centeredOrigin(windowSize: CGSize, within visible: NSRect) -> NSPoint {
        let x = min(max(visible.minX, visible.midX - windowSize.width / 2), max(visible.minX, visible.maxX - windowSize.width))
        let maxY = max(visible.minY, visible.maxY - windowSize.height)
        let y = min(max(visible.minY, visible.midY - windowSize.height / 2), maxY)
        return NSPoint(x: x.rounded(), y: y.rounded())
    }

    static func windowSize(display: CGSize, within screen: CGSize? = nil,
                           titleBarHeight: CGFloat = titleBarHeight) -> CGSize {
        let desired = CGSize(width: max(display.width + 2 * stageSide, minWidth), height: display.height + chromeHeight)
        guard let screen else { return desired }
        return CGSize(width: min(desired.width, max(1, screen.width)),
                      height: min(desired.height, max(1, screen.height - titleBarHeight)))
    }

    static func subtitle(pixelWidth: Int, pixelHeight: Int, l10n: L10n) -> String {
        "\(pixelWidth) × \(pixelHeight) " + l10n.tr("px", "像素")
    }

    static func title(_ l10n: L10n) -> String { l10n.tr("gtmux shot", "gtmux 截图") }

    /// Clamps the inline annotation TextField inside `displaySize` so clicks near edges never clip off-canvas.
    static func textFieldPlacement(
        at point: CGPoint,
        factor: CGFloat,
        fontSize: CGFloat,
        displaySize: CGSize
    ) -> (width: CGFloat, offset: CGPoint) {
        let maxW = max(80, displaySize.width)
        let preferredW = max(160, min(displaySize.width - point.x * factor, 360))
        let width = min(preferredW, maxW)
        let estimatedH = max(28, fontSize * factor + 12)
        let x = min(max(0, point.x * factor), max(0, displaySize.width - width))
        let y = min(max(0, point.y * factor), max(0, displaySize.height - estimatedH))
        return (width: width, offset: CGPoint(x: x, y: y))
    }

    static func hintsBarWidth(stageWidth: CGFloat, displayWidth: CGFloat) -> CGFloat {
        max(1, max(stageWidth, displayWidth))
    }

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
            if model.textAt != nil { model.cancelText() }
            else if model.tool == .crop { model.cancelCrop() }
            else if model.selectedID != nil { model.selectedID = nil }
            else { onCancel() }
        }
    }

    private var stage: some View {
        GeometryReader { geometry in
            let stageWidth = max(1, geometry.size.width - 2 * ScreenshotLayout.stageSide)
            let display = ScreenshotLayout.displaySize(image: model.doc.pointSize,
                within: CGSize(width: stageWidth,
                               height: geometry.size.height - ScreenshotLayout.stageTop - ScreenshotLayout.stageBottom))
            let hintsWidth = ScreenshotLayout.hintsBarWidth(stageWidth: stageWidth, displayWidth: display.width)
            ZStack(alignment: .top) {
                Color(nsColor: ScreenshotLayout.backdrop)
                VStack(alignment: .center, spacing: ScreenshotLayout.hintGap) {
                    canvas(display: display)
                    Text(Self.hints(l10n))
                        .font(.system(size: 11.5))
                        .foregroundStyle(.tertiary)
                        .lineLimit(1)
                        .truncationMode(.tail)
                        .frame(width: hintsWidth, alignment: .center)
                }
                .padding(.top, ScreenshotLayout.stageTop)
                .padding(.horizontal, ScreenshotLayout.stageSide)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)

                VStack(spacing: 6) {
                    ScreenshotToolPill(model: model, doc: model.doc, l10n: l10n)
                    ScreenshotStyleBar(model: model, doc: model.doc, l10n: l10n)
                }
                .padding(.top, 10)
            }
        }
    }

    static func hints(_ l10n: L10n) -> String {
        l10n.tr("V select · A arrow · L line · R box · O oval · H highlight · T text · N counter · M privacy · C crop · 1–6 color · [ ] width · ⌘Z undo",
                "V 选择 · A 箭头 · L 画线 · R 矩形 · O 椭圆 · H 高亮 · T 文字 · N 序号 · M 脱敏 · C 裁剪 · 1–6 颜色 · [ ] 粗细 · ⌘Z 撤销")
    }

    private func canvas(display displaySize: CGSize) -> some View {
        let factor = AnnotationCanvasView.factor(doc: model.doc, display: displaySize)
        return ZStack(alignment: .topLeading) {
            AnnotationCanvas(model: model, displaySize: displaySize, onCancel: onCancel)
            if let at = model.textAt {
                let placement = ScreenshotLayout.textFieldPlacement(
                    at: at,
                    factor: factor,
                    fontSize: model.width.fontSize,
                    displaySize: displaySize
                )
                TextField(l10n.tr("Type, then Return", "输入后按回车"), text: $model.textValue)
                    .textFieldStyle(.roundedBorder)
                    .font(.system(size: model.width.fontSize * factor, weight: .bold))
                    .frame(width: placement.width)
                    .offset(x: placement.offset.x, y: placement.offset.y)
                    .focused($textFocused)
                    .onSubmit { model.commitText() }
                    .onExitCommand { model.cancelText() }
                    .onAppear { textFocused = true }
            }
        }
        .frame(width: displaySize.width, height: displaySize.height)
        .background(
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(Color.black)
                .shadow(color: .black.opacity(0.32), radius: 16, y: 8))
        .background(
            RoundedRectangle(cornerRadius: 9, style: .continuous)
                .strokeBorder(Color(nsColor: ScreenshotLayout.edge), lineWidth: 1)
                .padding(-1))
    }

    // MARK: composer

    private var composer: some View {
        VStack(alignment: .leading, spacing: 8) {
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

    private var targetHint: String? {
        guard let t = model.targetID, t == model.recentPane else { return nil }
        return l10n.tr("Most recently viewed session", "最近查看的会话")
    }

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

    private var statusText: String {
        ScreenshotStatusText.text(model.status, target: model.sendingTarget?.name ?? targetName, l10n: l10n)
    }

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

    private var targetName: String { target?.primary ?? "" }
}

/// Primary grouped annotation tool pill: Select | Draw | Words & Counters | Privacy | Crop | Undo/Redo.
/// Deliberately omits Spotlight and Magnifier to keep the editor lean and focused.
struct ScreenshotToolPill: View {
    @ObservedObject var model: ScreenshotEditorModel
    @ObservedObject var doc: ScreenshotDocument
    @ObservedObject var l10n: L10n

    var body: some View {
        HStack(spacing: 2) {
            tool(.select, "cursorarrow", l10n.tr("Select", "选择"), key: "V",
                 hint: l10n.tr("move, restyle, or Delete marks", "移动、改样式或删除标注"))
            divider
            tool(.arrow, "arrow.up.right", l10n.tr("Arrow", "箭头"), key: "A")
            tool(.line, "scribble", l10n.tr("Line", "画线"), key: "L", hint: l10n.tr("hold ⇧ for straight line", "按住 ⇧ 画直线"))
            tool(.rect, "rectangle", l10n.tr("Box", "矩形"), key: "R", hint: l10n.tr("hold ⇧ for square", "按住 ⇧ 画正方形"))
            tool(.ellipse, "circle", l10n.tr("Oval", "椭圆"), key: "O", hint: l10n.tr("hold ⇧ for circle", "按住 ⇧ 画圆"))
            tool(.highlight, "highlighter", l10n.tr("Highlight", "荧光高亮"), key: "H",
                 hint: l10n.tr("translucent marker over text", "半透明高亮不遮挡正文"))
            divider
            tool(.text, "textformat", l10n.tr("Text", "文字"), key: "T")
            tool(.counter, "1.circle", l10n.tr("Counter", "序号气泡"), key: "N",
                 hint: l10n.tr("auto-numbered callouts 1, 2, 3", "点击放置递增序号标注"))
            divider
            privacyToolButton
            tool(.crop, "crop", l10n.tr("Crop", "裁剪"), key: "C",
                 hint: l10n.tr("trim unwanted edges", "裁去多余边角"))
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
        Rectangle().fill(Color.primary.opacity(0.12)).frame(width: 1, height: 18).padding(.horizontal, 4)
    }

    private var privacyToolButton: some View {
        let on = model.tool.isPrivacy
        let label = l10n.tr("Privacy (Redact / Mosaic)", "脱敏（涂黑 / 马赛克）")
        return Button {
            model.commitPendingText()
            model.selectPrivacyTool()
        } label: {
            Image(systemName: model.privacyMode == .redact ? "eye.slash.fill" : "checkerboard.rectangle")
                .font(.system(size: 13.5, weight: .medium))
                .foregroundStyle(on ? Color.accentColor : Color.primary)
                .frame(width: 28, height: 28)
                .background(RoundedRectangle(cornerRadius: 7, style: .continuous)
                    .fill(on ? Color.accentColor.opacity(0.16) : .clear))
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help("\(label) (M)")
        .accessibilityLabel(label)
    }

    private func tool(_ t: AnnotationTool, _ symbol: String, _ name: String, key: String, hint: String? = nil) -> some View {
        let on = model.tool == t
        return Button {
            if model.tool != .crop { model.commitPendingText() }
            model.tool = t
        } label: {
            Image(systemName: symbol)
                .font(.system(size: 13.5, weight: .medium))
                .foregroundStyle(on ? Color.accentColor : Color.primary)
                .frame(width: 28, height: 28)
                .background(RoundedRectangle(cornerRadius: 7, style: .continuous)
                    .fill(on ? Color.accentColor.opacity(0.16) : .clear))
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help(hint.map { "\(name) (\(key)) — \($0)" } ?? "\(name) (\(key))")
        .accessibilityLabel(name)
    }

    private func icon(_ symbol: String, help: String, enabled: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: symbol)
                .font(.system(size: 13, weight: .medium))
                .foregroundStyle(enabled ? Color.primary : Color.secondary.opacity(0.35))
                .frame(width: 28, height: 28)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
        .help(help)
        .accessibilityLabel(help)
    }
}

/// Contextual secondary style pill that adapts cleanly to the active tool or selected mark.
struct ScreenshotStyleBar: View {
    @ObservedObject var model: ScreenshotEditorModel
    @ObservedObject var doc: ScreenshotDocument
    @ObservedObject var l10n: L10n

    var body: some View {
        HStack(spacing: 6) {
            if model.tool == .crop {
                cropControls
            } else if model.tool.isPrivacy {
                privacyControls
            } else if model.tool == .select {
                selectControls
            } else {
                colorSwatches
                if model.tool.usesWidth {
                    sep
                    widthChips
                }
                if model.tool == .counter {
                    sep
                    Text(l10n.tr("Next #\(doc.nextCounterNumber)", "下一个 #\(doc.nextCounterNumber)"))
                        .font(.system(size: 11.5, weight: .medium).monospacedDigit())
                        .foregroundStyle(.secondary)
                        .padding(.horizontal, 4)
                }
            }
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 4)
        .frame(height: 30)
        .background(.regularMaterial, in: Capsule())
        .overlay(Capsule().strokeBorder(Color.primary.opacity(0.08)))
        .shadow(color: .black.opacity(0.14), radius: 6, y: 2)
    }

    private var sep: some View {
        Rectangle().fill(Color.primary.opacity(0.12)).frame(width: 1, height: 14).padding(.horizontal, 2)
    }

    private var colorSwatches: some View {
        HStack(spacing: 2) {
            ForEach(Array(AnnotationColor.allCases.enumerated()), id: \.element) { i, c in
                let on = (model.selectedAnnotation?.color ?? model.color) == c
                Button { model.color = c } label: {
                    ZStack {
                        Circle()
                            .fill(Color(nsColor: c.nsColor))
                            .frame(width: 14, height: 14)
                            .overlay(Circle().strokeBorder(Color.white.opacity(c == .ink ? 0.45 : 0.25), lineWidth: 1))
                        if on {
                            Circle()
                                .strokeBorder(Color.primary.opacity(0.85), lineWidth: 1.5)
                                .frame(width: 20, height: 20)
                        }
                    }
                    .frame(width: 22, height: 22)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .help("\(colorName(c)) (\(i + 1))")
                .accessibilityLabel(colorName(c))
            }
        }
    }

    private var widthChips: some View {
        HStack(spacing: 2) {
            ForEach(AnnotationWidth.allCases) { w in
                let on = (model.selectedAnnotation?.width ?? model.width) == w
                let dot: CGFloat = w == .thin ? 4.5 : w == .medium ? 7.5 : 10.5
                Button { model.width = w } label: {
                    Circle()
                        .fill(on ? Color.accentColor : Color.primary.opacity(0.65))
                        .frame(width: dot, height: dot)
                        .frame(width: 22, height: 22)
                        .background(RoundedRectangle(cornerRadius: 6, style: .continuous)
                            .fill(on ? Color.accentColor.opacity(0.16) : .clear))
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .help(widthHelp(w))
                .accessibilityLabel(widthHelp(w))
            }
        }
    }

    @ViewBuilder private var selectControls: some View {
        if model.selectedAnnotation != nil {
            colorSwatches
            sep
            widthChips
            sep
            Button { model.deleteSelected() } label: {
                Label(l10n.tr("Delete", "删除"), systemImage: "trash")
                    .font(.system(size: 11.5, weight: .medium))
                    .foregroundStyle(.red)
            }
            .buttonStyle(.plain)
            .help(l10n.tr("Delete selected mark (⌫)", "删除选中标注（⌫）"))
        } else {
            Text(l10n.tr("Click a mark to move, restyle, or delete", "点击已有标注可拖动、改样式或删除"))
                .font(.system(size: 11.5))
                .foregroundStyle(.secondary)
                .padding(.horizontal, 4)
        }
    }

    @ViewBuilder private var privacyControls: some View {
        HStack(spacing: 4) {
            privacyModeChip(.redact, l10n.tr("Solid Redact", "实心脱敏"))
            privacyModeChip(.mosaic, l10n.tr("Mosaic", "马赛克"))
        }
        if model.privacyMode == .mosaic {
            sep
            widthChips
        }
        sep
        Button { model.scanSecrets() } label: {
            HStack(spacing: 4) {
                if model.scanningSecrets {
                    ProgressView().controlSize(.mini)
                } else {
                    Image(systemName: "sparkle.magnifyingglass")
                        .font(.system(size: 12, weight: .medium))
                }
                Text(l10n.tr("Scan Secrets", "检测敏感词"))
                    .font(.system(size: 11.5, weight: .medium))
            }
        }
        .buttonStyle(.plain)
        .disabled(model.scanningSecrets)
        .help(l10n.tr("Scan image on-device for API keys, passwords, emails, and phones", "本地检测图中的 API Key、密码、邮箱和手机号"))

        if !model.secretSuggestions.isEmpty {
            sep
            Button { model.redactAllSuggestions() } label: {
                Text(l10n.tr("Redact All (\(model.secretSuggestions.count))", "一键脱敏（\(model.secretSuggestions.count)）"))
                    .font(.system(size: 11.5, weight: .semibold))
                    .foregroundStyle(.orange)
            }
            .buttonStyle(.plain)
        } else if let note = model.secretScanNote {
            sep
            Text(note)
                .font(.system(size: 11))
                .foregroundStyle(.secondary)
        }
    }

    private func privacyModeChip(_ mode: AnnotationPrivacyMode, _ title: String) -> some View {
        let on = model.privacyMode == mode
        return Button { model.privacyMode = mode } label: {
            Text(title)
                .font(.system(size: 11.5, weight: on ? .semibold : .regular))
                .foregroundStyle(on ? Color.accentColor : Color.secondary)
                .padding(.horizontal, 7)
                .padding(.vertical, 3)
                .background(Capsule().fill(on ? Color.accentColor.opacity(0.16) : .clear))
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder private var cropControls: some View {
        Text(l10n.tr("Drag to frame crop", "拖拽选定裁剪范围"))
            .font(.system(size: 11.5))
            .foregroundStyle(.secondary)
        sep
        Button(l10n.tr("Apply", "应用")) { model.applyCrop() }
            .buttonStyle(.plain)
            .font(.system(size: 11.5, weight: .semibold))
            .foregroundStyle(Color.accentColor)
        if doc.cropRect != nil {
            Button(l10n.tr("Reset", "还原")) { model.resetCrop() }
                .buttonStyle(.plain)
                .font(.system(size: 11.5))
                .foregroundStyle(.secondary)
        }
        Button(l10n.tr("Cancel", "取消")) { model.cancelCrop() }
            .buttonStyle(.plain)
            .font(.system(size: 11.5))
            .foregroundStyle(.secondary)
    }

    private func colorName(_ c: AnnotationColor) -> String {
        switch c {
        case .red: return l10n.tr("Red", "红色")
        case .orange: return l10n.tr("Orange", "橙色")
        case .yellow: return l10n.tr("Yellow", "黄色")
        case .green: return l10n.tr("Green", "绿色")
        case .blue: return l10n.tr("Blue", "蓝色")
        case .ink: return l10n.tr("Ink", "墨黑")
        }
    }

    private func widthHelp(_ w: AnnotationWidth) -> String {
        switch w {
        case .thin: return l10n.tr("Thin ([)", "细（[）")
        case .medium: return l10n.tr("Medium", "中")
        case .thick: return l10n.tr("Thick (])", "粗（]）")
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
