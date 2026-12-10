import AppKit
import CoreGraphics
import ScreenCaptureKit

/// Shared ScreenCaptureKit stream configuration builder for SDR captures.
public enum ScreenshotCaptureConfig {
    public static func make(pointSize: CGSize, scale: CGFloat, window: Bool) -> SCStreamConfiguration {
        let config = SCStreamConfiguration()
        config.width = max(1, Int((pointSize.width * scale).rounded()))
        config.height = max(1, Int((pointSize.height * scale).rounded()))
        config.showsCursor = false
        config.ignoreShadowsSingleWindow = window
        config.captureResolution = .best
        if #available(macOS 15.0, *) {
            config.captureDynamicRange = .SDR
        }
        return config
    }
}

/// Caches `SCShareableContent` off the hotkey critical path so repeated screenshots avoid
/// round-tripping through the system privacy daemon on every invocation.
@MainActor
public final class ShareableContentCache {
    public static let shared = ShareableContentCache()

    private var cached: SCShareableContent?
    private var screenObserver: NSObjectProtocol?
    private let fetcher: () async throws -> SCShareableContent

    public init(fetcher: @escaping () async throws -> SCShareableContent = {
        try await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: false)
    }) {
        self.fetcher = fetcher
        screenObserver = NotificationCenter.default.addObserver(
            forName: NSApplication.didChangeScreenParametersNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            Task { @MainActor in self?.invalidate() }
        }
    }

    deinit {
        if let screenObserver { NotificationCenter.default.removeObserver(screenObserver) }
    }

    public var hasCachedValue: Bool { cached != nil }

    public func invalidate() {
        cached = nil
    }

    /// Returns cached content or fetches once on miss.
    public func current() async throws -> SCShareableContent {
        if let cached { return cached }
        let fetched = try await fetcher()
        cached = fetched
        return fetched
    }

    /// Forces a single fresh fetch (e.g. when a newly opened window is missing from cache).
    public func fresh() async throws -> SCShareableContent {
        cached = nil
        return try await current()
    }

    /// Looks up this app's `SCRunningApplication` so capture filters can exclude its windows.
    public func ownApplication() async throws -> SCRunningApplication? {
        let pid = ProcessInfo.processInfo.processIdentifier
        if let own = try await current().applications.first(where: { $0.processID == pid }) {
            return own
        }
        return try await fresh().applications.first(where: { $0.processID == pid })
    }

    /// Resolves a window by ID, refreshing once on cache miss.
    public func window(id: CGWindowID) async throws -> SCWindow? {
        if let hit = try await current().windows.first(where: { $0.windowID == id }) {
            return hit
        }
        return try await fresh().windows.first(where: { $0.windowID == id })
    }

    /// Resolves a display by ID, refreshing once on cache miss.
    public func display(id: CGDirectDisplayID) async throws -> SCDisplay? {
        if let hit = try await current().displays.first(where: { $0.displayID == id }) {
            return hit
        }
        return try await fresh().displays.first(where: { $0.displayID == id })
    }
}

public struct FrozenDisplay {
    public let screen: NSScreen
    public let displayID: CGDirectDisplayID
    /// Display rectangle in global Quartz coordinates (top-left of main display).
    public let bounds: CGRect
    public let scale: CGFloat
    public let image: CGImage

    public init(screen: NSScreen, displayID: CGDirectDisplayID, bounds: CGRect, scale: CGFloat, image: CGImage) {
        self.screen = screen
        self.displayID = displayID
        self.bounds = bounds
        self.scale = scale
        self.image = image
    }
}

/// Snapshot of all active displays frozen in parallel, plus front-to-back window list.
public struct Freeze {
    public let displays: [FrozenDisplay]
    public let windows: [WindowInfo]
    public let shareable: SCShareableContent

    public init(displays: [FrozenDisplay], windows: [WindowInfo], shareable: SCShareableContent) {
        self.displays = displays
        self.windows = windows
        self.shareable = shareable
    }

