import AppKit
import Combine
import GtmuxScreenshot
import ScreenCaptureKit
import SwiftUI

/// Observable state for the floating vertical scrolling capture control bar.
@MainActor
final class ScreenshotScrollState: ObservableObject {
    @Published var pixelWidth: Int = 0
    @Published var stitchedHeight: Int = 0
    @Published var framesAccepted: Int = 0
    @Published var isFull: Bool = false
    @Published var isAutoScrolling: Bool = false
    @Published var speed: Double = 1.0
    @Published var accessibilityGranted: Bool
    @Published var statusNote: String?

    init(accessibilityGranted: Bool = AutoScroller.isAccessibilityGranted) {
        self.accessibilityGranted = accessibilityGranted
    }
}

/// Non-activating, non-key floating border panel for scrolling capture so showing the capture
/// frame never activates Gtmux or raises other open menubar windows.
final class ScrollOverlayPanel: NSPanel {
    override var canBecomeKey: Bool { false }
    override var canBecomeMain: Bool { false }

    static func makeBorderOverlay(frame: NSRect) -> ScrollOverlayPanel {
        let w = ScrollOverlayPanel(
            contentRect: frame,
            styleMask: [.nonactivatingPanel, .borderless],
            backing: .buffered,
            defer: false
        )
        w.level = .floating
        w.isFloatingPanel = true
        w.hidesOnDeactivate = false
        w.isOpaque = false
        w.backgroundColor = .clear
        w.hasShadow = false
        w.ignoresMouseEvents = true
        w.isReleasedWhenClosed = false
        w.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .stationary, .ignoresCycle]
        return w
    }
}

/// Non-activating, non-key floating HUD panel for the scrolling capture control bar so clicking
/// Pause/Auto/Speed/Done/Cancel never activates Gtmux or pulls other menubar windows forward.
final class ScrollControlPanel: NSPanel {
    override var canBecomeKey: Bool { false }
    override var canBecomeMain: Bool { false }

    static func makeControlBar(frame: NSRect) -> ScrollControlPanel {
        let panel = ScrollControlPanel(
            contentRect: frame,
            styleMask: [.nonactivatingPanel, .borderless],
            backing: .buffered,
            defer: false
        )
        panel.level = .floating
        panel.isFloatingPanel = true
        panel.hidesOnDeactivate = false
        panel.becomesKeyOnlyIfNeeded = true
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = true
        panel.isReleasedWhenClosed = false
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .stationary, .ignoresCycle]
        return panel
    }
}

/// Interactive vertical downward scrolling capture controller.
/// Streams the chosen display region or window through `ScrollingCaptureEngine`,
/// drives optional Accessibility-gated `AutoScroller` with instant user takeover,
/// and hands the stitched PNG directly to the existing screenshot editor.
@MainActor
final class ScreenshotScrollSession {
    private static var current: ScreenshotScrollSession?

    private let engine: ScrollingCaptureEngine
    private let scroller: AutoScroller
    private let state: ScreenshotScrollState
    private let output: URL
    private let completion: (CaptureOutcome) -> Void
    private var frameWindow: ScrollOverlayPanel?
    private var barWindow: ScrollControlPanel?
    private var barHost: NSHostingView<ScreenshotScrollBarView>?
    private var barLayoutContext: (regionCenterX: CGFloat, regionBottomY: CGFloat, regionTopY: CGFloat, safeFrame: NSRect)?
    private var barSizeCancellable: AnyCancellable?
    private var localKeyMonitor: Any?
    private var globalKeyMonitor: Any?
    private var stopping = false
    private var finished = false

    init(
        display: FrozenDisplay,
        localRect: CGRect,
        output: URL,
        scroller: AutoScroller? = nil,
        completion: @escaping (CaptureOutcome) -> Void
    ) {
        let globalQuartz = localRect.offsetBy(dx: display.bounds.minX, dy: display.bounds.minY)
        self.engine = ScrollingCaptureEngine(pointWidth: localRect.width, scale: display.scale)
        self.scroller = scroller ?? AutoScroller(areaQuartz: globalQuartz)
        self.state = ScreenshotScrollState()
        self.output = output
        self.completion = completion
        self.scroller.shouldIgnoreLocalWindow = { [weak self] window in
            guard let window else { return false }
            return window === self?.barWindow || window is ScrollControlPanel
        }
        self.scroller.onStop = { [weak self] reason in
            Task { @MainActor in
                guard let self else { return }
                self.state.isAutoScrolling = false
                let l = L10n.shared
                switch reason {
                case .reachedEnd:
                    self.state.statusNote = l.tr("Reached bottom", "已滚到底部")
                case .heightLimit:
                    self.state.statusNote = l.tr("Max height reached", "已达最大高度")
                case .userScroll, .userClick, .userKey:
                    self.state.statusNote = l.tr("Paused — scroll manually or resume", "已暂停，可手动滚动或继续")
                case .accessibilityDenied:
                    self.state.accessibilityGranted = false
                    self.state.statusNote = l.tr("Grant Accessibility for auto-scroll; scroll manually now", "未开启辅助功能，请手动滚动")
                case .cancelled:
                    break
                }
            }
        }
    }

