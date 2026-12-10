import CoreGraphics
import Foundation

public struct WindowInfo: Equatable, Sendable {
    public let id: CGWindowID
    /// Global Quartz points (top-left origin of main display).
    public let bounds: CGRect
    public let layer: Int
    public let pid: pid_t
    public let title: String

    public init(id: CGWindowID, bounds: CGRect, layer: Int, pid: pid_t, title: String = "") {
        self.id = id
        self.bounds = bounds
        self.layer = layer
        self.pid = pid
        self.title = title
    }
}

/// Interactive capture overlay mode under Route A.
public enum CaptureOverlayMode: Equatable, Sendable {
    /// Hover highlights the frontmost window; click captures it; dragging >= 6pt switches to area selection.
    case auto
    /// Locks selection to area + loupe without window highlighting.
    case areaOnly
    /// Vertical downward scrolling capture: click a window or drag an area to begin scrolling.
    case scroll
}

/// Self-timer state machine (`D` key cycles 0s -> 3s -> 5s -> 0s before countdown starts).
public struct SelfTimerState: Equatable, Sendable {
    public private(set) var delaySeconds: Int = 0
    public private(set) var remainingSeconds: Int = 0
    public var isCountingDown: Bool { remainingSeconds > 0 }

    public init(delaySeconds: Int = 0) {
        self.delaySeconds = delaySeconds
    }

    /// Cycles preset delay (0 -> 3 -> 5 -> 0).
    @discardableResult
    public mutating func cyclePreset() -> Int {
        switch delaySeconds {
        case 0: delaySeconds = 3
        case 3: delaySeconds = 5
        default: delaySeconds = 0
        }
        return delaySeconds
    }

    public mutating func setDelay(_ seconds: Int) {
        delaySeconds = min(max(0, seconds), 10)
    }

    public mutating func beginCountdown() -> Bool {
        guard delaySeconds > 0 else { return false }
        remainingSeconds = delaySeconds
        return true
    }

    /// Advances one second; returns `true` when countdown reaches zero and capture should fire.
    public mutating func tick() -> Bool {
        guard remainingSeconds > 0 else { return false }
        remainingSeconds -= 1
        return remainingSeconds == 0
    }

    public mutating func cancel() {
        remainingSeconds = 0
    }
}

/// Last captured area bound to the display topology it was taken on.
public struct RememberedArea: Codable, Equatable, Sendable {
    public let rect: CGRect
    public let displayID: CGDirectDisplayID
    public let displayBounds: CGRect

    public init(rect: CGRect, displayID: CGDirectDisplayID, displayBounds: CGRect) {
        self.rect = rect
        self.displayID = displayID
        self.displayBounds = displayBounds
    }

    /// Returns the remembered rect only while the same display still occupies identical bounds.
    public func resolved(for displayID: CGDirectDisplayID, bounds: CGRect) -> CGRect? {
        guard self.displayID == displayID, self.displayBounds == bounds else { return nil }
        let clipped = rect.standardized.intersection(CGRect(origin: .zero, size: bounds.size))
        guard !clipped.isNull, clipped.width >= 4, clipped.height >= 4 else { return nil }
        return clipped
    }
}

/// Pure capture-selection geometry shared by the overlay and unit tests.
public enum SelectionGeometry {
    /// Minimum pointer travel (in points) that transitions an Auto click into an area drag.
    public static let dragThreshold: CGFloat = 6

    public static func isDrag(from a: CGPoint, to b: CGPoint) -> Bool {
        hypot(b.x - a.x, b.y - a.y) >= dragThreshold
    }

    /// Selection rectangle from `a` to `b`, clamped inside `bounds` (view top-left points).
    public static func rect(from a: CGPoint, to b: CGPoint, in bounds: CGRect) -> CGRect {
        func clamp(_ p: CGPoint) -> CGPoint {
            CGPoint(x: min(max(p.x, bounds.minX), bounds.maxX), y: min(max(p.y, bounds.minY), bounds.maxY))
        }
        let p = clamp(a), q = clamp(b)
        return CGRect(x: min(p.x, q.x), y: min(p.y, q.y), width: abs(q.x - p.x), height: abs(q.y - p.y))
    }

