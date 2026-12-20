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

/// sRGB pixel color sampled directly beneath the crosshair hot spot.
public struct SampledPixelColor: Equatable, Sendable {
    public let r: UInt8
    public let g: UInt8
    public let b: UInt8

    public init(r: UInt8, g: UInt8, b: UInt8) {
        self.r = r
        self.g = g
        self.b = b
    }

    public var hex: String {
        String(format: "#%02X%02X%02X", r, g, b)
    }

    public var isLight: Bool {
        (0.299 * Double(r) + 0.587 * Double(g) + 0.114 * Double(b)) > 180.0
    }

    public var cgColor: CGColor {
        CGColor(srgbRed: CGFloat(r) / 255.0, green: CGFloat(g) / 255.0, blue: CGFloat(b) / 255.0, alpha: 1.0)
    }
}

/// Pure capture-selection geometry shared by the overlay and unit tests.
public enum SelectionGeometry {
    private static let srgbSpace = CGColorSpace(name: CGColorSpace.sRGB) ?? CGColorSpaceCreateDeviceRGB()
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

    /// Samples the exact sRGB pixel color under a display-local point from the frozen display image.
    /// Converts any display gamut (e.g. Display P3) into standard sRGB `#RRGGBB`, clamping points on
    /// the right/bottom display boundary (`bounds.width` / `bounds.height`) to `image.width - 1` / `image.height - 1`.
    public static func sampleColor(in image: CGImage, at p: CGPoint, scale: CGFloat) -> SampledPixelColor? {
        guard image.width > 0, image.height > 0, scale > 0 else { return nil }
        let scaledX = p.x * scale, scaledY = p.y * scale
        guard scaledX >= 0, scaledY >= 0,
              scaledX <= CGFloat(image.width),
              scaledY <= CGFloat(image.height) else { return nil }
        let raw = pixel(at: p, scale: scale)
        let pxX = min(max(0, raw.x), image.width - 1)
        let pxY = min(max(0, raw.y), image.height - 1)
        guard let onePx = image.cropping(to: CGRect(x: pxX, y: pxY, width: 1, height: 1)) else { return nil }
        var rgba: [UInt8] = [0, 0, 0, 0]
        guard let ctx = CGContext(
            data: &rgba,
            width: 1,
            height: 1,
            bitsPerComponent: 8,
            bytesPerRow: 4,
            space: srgbSpace,
            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue | CGBitmapInfo.byteOrder32Big.rawValue
        ) else { return nil }
        ctx.draw(onePx, in: CGRect(x: 0, y: 0, width: 1, height: 1))
        return SampledPixelColor(r: rgba[0], g: rgba[1], b: rgba[2])
    }

    public static func loupeSample(
        at p: CGPoint,
        scale: CGFloat,
        cells: Int,
        imageWidth: Int? = nil,
        imageHeight: Int? = nil
    ) -> CGRect {
        var c = pixel(at: p, scale: scale)
        if let w = imageWidth, w > 0, scale > 0, p.x >= 0, p.x * scale <= CGFloat(w) {
            c.x = min(max(0, c.x), w - 1)
        }
        if let h = imageHeight, h > 0, scale > 0, p.y >= 0, p.y * scale <= CGFloat(h) {
            c.y = min(max(0, c.y), h - 1)
        }
        let half = cells / 2
        return CGRect(x: c.x - half, y: c.y - half, width: cells, height: cells)
    }

    public static func loupeFrame(
        pointer p: CGPoint,
        size: CGSize,
        in bounds: CGSize,
        gap: CGFloat = 22,
        topSafeInset: CGFloat = 0,
        avoidingTopHud topHud: CGRect? = nil
    ) -> CGRect {
        var x = p.x + gap, y = p.y + gap
        if x + size.width > bounds.width { x = p.x - gap - size.width }
        if y + size.height > bounds.height { y = p.y - gap - size.height }
        let minY = max(0, topSafeInset)
        var frame = CGRect(
            x: min(max(0, x), max(0, bounds.width - size.width)),
            y: min(max(minY, y), max(minY, bounds.height - size.height)),
            width: size.width,
            height: size.height
        )
        if let hud = topHud, frame.intersects(hud.insetBy(dx: -6, dy: -6)) {
            let belowHud = hud.maxY + 8
            if belowHud + size.height <= bounds.height {
                frame.origin.y = belowHud
            } else if hud.minX - 8 - size.width >= 0 {
                frame.origin.x = hud.minX - 8 - size.width
            } else if hud.maxX + 8 + size.width <= bounds.width {
                frame.origin.x = hud.maxX + 8
            }
        }
        return frame
    }