    @MainActor
    public static func make(
        cache: ShareableContentCache? = nil,
        excludeOwnApp: Bool = false,
        excludingWindowIDs: Set<CGWindowID> = []
    ) async throws -> Freeze {
        let cache = cache ?? ShareableContentCache.shared
        let windows = Self.windowList()
        var content = try await cache.current()
        let screens = NSScreen.screens
        let screenEntries: [(NSScreen, CGDirectDisplayID, CGFloat, CGRect)] = screens.compactMap { screen in
            guard let id = screen.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? CGDirectDisplayID else { return nil }
            return (screen, id, screen.backingScaleFactor, CGDisplayBounds(id))
        }
        // If a newly attached display is missing from cached content, refresh once.
        let missingDisplay = screenEntries.contains { entry in
            !content.displays.contains { $0.displayID == entry.1 }
        }
        if missingDisplay {
            content = try await cache.fresh()
        }
        let pid = ProcessInfo.processInfo.processIdentifier
        let excludedApps: [SCRunningApplication] = excludeOwnApp
            ? content.applications.filter { $0.processID == pid }
            : []
        let excludedWindows: [SCWindow] = excludingWindowIDs.isEmpty
            ? []
            : content.windows.filter { excludingWindowIDs.contains($0.windowID) }

        // Prepare per-display capture inputs on MainActor, then capture all displays concurrently.
        struct CaptureJob: @unchecked Sendable {
            let index: Int
            let screen: NSScreen
            let displayID: CGDirectDisplayID
            let bounds: CGRect
            let scale: CGFloat
            let filter: SCContentFilter
            let config: SCStreamConfiguration
        }

        var jobs: [CaptureJob] = []
        for (idx, (screen, id, scale, bounds)) in screenEntries.enumerated() {
            guard let scDisplay = content.displays.first(where: { $0.displayID == id }) else { continue }
            let filter: SCContentFilter
            if !excludedApps.isEmpty {
                filter = SCContentFilter(display: scDisplay, excludingApplications: excludedApps, exceptingWindows: [])
            } else {
                filter = SCContentFilter(display: scDisplay, excludingWindows: excludedWindows)
            }
            let config = ScreenshotCaptureConfig.make(pointSize: screen.frame.size, scale: scale, window: false)
            jobs.append(CaptureJob(index: idx, screen: screen, displayID: id, bounds: bounds, scale: scale, filter: filter, config: config))
        }

        var indexedResults: [(Int, FrozenDisplay)] = []
        try await withThrowingTaskGroup(of: (Int, FrozenDisplay).self) { group in
            for job in jobs {
                group.addTask {
                    let image = try await SCScreenshotManager.captureImage(contentFilter: job.filter, configuration: job.config)
                    let frozen = FrozenDisplay(screen: job.screen, displayID: job.displayID, bounds: job.bounds, scale: job.scale, image: image)
                    return (job.index, frozen)
                }
            }
            for try await pair in group {
                indexedResults.append(pair)
            }
        }
        let displays = indexedResults.sorted { $0.0 < $1.0 }.map(\.1)
        guard !displays.isEmpty else {
            throw NSError(domain: "gtmux.screenshot", code: 1, userInfo: [NSLocalizedDescriptionKey: "No display could be captured"])
        }
        return Freeze(displays: displays, windows: windows, shareable: content)
    }

    public static func windowList() -> [WindowInfo] {
        let raw = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
        return raw.compactMap { w in
            guard let id = w[kCGWindowNumber as String] as? CGWindowID,
                  let b = w[kCGWindowBounds as String] as? [String: CGFloat],
                  let layer = w[kCGWindowLayer as String] as? Int,
                  let pid = w[kCGWindowOwnerPID as String] as? pid_t else { return nil }
            let title = (w[kCGWindowName as String] as? String) ?? ""
            return WindowInfo(id: id,
                              bounds: CGRect(x: b["X"] ?? 0, y: b["Y"] ?? 0, width: b["Width"] ?? 0, height: b["Height"] ?? 0),
                              layer: layer, pid: pid, title: title)
        }
    }
}
