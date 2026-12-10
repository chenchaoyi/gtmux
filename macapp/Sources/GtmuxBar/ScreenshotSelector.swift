import AppKit
import GtmuxScreenshot
import ScreenCaptureKit

/// gtmux's native Route-A region & window selector backed by `GtmuxScreenshot`.
///
/// Default mode is **Auto**:
/// - Hovering highlights the frontmost window under the pointer; clicking captures it.
/// - Dragging beyond 6pt transitions seamlessly into area selection with the pixel loupe,
///   opening the editor immediately on mouse-up.
/// - Holding Space during a drag pans the selection rectangle; Space before drag toggles
///   Auto / Area-only; arrow keys nudge 1pt (Shift = 10pt); Tab cycles overlapping windows;
///   D arms a 3s/5s self-timer; S switches to vertical Scrolling Capture.
enum ScreenshotSelector {
    /// The lit pane of the brand mark (DESIGN §12), not a status: the selector says "gtmux".
    static let brand = Theme.Status.workingNS
    /// Preserve Gtmux's own visible windows (HQ, Pane Browser, menubar popover) in the frozen display.
    static let freezeExcludesOwnApp = false

    static func run(output: URL, completion: @escaping (CaptureOutcome) -> Void) {
        Task { @MainActor in
            let frozen: Freeze
            do {
                frozen = try await Freeze.make(cache: ShareableContentCache.shared, excludeOwnApp: freezeExcludesOwnApp)
            } catch {
                DiagLog.act("act.screenshot.freeze", target: "", outcome: "failed", "fell back to the system selector",
                            ["error": error.localizedDescription])
                ScreenshotCapture.run(output: output, completion: completion)
                return
            }
            SelectionSession(freeze: frozen, output: output, completion: completion).begin()
        }
    }
}

/// Overlay callbacks; existing methods stay source-compatible with test recorders, while
/// newer Route-A callbacks carry default implementations.
protocol SelectionViewDelegate: AnyObject {
    func pointerEntered(_ view: SelectionView)
    func mode(_ windowMode: Bool)
    func cancel()
    func select(_ rect: CGRect, on display: FrozenDisplay)
    func select(window info: WindowInfo, scale: CGFloat)
    func setCaptureMode(_ mode: CaptureOverlayMode)
    func cycleSelfTimer()
    func selectScrollArea(_ rect: CGRect, on display: FrozenDisplay)
    func selectScrollWindow(_ info: WindowInfo, on display: FrozenDisplay)
}

extension SelectionViewDelegate {
    func setCaptureMode(_ mode: CaptureOverlayMode) {}
    func cycleSelfTimer() {}
    func selectScrollArea(_ rect: CGRect, on display: FrozenDisplay) {}
    func selectScrollWindow(_ info: WindowInfo, on display: FrozenDisplay) {}
}

final class SelectionSession: SelectionViewDelegate {
    private var freeze: Freeze?
    private let output: URL
    private let completion: (CaptureOutcome) -> Void
    private var windows: [SelectionWindow] = []
    private var views: [SelectionView] = []
    private var finished = false
    private var timerState = SelfTimerState()
    private var countdownTask: Task<Void, Never>?
    private var localMoveMonitor: Any?
    private var globalMoveMonitor: Any?
    private let previousApp = NSWorkspace.shared.frontmostApplication
    private let wasAppActive = NSApp.isActive
    private weak var previousKeyWindow: NSWindow? = NSApp.keyWindow
    private static var current: SelectionSession?

    init(freeze: Freeze, output: URL, completion: @escaping (CaptureOutcome) -> Void) {
        self.freeze = freeze
        self.output = output
        self.completion = completion
    }

    func begin() {
        Self.current = self
        guard let freeze else { return cancel() }
        for d in freeze.displays {
            let w = SelectionWindow.makeOverlay(for: d.screen)
            let v = SelectionView(display: d, windows: freeze.windows, delegate: self)
            w.contentView = v
            windows.append(w)
            views.append(v)
        }
        let overlayIDs = Set(windows.compactMap { $0.windowNumber > 0 ? CGWindowID($0.windowNumber) : nil })
        for v in views { v.excludedWindowIDs = overlayIDs }

        // Order overlays front and assign key/firstResponder BEFORE any app activation so macOS
        // stays on the current Space and never raises or jumps to another Gtmux window (e.g. gtmux HQ).
        for w in windows { w.orderFrontRegardless() }
        let mouse = NSEvent.mouseLocation
        let start = windows.first { NSMouseInRect(mouse, $0.frame, false) } ?? windows.first
        start?.makeKey()
        if let startView = start?.contentView as? SelectionView {
            start?.makeFirstResponder(startView)
        }
        if !wasAppActive {
            NSApp.activate(ignoringOtherApps: true)
            start?.makeKey()
            if let startView = start?.contentView as? SelectionView {
                start?.makeFirstResponder(startView)
            }
        }
        SelectionView.cursor.set()
        for v in views { v.pointerMoved(toGlobal: mouse) }
        installMoveMonitors()
    }

    private func installMoveMonitors() {
        let syncPointer: () -> Void = { [weak self] in
            guard let self, !self.finished else { return }
            let mouse = NSEvent.mouseLocation
            for v in self.views {
                v.pointerMoved(toGlobal: mouse)
            }
        }
        localMoveMonitor = NSEvent.addLocalMonitorForEvents(matching: [.mouseMoved]) { event in
            syncPointer()
            return event
        }
        globalMoveMonitor = NSEvent.addGlobalMonitorForEvents(matching: [.mouseMoved]) { _ in
            DispatchQueue.main.async(execute: syncPointer)
        }
    }