    static func begin(
        display: FrozenDisplay,
        localRect: CGRect,
        shareable: SCShareableContent,
        output: URL,
        completion: @escaping (CaptureOutcome) -> Void
    ) {
        let session = ScreenshotScrollSession(display: display, localRect: localRect, output: output, completion: completion)
        current = session
        session.start(display: display, localRect: localRect, shareable: shareable)
    }

    private func start(display: FrozenDisplay, localRect: CGRect, shareable: SCShareableContent) {
        guard let scDisplay = shareable.displays.first(where: { $0.displayID == display.displayID }) else {
            finish(.failed("Display unavailable for scrolling capture"))
            return
        }
        showFrameOverlay(display: display, localRect: localRect)
        showControlBar(display: display, localRect: localRect)
        installKeys()

        let overlayIDs: Set<CGWindowID> = Set([frameWindow, barWindow].compactMap { win in
            guard let n = win?.windowNumber, n > 0 else { return nil }
            return CGWindowID(n)
        })
        let pxW = max(8, Int((localRect.width * display.scale).rounded()))
        let pxH = max(16, Int((localRect.height * display.scale).rounded()))

        Task { [weak self] in
            guard let self else { return }
            var liveShareable = shareable
            await self.performStartup(
                refreshShareable: {
                    // Refresh shareable content once after ordering overlays so only the scroll
                    // frame and control bar are excluded while Gtmux windows (e.g. gtmux HQ) stay visible.
                    liveShareable = (try? await ShareableContentCache.shared.fresh()) ?? shareable
                },
                startEngine: {
                    let liveDisplay = liveShareable.displays.first(where: { $0.displayID == display.displayID }) ?? scDisplay
                    let excludedWindows = liveShareable.windows.filter { overlayIDs.contains($0.windowID) }
                    let filter = SCContentFilter(display: liveDisplay, excludingWindows: excludedWindows)
                    try await self.engine.start(
                        filter: filter,
                        sourceRect: localRect,
                        pixelWidth: pxW,
                        pixelHeight: pxH,
                        onProgress: { [weak self] progress in
                            Task { @MainActor in
                                guard let self, !self.finished, !self.stopping else { return }
                                self.state.pixelWidth = progress.width
                                self.state.stitchedHeight = progress.stitchedHeight
                                self.state.framesAccepted = progress.framesAccepted
                                self.state.isFull = progress.isFull
                                self.scroller.observeStitcher(step: progress.step)
                                if progress.isFull {
                                    self.state.statusNote = L10n.shared.tr("Max height reached", "已达最大高度")
                                }
                            }
                        },
                        onStopped: { [weak self] err in
                            Task { @MainActor in
                                guard let self, !self.finished, !self.stopping else { return }
                                if let err {
                                    self.finish(.failed(err.localizedDescription))
                                }
                            }
                        }
                    )
                },
                cancelEngine: {
                    await self.engine.cancel()
                }
            )
        }
    }

    func performStartup(
        refreshShareable: () async -> Void,
        startEngine: () async throws -> Void,
        cancelEngine: () async -> Void,
        autoScrollDelayNs: UInt64 = 180_000_000
    ) async {
        do {
            await refreshShareable()
            guard !self.finished, !self.stopping else { return }
            try await startEngine()
            if self.finished || self.stopping {
                await cancelEngine()
                return
            }
            // If Accessibility is granted, begin smooth auto-scroll automatically after the first frame settles.
            if self.state.accessibilityGranted {
                if autoScrollDelayNs > 0 {
                    try? await Task.sleep(nanoseconds: autoScrollDelayNs)
                }
                self.startDeferredAutoScrollIfActive()
            }
        } catch {
            guard !self.finished, !self.stopping else { return }
            self.finish(.failed(error.localizedDescription))
        }
    }

    func startDeferredAutoScrollIfActive() {
        if !finished, !stopping {
            toggleAutoScroll()
        }
    }

    private func toggleAutoScroll() {
        if scroller.isRunning {
            scroller.stop(reason: .cancelled)
            state.isAutoScrolling = false
        } else {
            scroller.config.speedMultiplier = state.speed
            if scroller.start(monitorUserTakeover: true) {
                state.isAutoScrolling = true
                state.statusNote = nil
            }
        }
    }

    private func setSpeed(_ speed: Double) {
        state.speed = speed
        scroller.config.speedMultiplier = speed
    }

