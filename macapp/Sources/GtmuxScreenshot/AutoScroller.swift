import AppKit
import ApplicationServices
import CoreGraphics
import CoreMedia
import CoreVideo
import Foundation
import ScreenCaptureKit

public struct AutoScrollConfig: Equatable, Sendable {
    public var speedMultiplier: Double
    /// Synthetic wheel tick interval in seconds.
    public var tickInterval: TimeInterval
    /// Base scroll points posted per tick at 1.0x speed.
    public var basePixelsPerTick: Int32
    /// Consecutive unchanged ticks before auto-scroll decides the bottom was reached.
    public var maxStallTicks: Int

    public init(speedMultiplier: Double = 1.0, tickInterval: TimeInterval = 0.08,
                basePixelsPerTick: Int32 = 42, maxStallTicks: Int = 10) {
        self.speedMultiplier = min(max(0.5, speedMultiplier), 3.0)
        self.tickInterval = max(0.02, tickInterval)
        self.basePixelsPerTick = max(8, basePixelsPerTick)
        self.maxStallTicks = max(2, maxStallTicks)
    }
}

public enum AutoScrollStopReason: String, Equatable, Sendable {
    case userClick
    case userKey
    case userScroll
    case reachedEnd
    case heightLimit
    case cancelled
    case accessibilityDenied
}

/// Accessibility-gated vertical downward auto-scroller that posts synthetic wheel events
/// tagged with a private marker so user input immediately triggers clean takeover.
public final class AutoScroller {
    /// Non-prompting Accessibility preflight check.
    public static var isAccessibilityGranted: Bool { AXIsProcessTrusted() }

    /// Private user-data tag on synthetic wheel events so we never confuse our own events with user scrolling.
    public static let syntheticEventTag: Int64 = 0x4754_5343 // "GTSC"

    public var config: AutoScrollConfig
    public var onStop: ((AutoScrollStopReason) -> Void)?
    /// Optional predicate returning `true` for app-owned control windows (e.g. floating HUD bar)
    /// whose local events should not interrupt auto-scrolling.
    public var shouldIgnoreLocalWindow: (@MainActor (NSWindow?) -> Bool)?
    public private(set) var isRunning = false

    private let targetPointQuartz: CGPoint
    private let accessibilityCheck: () -> Bool
    private let postWheel: (CGPoint, Int32) -> Bool
    private var timerTask: Task<Void, Never>?
    private var globalEventMonitor: Any?
    private var localEventMonitor: Any?
    private var stallTicks = 0

    var hasGlobalEventMonitor: Bool { globalEventMonitor != nil }
    var hasLocalEventMonitor: Bool { localEventMonitor != nil }

    /// - Parameter areaQuartz: Target scroll area in global Quartz points (top-left origin).
    public init(
        areaQuartz: CGRect,
        config: AutoScrollConfig = AutoScrollConfig(),
        accessibilityCheck: @escaping () -> Bool = { AutoScroller.isAccessibilityGranted },
        shouldIgnoreLocalWindow: (@MainActor (NSWindow?) -> Bool)? = nil,
        postWheel: ((CGPoint, Int32) -> Bool)? = nil
    ) {
        self.targetPointQuartz = CGPoint(x: areaQuartz.midX, y: areaQuartz.midY)
        self.config = config
        self.accessibilityCheck = accessibilityCheck
        self.shouldIgnoreLocalWindow = shouldIgnoreLocalWindow
        self.postWheel = postWheel ?? Self.defaultPostWheel
    }

    deinit {
        timerTask?.cancel()
        let globalMonitor = globalEventMonitor
        let localMonitor = localEventMonitor
        if globalMonitor != nil || localMonitor != nil {
            DispatchQueue.main.async {
                if let globalMonitor { NSEvent.removeMonitor(globalMonitor) }
                if let localMonitor { NSEvent.removeMonitor(localMonitor) }
            }
        }
    }