    func pointerEntered(_ view: SelectionView) {
        view.window?.makeKey()
        view.window?.makeFirstResponder(view)
        SelectionView.cursor.set()
        for v in views where v !== view { v.clearPointer() }
    }

    func mode(_ windowMode: Bool) {
        for v in views { v.windowMode = windowMode }
    }

    func setCaptureMode(_ mode: CaptureOverlayMode) {
        for v in views { v.captureMode = mode }
    }

    func cycleSelfTimer() {
        let secs = timerState.cyclePreset()
        for v in views { v.timerDelaySeconds = secs }
    }

    func cancel() {
        countdownTask?.cancel()
        countdownTask = nil
        finish(.cancelled)
        if !wasAppActive {
            previousApp?.activate()
        } else {
            previousKeyWindow?.makeKey()
        }
    }

    func select(_ rect: CGRect, on display: FrozenDisplay) {
        if timerState.delaySeconds > 0 {
            let delay = timerState.delaySeconds
            runDelayedCapture(seconds: delay) { [weak self] in
                self?.captureFreshArea(rect, onDisplayID: display.displayID, scale: display.scale)
            }
            return
        }
        guard let cut = SelectionGeometry.crop(display.image, rect: rect, scale: display.scale) else { return cancel() }
        let size = CGSize(width: CGFloat(cut.width) / display.scale, height: CGFloat(cut.height) / display.scale)
        write(cut, pointSize: size)
    }

    func select(window info: WindowInfo, scale: CGFloat) {
        if timerState.delaySeconds > 0 {
            let delay = timerState.delaySeconds
            runDelayedCapture(seconds: delay) { [weak self] in
                self?.captureWindowLive(info, scale: scale, fresh: true)
            }
            return
        }
        captureWindowLive(info, scale: scale, fresh: false)
    }

    func selectScrollArea(_ rect: CGRect, on display: FrozenDisplay) {
        guard let shareable = freeze?.shareable else { return cancel() }
        close()
        freeze = nil
        let out = output
        Task { @MainActor [weak self] in
            ScreenshotScrollSession.begin(
                display: display,
                localRect: rect,
                shareable: shareable,
                output: out,
                completion: { [weak self] outcome in self?.report(outcome) }
            )
        }
    }

    func selectScrollWindow(_ info: WindowInfo, on display: FrozenDisplay) {
        let local = SelectionGeometry.local(info.bounds, displayBounds: display.bounds)
            .intersection(CGRect(origin: .zero, size: display.bounds.size))
        guard !local.isNull, local.width >= 32, local.height >= 32 else { return cancel() }
        selectScrollArea(local, on: display)
    }

    private func captureWindowLive(_ info: WindowInfo, scale: CGFloat, fresh: Bool) {
        let cachedShareable = fresh ? nil : freeze?.shareable
        close()
        freeze = nil
        Task { @MainActor in
            do {
                let scWindow: SCWindow
                if let existing = cachedShareable?.windows.first(where: { $0.windowID == info.id }) {
                    scWindow = existing
                } else if let refreshed = try await ShareableContentCache.shared.window(id: info.id) {
                    scWindow = refreshed
                } else {
                    return report(.failed("The selected window is no longer available"))
                }
                let targetSize = fresh && scWindow.frame.width > 0 && scWindow.frame.height > 0
                    ? scWindow.frame.size
                    : info.bounds.size
                let targetScale: CGFloat = {
                    guard fresh else { return scale }
                    let match = NSScreen.screens.first { screen in
                        guard let id = screen.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? CGDirectDisplayID else {
                            return false
                        }
                        return CGDisplayBounds(id).intersects(scWindow.frame)
                    }
                    return match?.backingScaleFactor ?? scale
                }()
                let config = ScreenshotCapture.configuration(pointSize: targetSize, scale: targetScale, window: true)
                let image = try await SCScreenshotManager.captureImage(
                    contentFilter: SCContentFilter(desktopIndependentWindow: scWindow), configuration: config)
                self.write(image, pointSize: targetSize)
            } catch {
                self.report(.failed(error.localizedDescription))
            }
        }
    }

    private func captureFreshArea(_ rect: CGRect, onDisplayID displayID: CGDirectDisplayID, scale: CGFloat) {
        Task { @MainActor in
            do {
                let fresh = try await Freeze.make(cache: ShareableContentCache.shared, excludeOwnApp: ScreenshotSelector.freezeExcludesOwnApp)
                guard let d = fresh.displays.first(where: { $0.displayID == displayID }),
                      let cut = SelectionGeometry.crop(d.image, rect: rect, scale: d.scale) else {
                    return report(.failed("Could not capture region after delay"))
                }
                let size = CGSize(width: CGFloat(cut.width) / d.scale, height: CGFloat(cut.height) / d.scale)
                self.write(cut, pointSize: size)
            } catch {
                self.report(.failed(error.localizedDescription))
            }
        }
    }

    @MainActor
    private final class CountdownCancelState {
        var cancelled = false
    }