    private func completeCapture() {
        guard !finished, !stopping else { return }
        stopping = true
        scroller.stop(reason: nil)
        tearDownWindows()
        let outURL = output
        Task {
            guard let (image, pointSize) = await engine.stopAndCompose() else {
                finish(.failed("No stitched image captured"))
                return
            }
            let writeResult: Result<URL, Error> = await Task.detached(priority: .userInitiated) {
                guard let png = AnnotationRenderer.pngData(image, pointSize: pointSize) else {
                    return .failure(NSError(domain: "GtmuxScreenshot", code: 1,
                                            userInfo: [NSLocalizedDescriptionKey: "No stitched image captured"]))
                }
                do {
                    try ScreenshotCapture.writeTemporaryPNG(png, to: outURL)
                    return .success(outURL)
                } catch {
                    return .failure(error)
                }
            }.value
            switch writeResult {
            case .success(let savedURL):
                finish(.image(savedURL))
            case .failure(let error):
                finish(.failed(error.localizedDescription))
            }
        }
    }

    func cancelCapture() {
        guard !finished, !stopping else { return }
        stopping = true
        scroller.stop(reason: nil)
        tearDownWindows()
        Task {
            await engine.cancel()
            finish(.cancelled)
        }
    }

    func finish(_ outcome: CaptureOutcome) {
        guard !finished else { return }
        finished = true
        stopping = true
        scroller.stop(reason: nil)
        tearDownWindows()
        Self.current = nil
        completion(outcome)
    }

    func tearDownWindows() {
        scroller.stop(reason: nil)
        barSizeCancellable?.cancel()
        barSizeCancellable = nil
        if let localKeyMonitor {
            NSEvent.removeMonitor(localKeyMonitor)
            self.localKeyMonitor = nil
        }
        if let globalKeyMonitor {
            NSEvent.removeMonitor(globalKeyMonitor)
            self.globalKeyMonitor = nil
        }
        frameWindow?.orderOut(nil)
        frameWindow = nil
        barWindow?.orderOut(nil)
        barWindow = nil
        barHost = nil
        barLayoutContext = nil
    }

    private func installKeys() {
        localKeyMonitor = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { [weak self] event in
            guard let self else { return event }
            switch event.keyCode {
            case 53: // Esc
                self.cancelCapture()
                return nil
            case 36, 76: // Return / Enter
                self.completeCapture()
                return nil
            default:
                return event
            }
        }
        // Global fallback so Esc/Return work while the user is actively scrolling another app.
        globalKeyMonitor = NSEvent.addGlobalMonitorForEvents(matching: .keyDown) { [weak self] event in
            let code = event.keyCode
            guard code == 53 || code == 36 || code == 76 else { return }
            Task { @MainActor [weak self] in
                guard let self, !self.finished, !self.stopping else { return }
                if code == 53 {
                    self.cancelCapture()
                } else {
                    self.completeCapture()
                }
            }
        }
    }

    private func showFrameOverlay(display: FrozenDisplay, localRect: CGRect) {
        // Convert top-left localRect into Cocoa bottom-left screen coordinates.
        let screenFrame = display.screen.frame
        let cocoaRect = NSRect(
            x: screenFrame.minX + localRect.minX - 2,
            y: screenFrame.maxY - localRect.maxY - 2,
            width: localRect.width + 4,
            height: localRect.height + 4
        )
        let w = ScrollOverlayPanel.makeBorderOverlay(frame: cocoaRect)
        let border = NSView(frame: NSRect(origin: .zero, size: cocoaRect.size))
        border.wantsLayer = true
        border.layer?.borderColor = ScreenshotSelector.brand.cgColor
        border.layer?.borderWidth = 2
        border.layer?.cornerRadius = 4
        w.contentView = border
        w.orderFrontRegardless()
        frameWindow = w
    }

    /// Computes the floating control bar frame clamped inside the display's safe visible area.
    static func barFrame(
        fittingSize: CGSize,
        regionCenterX: CGFloat,
        regionBottomY: CGFloat,
        regionTopY: CGFloat,
        safeFrame: NSRect
    ) -> NSRect {
        let maxW = max(120, safeFrame.width - 24)
        let maxH = max(48, safeFrame.height - 24)
        let barW = min(max(360, fittingSize.width), maxW)
        let barH = min(max(48, fittingSize.height), maxH)
        let minX = safeFrame.minX + 12
        let maxX = max(minX, safeFrame.maxX - barW - 12)
        let x = min(max(regionCenterX - barW / 2, minX), maxX)
        let minY = safeFrame.minY + 12
        let maxY = max(minY, safeFrame.maxY - barH - 12)
        var y = regionBottomY - barH - 12
        if y < minY {
            y = min(maxY, max(minY, regionTopY + 12))
        }
        return NSRect(x: x.rounded(), y: y.rounded(), width: barW.rounded(), height: barH.rounded())
    }