    /// Translates `rect` by `delta` while keeping its size unchanged and fully inside `bounds` (Space-pan).
    public static func translated(_ rect: CGRect, by delta: CGVector, within bounds: CGRect) -> CGRect {
        let std = rect.standardized
        let w = min(std.width, bounds.width)
        let h = min(std.height, bounds.height)
        let maxX = max(bounds.minX, bounds.maxX - w)
        let maxY = max(bounds.minY, bounds.maxY - h)
        let nx = min(max(std.minX + delta.dx, bounds.minX), maxX)
        let ny = min(max(std.minY + delta.dy, bounds.minY), maxY)
        return CGRect(x: nx, y: ny, width: w, height: h)
    }

    /// Nudges a pointer or drag endpoint by `(dx, dy)` inside `bounds`.
    public static func nudgedPoint(_ p: CGPoint, dx: CGFloat, dy: CGFloat, within bounds: CGRect) -> CGPoint {
        CGPoint(x: min(max(p.x + dx, bounds.minX), bounds.maxX),
                y: min(max(p.y + dy, bounds.minY), bounds.maxY))
    }

    /// Pixels covered by a point-space selection, rounded to whole framebuffer pixels inside the image.
    public static func pixelRect(_ r: CGRect, scale: CGFloat, imageWidth: Int, imageHeight: Int) -> CGRect {
        let x0 = max(0, (r.minX * scale).rounded()), y0 = max(0, (r.minY * scale).rounded())
        let x1 = min(CGFloat(imageWidth), (r.maxX * scale).rounded())
        let y1 = min(CGFloat(imageHeight), (r.maxY * scale).rounded())
        return CGRect(x: x0, y: y0, width: max(0, x1 - x0), height: max(0, y1 - y0))
    }

    public static func pixel(at p: CGPoint, scale: CGFloat) -> (x: Int, y: Int) {
        (Int((p.x * scale).rounded(.down)), Int((p.y * scale).rounded(.down)))
    }

    public static func loupeSample(at p: CGPoint, scale: CGFloat, cells: Int) -> CGRect {
        let c = pixel(at: p, scale: scale), half = cells / 2
        return CGRect(x: c.x - half, y: c.y - half, width: cells, height: cells)
    }

    public static func loupeFrame(pointer p: CGPoint, size: CGSize, in bounds: CGSize, gap: CGFloat = 22) -> CGRect {
        var x = p.x + gap, y = p.y + gap
        if x + size.width > bounds.width { x = p.x - gap - size.width }
        if y + size.height > bounds.height { y = p.y - gap - size.height }
        return CGRect(x: max(0, x), y: max(0, y), width: size.width, height: size.height)
    }

    public static func local(_ r: CGRect, displayBounds d: CGRect) -> CGRect {
        r.offsetBy(dx: -d.minX, dy: -d.minY)
    }

    /// All ordinary windows under a global Quartz point in front-to-back order (for Tab cycling).
    public static func windows(at p: CGPoint, in windows: [WindowInfo], excludingPID pid: pid_t) -> [WindowInfo] {
        windows.filter { $0.layer == 0 && $0.pid != pid && $0.bounds.width >= 40 && $0.bounds.height >= 40 && $0.bounds.contains(p) }
    }

    /// The frontmost ordinary window under a global Quartz point.
    public static func window(at p: CGPoint, in windows: [WindowInfo], excludingPID pid: pid_t) -> WindowInfo? {
        Self.windows(at: p, in: windows, excludingPID: pid).first
    }

    public static func crop(_ image: CGImage, rect r: CGRect, scale: CGFloat) -> CGImage? {
        let px = pixelRect(r, scale: scale, imageWidth: image.width, imageHeight: image.height)
        guard px.width >= 1, px.height >= 1 else { return nil }
        return image.cropping(to: px)
    }
}