    private func runDelayedCapture(seconds: Int, action: @escaping @MainActor () -> Void) {
        close()
        // Release full-resolution frozen display buffers before sleeping through the self-timer.
        freeze = nil
        previousApp?.activate()
        countdownTask = Task { @MainActor [weak self] in
            let badge = CountdownOverlayPanel(seconds: seconds)
            badge.show()
            let cancelState = CountdownCancelState()
            let localMonitor = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { event in
                if event.keyCode == 53 {
                    cancelState.cancelled = true
                    return nil
                }
                return event
            }
            let globalMonitor = NSEvent.addGlobalMonitorForEvents(matching: .keyDown) { event in
                guard event.keyCode == 53 else { return }
                Task { @MainActor in cancelState.cancelled = true }
            }
            defer {
                if let localMonitor { NSEvent.removeMonitor(localMonitor) }
                if let globalMonitor { NSEvent.removeMonitor(globalMonitor) }
                badge.closePanel()
            }
            for remaining in stride(from: seconds, through: 1, by: -1) {
                if cancelState.cancelled || Task.isCancelled {
                    self?.report(.cancelled)
                    return
                }
                badge.update(seconds: remaining)
                for _ in 0..<10 {
                    if cancelState.cancelled || Task.isCancelled {
                        self?.report(.cancelled)
                        return
                    }
                    try? await Task.sleep(nanoseconds: 100_000_000)
                }
            }
            if cancelState.cancelled || Task.isCancelled {
                self?.report(.cancelled)
                return
            }
            badge.closePanel()
            try? await Task.sleep(nanoseconds: 80_000_000)
            if cancelState.cancelled || Task.isCancelled {
                self?.report(.cancelled)
                return
            }
            action()
        }
    }

    private func write(_ image: CGImage, pointSize: CGSize) {
        close()
        guard let png = AnnotationRenderer.pngData(image, pointSize: pointSize) else {
            return report(.failed("Could not encode the capture"))
        }
        do {
            try png.write(to: output, options: .atomic)
            report(.image(output))
        } catch {
            report(.failed(error.localizedDescription))
        }
    }

    private func finish(_ outcome: CaptureOutcome) {
        close()
        report(outcome)
    }

    private func close() {
        if let localMoveMonitor {
            NSEvent.removeMonitor(localMoveMonitor)
            self.localMoveMonitor = nil
        }
        if let globalMoveMonitor {
            NSEvent.removeMonitor(globalMoveMonitor)
            self.globalMoveMonitor = nil
        }
        for w in windows { w.orderOut(nil) }
        windows.removeAll()
        views.removeAll()
    }

    private func report(_ outcome: CaptureOutcome) {
        guard !finished else { return }
        finished = true
        Self.current = nil
        completion(outcome)
    }
}

/// Minimal floating non-activating countdown badge shown during a `D` self-timer delay.
@MainActor
private final class CountdownOverlayPanel {
    private var panel: NSPanel?
    private let label = NSTextField(labelWithString: "")

    init(seconds: Int) {
        label.font = NSFont.monospacedDigitSystemFont(ofSize: 34, weight: .bold)
        label.textColor = .white
        label.alignment = .center
        label.stringValue = "\(seconds)"
    }

    func show() {
        let screen = NSScreen.screens.first { NSMouseInRect(NSEvent.mouseLocation, $0.frame, false) } ?? NSScreen.main
        let frame = screen.map(ScreenshotLayout.safeVisibleFrame(for:)) ?? NSRect(x: 0, y: 0, width: 1280, height: 800)
        let size = NSSize(width: 84, height: 84)
        let rect = NSRect(x: frame.midX - size.width / 2, y: frame.midY - size.height / 2, width: size.width, height: size.height)
        let p = NSPanel(contentRect: rect, styleMask: [.nonactivatingPanel, .borderless], backing: .buffered, defer: false)
        p.level = .screenSaver
        p.isOpaque = false
        p.backgroundColor = .clear
        p.ignoresMouseEvents = true
        p.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary]
        let box = NSView(frame: NSRect(origin: .zero, size: size))
        box.wantsLayer = true
        box.layer?.backgroundColor = NSColor(white: 0.08, alpha: 0.82).cgColor
        box.layer?.cornerRadius = 20
        box.layer?.borderWidth = 1.5
        box.layer?.borderColor = ScreenshotSelector.brand.cgColor
        label.frame = NSRect(x: 0, y: 20, width: size.width, height: 44)
        box.addSubview(label)
        p.contentView = box
        p.orderFrontRegardless()
        panel = p
    }

    func update(seconds: Int) {
        label.stringValue = "\(seconds)"
    }

    func closePanel() {
        panel?.orderOut(nil)
        panel = nil
    }
}

/// A borderless non-activating panel that accepts keyboard focus on the active Space
/// without raising other Gtmux windows or switching Spaces.
final class SelectionWindow: NSPanel {
    override var canBecomeKey: Bool { true }
    override var canBecomeMain: Bool { false }

    static func makeOverlay(for screen: NSScreen) -> SelectionWindow {
        let w = SelectionWindow(
            contentRect: screen.frame,
            styleMask: [.borderless, .nonactivatingPanel],
            backing: .buffered,
            defer: false,
            screen: screen
        )
        w.setFrame(screen.frame, display: false)
        w.isFloatingPanel = true
        w.becomesKeyOnlyIfNeeded = false
        w.hidesOnDeactivate = false
        w.level = .screenSaver
        w.isOpaque = true
        w.backgroundColor = .black
        w.hasShadow = false
        w.acceptsMouseMovedEvents = true
        w.isReleasedWhenClosed = false
        w.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .stationary, .ignoresCycle]
        return w
    }
}