    private func resizeControlBar() {
        guard let panel = barWindow, let host = barHost, let ctx = barLayoutContext else { return }
        host.layoutSubtreeIfNeeded()
        let frame = Self.barFrame(
            fittingSize: host.fittingSize,
            regionCenterX: ctx.regionCenterX,
            regionBottomY: ctx.regionBottomY,
            regionTopY: ctx.regionTopY,
            safeFrame: ctx.safeFrame
        )
        if panel.frame != frame {
            panel.setFrame(frame, display: true)
        }
    }

    private func showControlBar(display: FrozenDisplay, localRect: CGRect) {
        let view = ScreenshotScrollBarView(
            state: state,
            l10n: L10n.shared,
            onToggleAuto: { [weak self] in self?.toggleAutoScroll() },
            onSpeed: { [weak self] s in self?.setSpeed(s) },
            onDone: { [weak self] in self?.completeCapture() },
            onCancel: { [weak self] in self?.cancelCapture() }
        )
        let host = NSHostingView(rootView: view)
        let screenFrame = ScreenshotLayout.safeVisibleFrame(for: display.screen)
        let regionCenterX = display.screen.frame.minX + localRect.midX
        let regionBottomY = display.screen.frame.maxY - localRect.maxY
        let regionTopY = display.screen.frame.maxY - localRect.minY
        barLayoutContext = (regionCenterX, regionBottomY, regionTopY, screenFrame)
        let initialFrame = Self.barFrame(
            fittingSize: host.fittingSize,
            regionCenterX: regionCenterX,
            regionBottomY: regionBottomY,
            regionTopY: regionTopY,
            safeFrame: screenFrame
        )
        let panel = ScrollControlPanel.makeControlBar(frame: initialFrame)
        panel.contentView = host
        panel.orderFrontRegardless()
        barWindow = panel
        barHost = host
        barSizeCancellable = state.objectWillChange
            .receive(on: DispatchQueue.main)
            .sink { [weak self] _ in
                DispatchQueue.main.async { self?.resizeControlBar() }
            }
    }
}

struct ScreenshotScrollBarView: View {
    @ObservedObject var state: ScreenshotScrollState
    @ObservedObject var l10n: L10n
    let onToggleAuto: () -> Void
    let onSpeed: (Double) -> Void
    let onDone: () -> Void
    let onCancel: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 10) {
                HStack(spacing: 6) {
                    Image(systemName: "scroll")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Color(nsColor: ScreenshotSelector.brand))
                    Text(sizeLabel)
                        .font(.system(size: 12.5, weight: .medium).monospacedDigit())
                        .foregroundStyle(.primary)
                }
                Divider().frame(height: 16)
                if state.accessibilityGranted {
                    Button(action: onToggleAuto) {
                        Label(
                            state.isAutoScrolling ? l10n.tr("Pause", "暂停") : l10n.tr("Auto Scroll", "自动滚动"),
                            systemImage: state.isAutoScrolling ? "pause.fill" : "play.fill"
                        )
                        .font(.system(size: 12, weight: .medium))
                    }
                    .controlSize(.small)
                    HStack(spacing: 2) {
                        ForEach([1.0, 1.5, 2.0], id: \.self) { mult in
                            Button(mult == 1.5 ? "1.5×" : "\(Int(mult))×") { onSpeed(mult) }
                                .buttonStyle(.plain)
                                .font(.system(size: 11, weight: state.speed == mult ? .semibold : .regular).monospacedDigit())
                                .padding(.horizontal, 5)
                                .padding(.vertical, 3)
                                .background(
                                    RoundedRectangle(cornerRadius: 5, style: .continuous)
                                        .fill(state.speed == mult ? Color.accentColor.opacity(0.18) : Color.clear)
                                )
                        }
                    }
                } else {
                    Text(l10n.tr("Scroll manually", "请手动滚动"))
                        .font(.system(size: 12))
                        .foregroundStyle(.secondary)
                }
                Spacer(minLength: 4)
                Button(l10n.tr("Cancel", "取消"), action: onCancel)
                    .controlSize(.small)
                Button(l10n.tr("Done", "完成"), action: onDone)
                    .buttonStyle(.borderedProminent)
                    .controlSize(.small)
                    .disabled(state.stitchedHeight == 0)
            }
            if let note = state.statusNote {
                Text(note)
                    .font(.system(size: 11))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 9)
        .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).strokeBorder(Color.primary.opacity(0.12)))
    }

    private var sizeLabel: String {
        guard state.stitchedHeight > 0 else {
            return l10n.tr("Starting…", "准备中…")
        }
        return "\(state.pixelWidth) × \(state.stitchedHeight) px"
    }
}