    /// Top inset (in display top-left points) reserved for the camera housing and menu bar.
    public static func topSafeInset(screenFrame: CGRect, visibleFrame: CGRect, safeAreaTop: CGFloat) -> CGFloat {
        let menuBar = max(0, screenFrame.maxY - visibleFrame.maxY)
        return max(0, max(safeAreaTop, menuBar))
    }

    /// Usable screen rect in Cocoa bottom-left coordinates that never extends into the camera housing,
    /// even when the menu bar is set to auto-hide.
    public static func safeVisibleFrame(screenFrame: CGRect, visibleFrame: CGRect, safeAreaTop: CGFloat) -> CGRect {
        var rect = visibleFrame
        let safeMaxY = screenFrame.maxY - max(0, safeAreaTop)
        if rect.maxY > safeMaxY {
            rect.size.height = max(1, safeMaxY - rect.minY)
        }
        return rect
    }

    /// Top-center HUD capsule frame placed safely below the camera notch / menu bar.
    public static func topHudFrame(contentWidth: CGFloat, pillHeight: CGFloat, bounds: CGSize,
                                   topSafeInset: CGFloat, margin: CGFloat = 14) -> CGRect {
        let maxW = max(80, bounds.width - 32)
        let w = min(maxW, max(160, contentWidth))
        let y = max(18, max(0, topSafeInset) + margin)
        let clampedY = min(y, max(0, bounds.height - pillHeight - 8))
        return CGRect(x: ((bounds.width - w) / 2).rounded(), y: clampedY.rounded(), width: w.rounded(.up), height: pillHeight)
    }

    /// Floating coordinate / dimension readout frame positioned beneath the loupe or beside the crosshair,
    /// staying inside screen bounds and below the camera notch / top HUD.
    public static func readoutFrame(pointer p: CGPoint, loupeFrame: CGRect?, size: CGSize,
                                    bounds: CGSize, topSafeInset: CGFloat,
                                    avoidingTopHud topHud: CGRect? = nil) -> CGRect {
        let minY = max(8, max(0, topSafeInset) + 8)
        let maxX = max(8, bounds.width - size.width - 8)
        let maxY = max(minY, bounds.height - size.height - 8)
        var label: CGRect
        if let loupe = loupeFrame {
            var y = loupe.maxY + 6
            if y + size.height > bounds.height - 4 { y = loupe.minY - size.height - 6 }
            label = CGRect(
                x: min(max(8, loupe.midX - size.width / 2), maxX),
                y: min(max(minY, y), maxY),
                width: size.width,
                height: size.height
            )
        } else {
            var x = p.x + 16
            if x + size.width > bounds.width - 8 { x = p.x - 16 - size.width }
            var y = p.y + 18
            if y + size.height > bounds.height - 8 { y = p.y - 18 - size.height }
            label = CGRect(
                x: min(max(8, x), maxX),
                y: min(max(minY, y), maxY),
                width: size.width,
                height: size.height
            )
        }
        if let hud = topHud, label.intersects(hud.insetBy(dx: -4, dy: -4)) {
            let belowHud = hud.maxY + 8
            if belowHud + size.height <= bounds.height - 8 {
                label.origin.y = belowHud
            }
        }
        return label
    }

    public static func local(_ r: CGRect, displayBounds d: CGRect) -> CGRect {
        r.offsetBy(dx: -d.minX, dy: -d.minY)
    }

    /// All ordinary windows under a global Quartz point in front-to-back order (for Tab cycling).
    public static func windows(at p: CGPoint, in windows: [WindowInfo],
                               excludingPID pid: pid_t? = nil,
                               excludingWindowIDs: Set<CGWindowID> = []) -> [WindowInfo] {
        windows.filter {
            $0.layer == 0
                && (pid == nil || $0.pid != pid)
                && !excludingWindowIDs.contains($0.id)
                && $0.bounds.width >= 40
                && $0.bounds.height >= 40
                && $0.bounds.contains(p)
        }
    }

    /// The frontmost ordinary window under a global Quartz point.
    public static func window(at p: CGPoint, in windows: [WindowInfo],
                              excludingPID pid: pid_t? = nil,
                              excludingWindowIDs: Set<CGWindowID> = []) -> WindowInfo? {
        Self.windows(at: p, in: windows, excludingPID: pid, excludingWindowIDs: excludingWindowIDs).first
    }

    public static func crop(_ image: CGImage, rect r: CGRect, scale: CGFloat) -> CGImage? {
        let px = pixelRect(r, scale: scale, imageWidth: image.width, imageHeight: image.height)
        guard px.width >= 1, px.height >= 1 else { return nil }
        return image.cropping(to: px)
    }
}