// MARK: overlay — layer-backed, zero CPU redraw on pointer movement

final class SelectionView: NSView {
    let display: FrozenDisplay
    private let windows: [WindowInfo]
    private weak var session: SelectionViewDelegate?

    static let loupeCells = 15
    static let loupeSize = CGSize(width: 135, height: 135)
    private static let readoutFont = NSFont.monospacedDigitSystemFont(ofSize: 11.5, weight: .medium)
    private static let modePillFont = NSFont.systemFont(ofSize: 12, weight: .medium)

    private let picture = CALayer()
    private let dim = CAShapeLayer()
    private let guides = CAShapeLayer()
    private let outline = CAShapeLayer()
    private let loupe = CALayer()
    private let loupePixels = CALayer()
    private let loupeGrid = CAShapeLayer()
    private let loupeCenter = CAShapeLayer()
    private let readoutBg = CALayer()
    private let readoutSwatch = CALayer()
    private let readout = CATextLayer()
    private let readoutSep = CALayer()
    private let readoutColor = CATextLayer()
    private let modePillBg = CALayer()
    private let modePill = CATextLayer()

    var readoutText: String { (readout.string as? String) ?? "" }
    var readoutColorHex: String? { readoutColor.isHidden ? nil : (readoutColor.string as? String) }
    private(set) var sampledColor: SampledPixelColor?
    var readoutFrame: CGRect { readoutBg.frame }
    var modePillText: String { (modePill.string as? String) ?? "" }
    var modePillFrame: CGRect { modePillBg.frame }
    var loupeShowsPixels: Bool { !loupe.isHidden && loupePixels.contents != nil }
    var copyColorPasteboard: NSPasteboard = .general
    private var copiedColorFeedback: String?
    private var copiedColorResetWork: DispatchWorkItem?
    /// Test hook to simulate displays with a specific notch/menu-bar inset.
    var topSafeInsetOverride: CGFloat? {
        didSet { refresh() }
    }
    /// Overlay window IDs excluded from window hover hit-testing while keeping own ordinary windows selectable.
    var excludedWindowIDs: Set<CGWindowID> = []

    var effectiveTopSafeInset: CGFloat {
        if let override = topSafeInsetOverride { return max(0, override) }
        return SelectionGeometry.topSafeInset(
            screenFrame: display.screen.frame,
            visibleFrame: display.screen.visibleFrame,
            safeAreaTop: display.screen.safeAreaInsets.top
        )
    }

    private(set) var pointer: CGPoint?
    private(set) var dragStart: CGPoint?
    private(set) var selection: CGRect?
    private(set) var hoveredWindow: WindowInfo?
    private var hoveredCandidates: [WindowInfo] = []
    private var hoveredIndex: Int = 0
    private var isDraggingArea = false
    private var panningSpaceHeld = false
    private var panLastPointer: CGPoint?

    /// Preserved for existing callers/tests; setting `true` locks window highlight, `false` returns to Auto/Area.
    var windowMode = false {
        didSet {
            if windowMode { captureMode = .auto }
            refresh()
        }
    }

    var captureMode: CaptureOverlayMode = .auto {
        didSet {
            if captureMode == .areaOnly {
                hoveredWindow = nil
                hoveredCandidates = []
                hoveredIndex = 0
            } else if let p = pointer {
                updateHoveredWindow(at: p)
            }
            refresh()
        }
    }

    var timerDelaySeconds: Int = 0 {
        didSet { refresh() }
    }

