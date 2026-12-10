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

    static func run(output: URL, completion: @escaping (CaptureOutcome) -> Void) {
        Task { @MainActor in
            let frozen: Freeze
            do {
                frozen = try await Freeze.make(cache: ShareableContentCache.shared, excludeOwnApp: true)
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
    private let freeze: Freeze
    private let output: URL
    private let completion: (CaptureOutcome) -> Void
    private var windows: [NSWindow] = []
    private var views: [SelectionView] = []
    private var finished = false
    private var timerState = SelfTimerState()
    private var countdownTask: Task<Void, Never>?
    private let previousApp = NSWorkspace.shared.frontmostApplication
    private static var current: SelectionSession?

    init(freeze: Freeze, output: URL, completion: @escaping (CaptureOutcome) -> Void) {
        self.freeze = freeze
        self.output = output
        self.completion = completion
    }

    func begin() {
        Self.current = self
        for d in freeze.displays {
            let w = SelectionWindow(contentRect: d.screen.frame, styleMask: .borderless, backing: .buffered, defer: false, screen: d.screen)
            w.setFrame(d.screen.frame, display: false)
            w.level = .screenSaver
            w.isOpaque = true
            w.backgroundColor = .black
            w.hasShadow = false
            w.acceptsMouseMovedEvents = true
            w.isReleasedWhenClosed = false
            w.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .stationary, .ignoresCycle]
            let v = SelectionView(display: d, windows: freeze.windows, delegate: self)
            w.contentView = v
            windows.append(w)
            views.append(v)
        }
        NSApp.activate(ignoringOtherApps: true)
        for w in windows { w.orderFrontRegardless() }
        let mouse = NSEvent.mouseLocation
        let start = windows.first { NSMouseInRect(mouse, $0.frame, false) } ?? windows.first
        start?.makeKey()
        for v in views { v.pointerMoved(toGlobal: mouse) }
    }

    func pointerEntered(_ view: SelectionView) {
        view.window?.makeKey()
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
        previousApp?.activate()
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
                self?.captureWindowLive(info, scale: scale)
            }
            return
        }
        captureWindowLive(info, scale: scale)
    }

    func selectScrollArea(_ rect: CGRect, on display: FrozenDisplay) {
        close()
        let shareable = freeze.shareable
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

    private func captureWindowLive(_ info: WindowInfo, scale: CGFloat) {
        close()
        Task { @MainActor in
            do {
                let scWindow: SCWindow
                if let existing = freeze.shareable.windows.first(where: { $0.windowID == info.id }) {
                    scWindow = existing
                } else if let refreshed = try await ShareableContentCache.shared.window(id: info.id) {
                    scWindow = refreshed
                } else {
                    return report(.failed("The selected window is no longer available"))
                }
                let config = ScreenshotCapture.configuration(pointSize: info.bounds.size, scale: scale, window: true)
                let image = try await SCScreenshotManager.captureImage(
                    contentFilter: SCContentFilter(desktopIndependentWindow: scWindow), configuration: config)
                self.write(image, pointSize: info.bounds.size)
            } catch {
                self.report(.failed(error.localizedDescription))
            }
        }
    }

    private func captureFreshArea(_ rect: CGRect, onDisplayID displayID: CGDirectDisplayID, scale: CGFloat) {
        Task { @MainActor in
            do {
                let fresh = try await Freeze.make(cache: ShareableContentCache.shared, excludeOwnApp: true)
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

    private func runDelayedCapture(seconds: Int, action: @escaping @MainActor () -> Void) {
        close()
        previousApp?.activate()
        countdownTask = Task { @MainActor [weak self] in
            let badge = CountdownOverlayPanel(seconds: seconds)
            badge.show()
            var cancelled = false
            let monitor = NSEvent.addGlobalMonitorForEvents(matching: .keyDown) { event in
                if event.keyCode == 53 { cancelled = true }
            }
            defer {
                if let monitor { NSEvent.removeMonitor(monitor) }
                badge.closePanel()
            }
            for remaining in stride(from: seconds, through: 1, by: -1) {
                if cancelled || Task.isCancelled {
                    self?.report(.cancelled)
                    return
                }
                badge.update(seconds: remaining)
                try? await Task.sleep(nanoseconds: 1_000_000_000)
            }
            if cancelled || Task.isCancelled {
                self?.report(.cancelled)
                return
            }
            badge.closePanel()
            try? await Task.sleep(nanoseconds: 80_000_000)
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
        let frame = screen?.visibleFrame ?? NSRect(x: 0, y: 0, width: 1280, height: 800)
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

/// A borderless window that accepts keyboard focus.
final class SelectionWindow: NSWindow {
    override var canBecomeKey: Bool { true }
    override var canBecomeMain: Bool { true }
}

// MARK: overlay — layer-backed, zero CPU redraw on pointer movement

final class SelectionView: NSView {
    let display: FrozenDisplay
    private let windows: [WindowInfo]
    private weak var session: SelectionViewDelegate?

    static let loupeCells = 15
    static let loupeSize = CGSize(width: 135, height: 135)

    private let picture = CALayer()
    private let dim = CAShapeLayer()
    private let guides = CAShapeLayer()
    private let outline = CAShapeLayer()
    private let loupe = CALayer()
    private let loupePixels = CALayer()
    private let loupeGrid = CAShapeLayer()
    private let loupeCenter = CAShapeLayer()
    private let readout = CATextLayer()
    private let modePill = CATextLayer()

    var readoutText: String { (readout.string as? String) ?? "" }
    var loupeShowsPixels: Bool { !loupe.isHidden && loupePixels.contents != nil }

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
        readout.fontSize = 11
        readout.font = NSFont.monospacedDigitSystemFont(ofSize: 11, weight: .medium)
        readout.foregroundColor = NSColor.white.cgColor
        readout.backgroundColor = NSColor(white: 0, alpha: 0.74).cgColor
        readout.cornerRadius = 5
        readout.alignmentMode = .center
        readout.contentsScale = scale

        modePill.fontSize = 11.5
        modePill.font = NSFont.systemFont(ofSize: 11.5, weight: .medium)
        modePill.foregroundColor = NSColor.white.cgColor
        modePill.backgroundColor = NSColor(white: 0.08, alpha: 0.78).cgColor
        modePill.cornerRadius = 12
        modePill.alignmentMode = .center
        modePill.contentsScale = scale

        for l in [picture, dim, guides, outline, loupe, readout, modePill] as [CALayer] {
            l.contentsScale = scale
            root.addSublayer(l)
        }
        for l in [loupePixels, loupeGrid, loupeCenter] as [CALayer] { l.contentsScale = scale }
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
        let inWindow = w.convertPoint(fromScreen: g)
        track(convert(inWindow, from: nil))
    }

    func clearPointer() {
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
        let list = SelectionGeometry.windows(at: global, in: windows, excludingPID: ProcessInfo.processInfo.processIdentifier)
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

    override func cancelOperation(_ sender: Any?) { session?.cancel() }

    private func windowUnder(_ p: CGPoint) -> WindowInfo? {
        let global = CGPoint(x: p.x + display.bounds.minX, y: p.y + display.bounds.minY)
        return SelectionGeometry.window(at: global, in: windows, excludingPID: ProcessInfo.processInfo.processIdentifier)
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

        // Subtle top-center mode hint pill on the display holding the pointer.
        if pointer != nil {
            let l = L10n.shared
            var parts: [String] = []
            switch captureMode {
            case .scroll:
                parts.append(l.tr("Scroll Capture · Click window or drag area", "滚动长截图 · 点击窗口或框选区域"))
            case .areaOnly:
                parts.append(l.tr("Area Only · Drag to capture", "纯区域模式 · 拖拽框选"))
            case .auto:
                parts.append(l.tr("Click window · Drag area · S scroll · D timer", "单击截窗口 · 拖拽框选 · S 滚动长图 · D 延时"))
            }
            if timerDelaySeconds > 0 {
                parts.append(l.tr("Timer: \(timerDelaySeconds)s", "延时 \(timerDelaySeconds)s"))
            }
            let pillText = parts.joined(separator: "  ·  ")
            modePill.string = pillText
            modePill.isHidden = false
            let pillW = min(bounds.width - 32, max(240, CGFloat(pillText.count) * 7.6 + 28))
            modePill.frame = CGRect(x: (bounds.width - pillW) / 2, y: 18, width: pillW, height: 24)
        } else {
            modePill.isHidden = true
        }

        guard let p = pointer else {
            guides.path = nil
            loupe.isHidden = true
            readout.isHidden = true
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
        let frame = SelectionGeometry.loupeFrame(pointer: p, size: Self.loupeSize, in: bounds.size)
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

        readout.isHidden = false
        let text: String
        if let s = selection, isDraggingArea {
            text = "\(Int(s.width.rounded())) × \(Int(s.height.rounded()))"
        } else if showingWindow, let w = hoveredWindow {
            text = "\(Int(w.bounds.width)) × \(Int(w.bounds.height))"
        } else {
            text = "\(Int(p.x.rounded())), \(Int(p.y.rounded()))"
        }
        readout.string = text
        let width = max(64, CGFloat(text.count) * 7.2 + 14)
        var label: CGRect
        if showLoupe {
            label = CGRect(x: frame.midX - width / 2, y: frame.maxY + 6, width: width, height: 18)
            if label.maxY > bounds.height { label.origin.y = frame.minY - 24 }
        } else {
            label = CGRect(x: min(max(8, p.x + 16), bounds.width - width - 8),
                           y: min(max(50, p.y + 18), bounds.height - 26), width: width, height: 18)
        }
        readout.frame = label
    }
}