    @MainActor
    @discardableResult
    public func start(monitorUserTakeover: Bool = true) -> Bool {
        guard !isRunning else { return true }
        guard accessibilityCheck() else {
            onStop?(.accessibilityDenied)
            return false
        }
        isRunning = true
        stallTicks = 0

        if monitorUserTakeover {
            let mask: NSEvent.EventTypeMask = [.leftMouseDown, .rightMouseDown, .keyDown, .scrollWheel]
            globalEventMonitor = NSEvent.addGlobalMonitorForEvents(matching: mask) { [weak self] event in
                Task { @MainActor [weak self] in
                    _ = self?.handleMonitoredEvent(event, isLocal: false)
                }
            }
            localEventMonitor = NSEvent.addLocalMonitorForEvents(matching: mask) { [weak self] event in
                if Thread.isMainThread {
                    MainActor.assumeIsolated {
                        _ = self?.handleMonitoredEvent(event, isLocal: true)
                    }
                } else {
                    Task { @MainActor [weak self] in
                        _ = self?.handleMonitoredEvent(event, isLocal: true)
                    }
                }
                return event
            }
        }

        timerTask = Task { @MainActor [weak self] in
            while let self, self.isRunning, !Task.isCancelled {
                let delta = -Int32((Double(self.config.basePixelsPerTick) * self.config.speedMultiplier).rounded())
                _ = self.postWheel(self.targetPointQuartz, delta)
                let ns = UInt64(self.config.tickInterval * 1_000_000_000)
                try? await Task.sleep(nanoseconds: ns)
            }
        }
        return true
    }

    /// Evaluates a global or local input event and pauses auto-scroll on genuine user takeover.
    @MainActor
    @discardableResult
    public func handleMonitoredEvent(_ event: NSEvent, isLocal: Bool) -> AutoScrollStopReason? {
        guard isRunning else { return nil }
        if event.type == .scrollWheel,
           let cg = event.cgEvent,
           cg.getIntegerValueField(.eventSourceUserData) == Self.syntheticEventTag {
            return nil
        }
        if isLocal, shouldIgnoreLocalWindow?(event.window) == true {
            return nil
        }
        let reason: AutoScrollStopReason
        switch event.type {
        case .leftMouseDown, .rightMouseDown: reason = .userClick
        case .keyDown: reason = .userKey
        default: reason = .userScroll
        }
        stop(reason: reason)
        return reason
    }

    /// Feeds stitcher progress so auto-scroll halts automatically at the page bottom or height cap.
    @MainActor
    public func observeStitcher(step: ScrollStitcher.Step) {
        guard isRunning else { return }
        switch step {
        case .scrolled, .started:
            stallTicks = 0
        case .unchanged, .lost:
            stallTicks += 1
            if stallTicks >= config.maxStallTicks {
                stop(reason: .reachedEnd)
            }
        case .full:
            stop(reason: .heightLimit)
        }
    }

    @MainActor
    public func stop(reason: AutoScrollStopReason? = .cancelled) {
        let wasRunning = isRunning
        isRunning = false
        timerTask?.cancel()
        timerTask = nil
        if let globalEventMonitor {
            NSEvent.removeMonitor(globalEventMonitor)
            self.globalEventMonitor = nil
        }
        if let localEventMonitor {
            NSEvent.removeMonitor(localEventMonitor)
            self.localEventMonitor = nil
        }
        if wasRunning, let reason {
            onStop?(reason)
        }
    }

    private static func defaultPostWheel(at point: CGPoint, deltaPixels: Int32) -> Bool {
        guard let source = CGEventSource(stateID: .hidSystemState),
              let event = CGEvent(scrollWheelEvent2Source: source, units: .pixel, wheelCount: 1, wheel1: deltaPixels, wheel2: 0, wheel3: 0)
        else { return false }
        event.location = point
        event.setIntegerValueField(.eventSourceUserData, value: syntheticEventTag)
        event.post(tap: .cghidEventTap)
        return true
    }
}