    init(display: FrozenDisplay, windows: [WindowInfo], delegate: SelectionViewDelegate?) {
        self.display = display
        self.windows = windows
        self.session = delegate
        super.init(frame: NSRect(origin: .zero, size: display.screen.frame.size))
        let root = CALayer()
        root.isGeometryFlipped = true
        layer = root
        wantsLayer = true
        let scale = display.scale
        picture.contents = display.image
        picture.contentsScale = scale
        picture.frame = bounds
        picture.contentsGravity = .resize
        dim.fillRule = .evenOdd
        dim.fillColor = NSColor(white: 0, alpha: 0.32).cgColor
        guides.strokeColor = ScreenshotSelector.brand.withAlphaComponent(0.75).cgColor
        guides.lineWidth = 1
        outline.strokeColor = ScreenshotSelector.brand.cgColor
        outline.fillColor = nil
        outline.lineWidth = 1.75
        loupe.backgroundColor = NSColor.black.cgColor
        loupe.cornerRadius = 10
        loupe.masksToBounds = true
        loupe.borderColor = NSColor(white: 1, alpha: 0.9).cgColor
        loupe.borderWidth = 1.5
        loupePixels.magnificationFilter = .nearest
        loupeGrid.strokeColor = NSColor(white: 1, alpha: 0.10).cgColor
        loupeGrid.lineWidth = 0.5
        loupeCenter.strokeColor = ScreenshotSelector.brand.cgColor
        loupeCenter.fillColor = nil
        loupeCenter.lineWidth = 1.5
        loupe.addSublayer(loupePixels)
        loupe.addSublayer(loupeGrid)
        loupe.addSublayer(loupeCenter)
        readoutBg.backgroundColor = NSColor(white: 0.06, alpha: 0.86).cgColor
        readoutBg.cornerRadius = 12
        readoutBg.borderWidth = 0.75
        readoutBg.borderColor = NSColor(white: 1, alpha: 0.16).cgColor
        readoutBg.shadowColor = NSColor.black.cgColor
        readoutBg.shadowOpacity = 0.28
        readoutBg.shadowRadius = 6
        readoutBg.shadowOffset = CGSize(width: 0, height: 2)
        readoutSwatch.cornerRadius = 5
        readoutSwatch.borderWidth = 1
        readoutSwatch.borderColor = NSColor(white: 1, alpha: 0.45).cgColor
        readout.fontSize = Self.readoutFont.pointSize
        readout.font = Self.readoutFont
        readout.foregroundColor = NSColor.white.cgColor
        readout.alignmentMode = .left
        readout.contentsScale = scale
        readoutSep.backgroundColor = NSColor(white: 1, alpha: 0.18).cgColor
        readoutColor.fontSize = Self.readoutFont.pointSize
        readoutColor.font = Self.readoutFont
        readoutColor.foregroundColor = NSColor(white: 0.92, alpha: 1).cgColor
        readoutColor.alignmentMode = .left
        readoutColor.contentsScale = scale
        readoutBg.addSublayer(readoutSwatch)
        readoutBg.addSublayer(readout)
        readoutBg.addSublayer(readoutSep)
        readoutBg.addSublayer(readoutColor)

        modePillBg.backgroundColor = NSColor(white: 0.08, alpha: 0.86).cgColor
        modePillBg.cornerRadius = 14
        modePillBg.borderWidth = 0.75
        modePillBg.borderColor = NSColor(white: 1, alpha: 0.16).cgColor
        modePillBg.shadowColor = NSColor.black.cgColor
        modePillBg.shadowOpacity = 0.30
        modePillBg.shadowRadius = 10
        modePillBg.shadowOffset = CGSize(width: 0, height: 3)
        modePill.fontSize = Self.modePillFont.pointSize
        modePill.font = Self.modePillFont
        modePill.foregroundColor = NSColor.white.cgColor
        modePill.alignmentMode = .center
        modePill.contentsScale = scale
        modePillBg.addSublayer(modePill)

        for l in [picture, dim, guides, outline, loupe, readoutBg, modePillBg] as [CALayer] {
            l.contentsScale = scale
            root.addSublayer(l)
        }
        for l in [loupePixels, loupeGrid, loupeCenter, readoutSwatch, readout, readoutSep, readoutColor, modePill] as [CALayer] {
            l.contentsScale = scale
        }
        buildLoupeGrid()
        refresh()
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    override var isFlipped: Bool { true }
    override var acceptsFirstResponder: Bool { true }
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }

    override func updateTrackingAreas() {
        super.updateTrackingAreas()
        for t in trackingAreas { removeTrackingArea(t) }
        addTrackingArea(NSTrackingArea(rect: bounds, options: [.mouseMoved, .mouseEnteredAndExited, .activeAlways, .inVisibleRect, .cursorUpdate],
                                       owner: self, userInfo: nil))
    }

    override func cursorUpdate(with event: NSEvent) { Self.cursor.set() }
    override func resetCursorRects() { addCursorRect(bounds, cursor: Self.cursor) }

    static let cursor: NSCursor = {
        let side: CGFloat = 23, mid = side / 2
        let img = NSImage(size: NSSize(width: side, height: side), flipped: false) { _ in
            for (color, width) in [(NSColor(white: 0, alpha: 0.6), CGFloat(3)), (ScreenshotSelector.brand, CGFloat(1))] {
                color.setStroke()
                let p = NSBezierPath()
                p.lineWidth = width
                p.move(to: NSPoint(x: mid, y: 0)); p.line(to: NSPoint(x: mid, y: mid - 3))
                p.move(to: NSPoint(x: mid, y: mid + 3)); p.line(to: NSPoint(x: mid, y: side))
                p.move(to: NSPoint(x: 0, y: mid)); p.line(to: NSPoint(x: mid - 3, y: mid))
                p.move(to: NSPoint(x: mid + 3, y: mid)); p.line(to: NSPoint(x: side, y: mid))
                p.stroke()
            }
            return true
        }
        return NSCursor(image: img, hotSpot: NSPoint(x: mid, y: mid))
    }()

    // MARK: pointer

    private func local(_ event: NSEvent) -> CGPoint { convert(event.locationInWindow, from: nil) }

    func pointerMoved(toGlobal g: NSPoint) {
        guard let w = window, NSMouseInRect(g, w.frame, false) else { return clearPointer() }
        let wasNil = pointer == nil
        let inWindow = w.convertPoint(fromScreen: g)
        if wasNil {
            w.makeKey()
            w.makeFirstResponder(self)
        }
        track(convert(inWindow, from: nil))
    }

    func clearPointer() {
        guard pointer != nil else { return }
        pointer = nil
        refresh()
    }

    override func mouseMoved(with event: NSEvent) { track(local(event)) }
    override func mouseEntered(with event: NSEvent) {
        session?.pointerEntered(self)
        track(local(event))
    }