/// Progress snapshot emitted while a scrolling capture session is active.
public struct ScrollCaptureProgress: Sendable {
    public let step: ScrollStitcher.Step
    public let width: Int
    public let stitchedHeight: Int
    public let framesAccepted: Int
    public let isFull: Bool

    public init(step: ScrollStitcher.Step, width: Int, stitchedHeight: Int, framesAccepted: Int, isFull: Bool) {
        self.step = step
        self.width = width
        self.stitchedHeight = stitchedHeight
        self.framesAccepted = framesAccepted
        self.isFull = isFull
    }
}

final class ScrollStreamBox: @unchecked Sendable {
    let startCapture: () async throws -> Void
    let stopCapture: () async throws -> Void

    init(stream: SCStream) {
        self.startCapture = { try await stream.startCapture() }
        self.stopCapture = { try await stream.stopCapture() }
    }

    init(startCapture: @escaping () async throws -> Void, stopCapture: @escaping () async throws -> Void) {
        self.startCapture = startCapture
        self.stopCapture = stopCapture
    }
}

/// ScreenCaptureKit `SCStream`-backed vertical scrolling capture engine shared by the
/// interactive overlay and agent CLI (`gtmux screenshot scroll`).
public final class ScrollingCaptureEngine: NSObject, SCStreamOutput, SCStreamDelegate, @unchecked Sendable {
    private let stitcher: ScrollStitcher
    private let queue = DispatchQueue(label: "dev.ccy.gtmux.scroll-stitch", qos: .userInitiated)
    private let ciContext = CIContext(options: [.useSoftwareRenderer: false])
    private let stateLock = NSLock()
    private var stream: ScrollStreamBox?
    private let scale: CGFloat
    private let pointWidth: CGFloat
    private var onProgress: ((ScrollCaptureProgress) -> Void)?
    private var onStopped: ((Error?) -> Void)?
    private var active = false
    private var cancelled = false

    public init(pointWidth: CGFloat, scale: CGFloat, maxHeight: Int = ScrollStitcher.defaultMaxHeight) {
        self.pointWidth = pointWidth
        self.scale = max(1, scale)
        self.stitcher = ScrollStitcher(maxHeight: maxHeight)
        super.init()
    }