    private func track(_ p: CGPoint) {
        pointer = p
        if !isDraggingArea && (windowMode || captureMode == .auto || captureMode == .scroll) {
            updateHoveredWindow(at: p)
        }
        refresh()
    }

    private func updateHoveredWindow(at p: CGPoint) {
        let global = CGPoint(x: p.x + display.bounds.minX, y: p.y + display.bounds.minY)
        let list = SelectionGeometry.windows(at: global, in: windows, excludingPID: nil, excludingWindowIDs: excludedWindowIDs)
        if list != hoveredCandidates {
            hoveredCandidates = list
            hoveredIndex = 0
        }
        hoveredWindow = hoveredCandidates.indices.contains(hoveredIndex) ? hoveredCandidates[hoveredIndex] : list.first
    }

    override func mouseDown(with event: NSEvent) {
        window?.makeKey()
        let p = local(event)
        pointer = p
        if windowMode { return }
        dragStart = p
        selection = nil
        isDraggingArea = false
        panningSpaceHeld = false
        panLastPointer = nil
        refresh()
    }

    override func mouseDragged(with event: NSEvent) {
        let p = local(event)
        pointer = p
        guard let s = dragStart else { return }
        if !isDraggingArea && SelectionGeometry.isDrag(from: s, to: p) {
            isDraggingArea = true
            hoveredWindow = nil
        }
        guard isDraggingArea else { return }
        if panningSpaceHeld, let prev = panLastPointer, let current = selection {
            let delta = CGVector(dx: p.x - prev.x, dy: p.y - prev.y)
            let moved = SelectionGeometry.translated(current, by: delta, within: bounds)
            selection = moved
            // Keep dragStart anchored at the corner opposite `p` so releasing Space continues smoothly.
            dragStart = CGPoint(
                x: p.x >= moved.midX ? moved.minX : moved.maxX,
                y: p.y >= moved.midY ? moved.minY : moved.maxY
            )
            panLastPointer = p
        } else {
            selection = SelectionGeometry.rect(from: s, to: p, in: bounds)
            panLastPointer = p
        }
        refresh()
    }

    override func mouseUp(with event: NSEvent) {
        let p = local(event)
        defer {
            dragStart = nil
            isDraggingArea = false
            panningSpaceHeld = false
            panLastPointer = nil
        }
        if windowMode {
            if let w = hoveredWindow ?? windowUnder(p) {
                if captureMode == .scroll { session?.selectScrollWindow(w, on: display) }
                else { session?.select(window: w, scale: display.scale) }
            }
            return
        }
        if isDraggingArea, let r = selection, r.width >= 4, r.height >= 4 {
            if captureMode == .scroll {
                session?.selectScrollArea(r, on: display)
            } else {
                session?.select(r, on: display)
            }
            return
        }
        // Route-A Auto click without drag: capture hovered window naturally when one exists.
        if (captureMode == .auto || captureMode == .scroll), let w = hoveredWindow ?? windowUnder(p) {
            if captureMode == .scroll {
                session?.selectScrollWindow(w, on: display)
            } else {
                session?.select(window: w, scale: display.scale)
            }
            return
        }
        selection = nil
        refresh()
    }

    override func keyDown(with event: NSEvent) {
        switch event.keyCode {
        case 53: // Esc
            session?.cancel()
        case 49: // Space
            if isDraggingArea {
                panningSpaceHeld = true
                panLastPointer = pointer
            } else if dragStart == nil {
                // Keep Space toggling windowMode for explicit window lock & backward-compat tests.
                session?.mode(!windowMode)
            }
        case 48: // Tab: cycle overlapping windows under the pointer
            if !isDraggingArea && !hoveredCandidates.isEmpty {
                let delta = event.modifierFlags.contains(.shift) ? -1 : 1
                hoveredIndex = (hoveredIndex + delta + hoveredCandidates.count) % hoveredCandidates.count
                hoveredWindow = hoveredCandidates[hoveredIndex]
                refresh()
            }
        case 123, 124, 125, 126: // Arrow keys: 1pt / Shift = 10pt nudge
            let step: CGFloat = event.modifierFlags.contains(.shift) ? 10 : 1
            let dx: CGFloat = event.keyCode == 123 ? -step : (event.keyCode == 124 ? step : 0)
            let dy: CGFloat = event.keyCode == 126 ? -step : (event.keyCode == 125 ? step : 0)
            nudge(dx: dx, dy: dy)
        default:
            let ch = event.charactersIgnoringModifiers?.lowercased() ?? ""
            if ch == "s" && !isDraggingArea {
                let next: CaptureOverlayMode = captureMode == .scroll ? .auto : .scroll
                session?.setCaptureMode(next)
            } else if ch == "d" && !isDraggingArea {
                session?.cycleSelfTimer()
            } else if ch == "a" && !isDraggingArea {
                let next: CaptureOverlayMode = captureMode == .areaOnly ? .auto : .areaOnly
                session?.setCaptureMode(next)
            } else if ch == "c" && !isDraggingArea {
                copyCurrentColor()
            } else {
                super.keyDown(with: event)
            }
        }
    }

    override func keyUp(with event: NSEvent) {
        if event.keyCode == 49 {
            panningSpaceHeld = false
        } else {
            super.keyUp(with: event)
        }
    }

    func nudge(dx: CGFloat, dy: CGFloat) {
        guard let p = pointer else { return }
        let next = SelectionGeometry.nudgedPoint(p, dx: dx, dy: dy, within: bounds)
        pointer = next
        if isDraggingArea, let s = dragStart {
            if panningSpaceHeld, let cur = selection {
                selection = SelectionGeometry.translated(cur, by: CGVector(dx: dx, dy: dy), within: bounds)
            } else {
                selection = SelectionGeometry.rect(from: s, to: next, in: bounds)
            }
        } else if windowMode || captureMode == .auto || captureMode == .scroll {
            updateHoveredWindow(at: next)
        }
        refresh()
    }

    func copyCurrentColor() {
        guard let color = sampledColor else { return }
        copyColorPasteboard.clearContents()
        copyColorPasteboard.setString(color.hex, forType: .string)
        copiedColorResetWork?.cancel()
        copiedColorFeedback = L10n.shared.tr("Copied \(color.hex)", "已复制 \(color.hex)")
        refresh()
        let work = DispatchWorkItem { [weak self] in
            self?.copiedColorFeedback = nil
            self?.refresh()
        }
        copiedColorResetWork = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.1, execute: work)
    }

    override func cancelOperation(_ sender: Any?) { session?.cancel() }

    private func windowUnder(_ p: CGPoint) -> WindowInfo? {
        let global = CGPoint(x: p.x + display.bounds.minX, y: p.y + display.bounds.minY)
        return SelectionGeometry.window(at: global, in: windows, excludingPID: nil, excludingWindowIDs: excludedWindowIDs)
    }

    private static func measuredTextSize(_ text: String, font: NSFont) -> CGSize {
        let size = (text as NSString).size(withAttributes: [.font: font])
        return CGSize(width: ceil(size.width), height: ceil(size.height))
    }

    // MARK: drawing

    private func buildLoupeGrid() {
        let n = Self.loupeCells, size = Self.loupeSize, cell = size.width / CGFloat(n)
        let grid = CGMutablePath()
        for i in 1..<n {
            let v = CGFloat(i) * cell
            grid.move(to: CGPoint(x: v, y: 0)); grid.addLine(to: CGPoint(x: v, y: size.height))
            grid.move(to: CGPoint(x: 0, y: v)); grid.addLine(to: CGPoint(x: size.width, y: v))
        }
        loupeGrid.path = grid
        loupeGrid.frame = CGRect(origin: .zero, size: size)
        loupeCenter.frame = CGRect(origin: .zero, size: size)
        let c = CGFloat(n / 2) * cell
        loupeCenter.path = CGPath(rect: CGRect(x: c, y: c, width: cell, height: cell), transform: nil)
    }

    func refresh() {
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        defer { CATransaction.commit() }
        picture.frame = bounds

        let showingWindow = !isDraggingArea && (windowMode || captureMode == .auto || captureMode == .scroll) && hoveredWindow != nil
        let hole: CGRect? = isDraggingArea
            ? selection
            : (showingWindow ? hoveredWindow.map { SelectionGeometry.local($0.bounds, displayBounds: display.bounds) } : selection)

        let dimPath = CGMutablePath()
        dimPath.addRect(bounds)
        if let h = hole { dimPath.addRect(h) }
        dim.path = dimPath
        dim.frame = bounds
        outline.frame = bounds
        outline.path = hole.map { CGPath(rect: $0, transform: nil) }

        // Subtle top-center mode hint capsule placed strictly below the camera notch & menu bar.
        let topSafe = effectiveTopSafeInset
        var activeHudFrame: CGRect?
        if pointer != nil {
            let l = L10n.shared
            var parts: [String] = []
            switch captureMode {
            case .scroll:
                parts.append(l.tr("Scroll Capture · Click window or drag area", "滚动长截图 · 点击窗口或框选区域"))
            case .areaOnly:
                parts.append(l.tr("Area Only · Drag to capture · C copy color", "纯区域模式 · 拖拽框选 · C 复制色值"))
            case .auto:
                parts.append(l.tr("Click window · Drag area · S scroll · D timer · C color", "单击截窗口 · 拖拽框选 · S 滚动长图 · D 延时 · C 取色"))
            }
            if timerDelaySeconds > 0 {
                parts.append(l.tr("Timer: \(timerDelaySeconds)s", "延时 \(timerDelaySeconds)s"))
            }
            let pillText = parts.joined(separator: "  ·  ")
            let textSize = Self.measuredTextSize(pillText, font: Self.modePillFont)
            let pillHeight: CGFloat = 28
            let hudRect = SelectionGeometry.topHudFrame(
                contentWidth: textSize.width + 32,
                pillHeight: pillHeight,
                bounds: bounds.size,
                topSafeInset: topSafe
            )
            modePill.string = pillText
            modePillBg.isHidden = false
            modePillBg.frame = hudRect
            let textY = ((pillHeight - textSize.height) / 2).rounded()
            modePill.frame = CGRect(x: 12, y: textY, width: max(1, hudRect.width - 24), height: textSize.height + 2)
            activeHudFrame = hudRect
        } else {
            modePillBg.isHidden = true
        }

        guard let p = pointer else {
            guides.path = nil
            loupe.isHidden = true
            readoutBg.isHidden = true
            sampledColor = nil
            return
        }

        let showLoupe = !windowMode && (!showingWindow || isDraggingArea)
        let g = CGMutablePath()
        if showLoupe {
            g.move(to: CGPoint(x: 0, y: p.y.rounded() + 0.5)); g.addLine(to: CGPoint(x: bounds.width, y: p.y.rounded() + 0.5))
            g.move(to: CGPoint(x: p.x.rounded() + 0.5, y: 0)); g.addLine(to: CGPoint(x: p.x.rounded() + 0.5, y: bounds.height))
        }
        guides.path = g
        guides.frame = bounds

        loupe.isHidden = !showLoupe
        let frame = SelectionGeometry.loupeFrame(pointer: p, size: Self.loupeSize, in: bounds.size, topSafeInset: topSafe)
        loupe.frame = frame
        if showLoupe {
            let sample = SelectionGeometry.loupeSample(at: p, scale: display.scale, cells: Self.loupeCells)
            let img = CGRect(x: 0, y: 0, width: display.image.width, height: display.image.height)
            let visible = sample.intersection(img)
            let cell = Self.loupeSize.width / CGFloat(Self.loupeCells)
            if !visible.isNull, let crop = display.image.cropping(to: visible) {
                loupePixels.contents = crop
                loupePixels.frame = CGRect(x: (visible.minX - sample.minX) * cell, y: (visible.minY - sample.minY) * cell,
                                           width: visible.width * cell, height: visible.height * cell)
            } else {
                loupePixels.contents = nil
            }
        }

        readoutBg.isHidden = false
        let text: String
        if let s = selection, isDraggingArea {
            let dims = "\(Int(s.width.rounded())) × \(Int(s.height.rounded()))"
            text = panningSpaceHeld ? "\(dims) · \(Int(s.minX.rounded())), \(Int(s.minY.rounded()))" : dims
        } else if windowMode, let w = hoveredWindow {
            text = "\(Int(w.bounds.width)) × \(Int(w.bounds.height))"
        } else if showingWindow, let w = hoveredWindow {
            text = "\(Int(p.x.rounded())), \(Int(p.y.rounded())) · \(Int(w.bounds.width)) × \(Int(w.bounds.height))"
        } else {
            text = "\(Int(p.x.rounded())), \(Int(p.y.rounded()))"
        }

        let liveColor = SelectionGeometry.sampleColor(in: display.image, at: p, scale: display.scale)
        sampledColor = liveColor
        let colorLabel = copiedColorFeedback ?? liveColor?.hex

        readout.string = text
        let mainTextSize = Self.measuredTextSize(text, font: Self.readoutFont)
        let readoutHeight: CGFloat = 24
        let padX: CGFloat = 10
        let swatchSize: CGFloat = 10
        let swatchGap: CGFloat = 6
        let sepGap: CGFloat = 7

        var totalWidth = padX * 2 + mainTextSize.width
        var colorTextSize = CGSize.zero
        let showColor = (liveColor != nil) && (colorLabel != nil)
        if showColor, let hex = colorLabel {
            colorTextSize = Self.measuredTextSize(hex, font: Self.readoutFont)
            totalWidth += swatchSize + swatchGap + sepGap + 1 + sepGap + colorTextSize.width
        }

        let readoutSize = CGSize(width: max(72, ceil(totalWidth)), height: readoutHeight)
        let label = SelectionGeometry.readoutFrame(
            pointer: p,
            loupeFrame: showLoupe ? frame : nil,
            size: readoutSize,
            bounds: bounds.size,
            topSafeInset: topSafe,
            avoidingTopHud: activeHudFrame
        )
        readoutBg.frame = label

        var cursorX = padX
        if showColor, let color = liveColor, let hex = colorLabel {
            readoutSwatch.isHidden = false
            readoutSwatch.backgroundColor = color.cgColor
            readoutSwatch.borderColor = color.isLight
                ? NSColor(white: 0, alpha: 0.35).cgColor
                : NSColor(white: 1, alpha: 0.45).cgColor
            readoutSwatch.frame = CGRect(
                x: cursorX,
                y: ((readoutHeight - swatchSize) / 2).rounded(),
                width: swatchSize,
                height: swatchSize
            )
            cursorX += swatchSize + swatchGap

            let mainY = ((readoutHeight - mainTextSize.height) / 2).rounded()
            readout.frame = CGRect(x: cursorX, y: mainY, width: mainTextSize.width + 2, height: mainTextSize.height + 2)
            cursorX += mainTextSize.width + sepGap

            readoutSep.isHidden = false
            readoutSep.frame = CGRect(x: cursorX, y: 6, width: 1, height: readoutHeight - 12)
            cursorX += 1 + sepGap

            readoutColor.isHidden = false
            readoutColor.string = hex
            readoutColor.foregroundColor = copiedColorFeedback != nil
                ? ScreenshotSelector.brand.cgColor
                : NSColor(white: 0.92, alpha: 1).cgColor
            let colorY = ((readoutHeight - colorTextSize.height) / 2).rounded()
            readoutColor.frame = CGRect(x: cursorX, y: colorY, width: colorTextSize.width + 2, height: colorTextSize.height + 2)
        } else {
            readoutSwatch.isHidden = true
            readoutSep.isHidden = true
            readoutColor.isHidden = true
            let mainY = ((readoutHeight - mainTextSize.height) / 2).rounded()
            readout.frame = CGRect(x: padX, y: mainY, width: max(1, label.width - padX * 2), height: mainTextSize.height + 2)
        }
    }
}