    public func start(
        filter: SCContentFilter,
        sourceRect: CGRect?,
        pixelWidth: Int,
        pixelHeight: Int,
        onProgress: @escaping (ScrollCaptureProgress) -> Void,
        onStopped: @escaping (Error?) -> Void
    ) async throws {
        stateLock.withLock {
            self.cancelled = false
            self.onProgress = onProgress
            self.onStopped = onStopped
            self.active = true
        }

        let config = SCStreamConfiguration()
        config.width = max(8, pixelWidth)
        config.height = max(16, pixelHeight)
        config.showsCursor = false
        config.minimumFrameInterval = CMTime(value: 1, timescale: 20) // up to 20 fps while scrolling
        config.queueDepth = 3
        config.pixelFormat = kCVPixelFormatType_32BGRA
        if let sourceRect {
            config.sourceRect = sourceRect
        }
        if #available(macOS 15.0, *) {
            config.captureDynamicRange = .SDR
        }
        let scStream = SCStream(filter: filter, configuration: config, delegate: self)
        try await startPreparedStream {
            try scStream.addStreamOutput(self, type: .screen, sampleHandlerQueue: self.queue)
            return ScrollStreamBox(stream: scStream)
        }
    }

    func startStreamForTesting(
        prepare: () async throws -> ScrollStreamBox,
        onProgress: @escaping (ScrollCaptureProgress) -> Void = { _ in },
        onStopped: @escaping (Error?) -> Void = { _ in }
    ) async throws {
        stateLock.withLock {
            self.cancelled = false
            self.onProgress = onProgress
            self.onStopped = onStopped
            self.active = true
        }
        try await startPreparedStream(prepare: prepare)
    }

    var hasLiveStreamForTesting: Bool {
        stateLock.withLock { stream != nil }
    }

    private func startPreparedStream(prepare: () async throws -> ScrollStreamBox) async throws {
        do {
            let box = try await prepare()
            let shouldStart: Bool = stateLock.withLock {
                guard !self.cancelled else {
                    self.active = false
                    self.onProgress = nil
                    self.onStopped = nil
                    self.stream = nil
                    return false
                }
                self.stream = box
                return true
            }
            guard shouldStart else { return }
            try await box.startCapture()
            let cancelledInFlight: Bool = stateLock.withLock {
                guard self.cancelled || !self.active else { return false }
                if self.stream === box {
                    self.stream = nil
                }
                self.active = false
                self.onProgress = nil
                self.onStopped = nil
                return true
            }
            if cancelledInFlight {
                try? await box.stopCapture()
            }
        } catch {
            stateLock.withLock {
                self.active = false
                self.onProgress = nil
                self.onStopped = nil
                self.stream = nil
            }
            throw error
        }
    }

    public func stopAndCompose() async -> (CGImage, CGSize)? {
        let activeStream: ScrollStreamBox? = stateLock.withLock {
            active = false
            onProgress = nil
            onStopped = nil
            let current = stream
            stream = nil
            return current
        }
        if let activeStream {
            try? await activeStream.stopCapture()
        }
        return await withCheckedContinuation { cont in
            queue.async { [weak self] in
                guard let self, let image = self.stitcher.compose() else {
                    cont.resume(returning: nil)
                    return
                }
                let size = CGSize(width: CGFloat(image.width) / self.scale, height: CGFloat(image.height) / self.scale)
                cont.resume(returning: (image, size))
            }
        }
    }

    public func cancel() async {
        let activeStream: ScrollStreamBox? = stateLock.withLock {
            cancelled = true
            active = false
            onProgress = nil
            onStopped = nil
            let current = stream
            stream = nil
            return current
        }
        if let activeStream {
            try? await activeStream.stopCapture()
        }
    }

    // MARK: - SCStreamOutput

    public func stream(_ stream: SCStream, didOutputSampleBuffer sampleBuffer: CMSampleBuffer, of type: SCStreamOutputType) {
        let (isActive, handler): (Bool, ((ScrollCaptureProgress) -> Void)?) = stateLock.withLock {
            (active, onProgress)
        }
        guard type == .screen, isActive, sampleBuffer.isValid,
              let attachments = CMSampleBufferGetSampleAttachmentsArray(sampleBuffer, createIfNecessary: false) as? [[SCStreamFrameInfo: Any]],
              let statusRaw = attachments.first?[.status] as? Int,
              let status = SCFrameStatus(rawValue: statusRaw),
              status == .complete,
              let pixelBuffer = CMSampleBufferGetImageBuffer(sampleBuffer) else { return }

        let ciImage = CIImage(cvPixelBuffer: pixelBuffer)
        let rect = CGRect(x: 0, y: 0, width: CVPixelBufferGetWidth(pixelBuffer), height: CVPixelBufferGetHeight(pixelBuffer))
        guard let cg = ciContext.createCGImage(ciImage, from: rect) else { return }
        let step = stitcher.append(cg)
        let st = stitcher.state
        let progress = ScrollCaptureProgress(step: step, width: st.width, stitchedHeight: st.stitchedHeight,
                                             framesAccepted: st.framesAccepted, isFull: st.isFull)
        let stillActive = stateLock.withLock { active }
        guard stillActive, let handler else { return }
        DispatchQueue.main.async { handler(progress) }
    }

    public func stream(_ stream: SCStream, didStopWithError error: Error) {
        let handler: ((Error?) -> Void)? = stateLock.withLock {
            active = false
            let stopped = onStopped
            onProgress = nil
            onStopped = nil
            return stopped
        }
        guard let handler else { return }
        DispatchQueue.main.async { handler(error) }
    }
}
