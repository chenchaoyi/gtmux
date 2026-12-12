import AppKit
import CoreGraphics
import Foundation

public enum AnnotationTool: String, CaseIterable, Identifiable, Codable, Sendable {
    case select
    case arrow
    case line
    case rect
    case ellipse
    case highlight
    case text
    case counter
    case redact
    case mosaic
    case crop

    public var id: String { rawValue }

    public var isPrivacy: Bool {
        self == .redact || self == .mosaic
    }

    public var usesColor: Bool {
        switch self {
        case .arrow, .line, .rect, .ellipse, .highlight, .text, .counter:
            return true
        case .select, .redact, .mosaic, .crop:
            return false
        }
    }

    public var usesWidth: Bool {
        switch self {
        case .arrow, .line, .rect, .ellipse, .text, .counter, .mosaic:
            return true
        case .select, .highlight, .redact, .crop:
            return false
        }
    }
}

public enum AnnotationPrivacyMode: String, CaseIterable, Identifiable, Codable, Sendable {
    case redact
    case mosaic

    public var id: String { rawValue }

    public var tool: AnnotationTool {
        self == .redact ? .redact : .mosaic
    }
}

/// How heavy a mark is: stroke width, text size, counter diameter, and mosaic block size.
public enum AnnotationWidth: String, CaseIterable, Identifiable, Codable, Sendable {
    case thin
    case medium
    case thick

    public var id: String { rawValue }

    /// Stroke width in image points; a Retina capture scales proportionally.
    public var stroke: CGFloat {
        switch self {
        case .thin: return 2
        case .medium: return 4
        case .thick: return 7
        }
    }

    public var fontSize: CGFloat {
        switch self {
        case .thin: return 14
        case .medium: return 18
        case .thick: return 24
        }
    }

    /// Diameter of a numbered counter badge in image points.
    public var counterDiameter: CGFloat {
        switch self {
        case .thin: return 22
        case .medium: return 28
        case .thick: return 36
        }
    }

    /// A mosaic block's side in image points.
    public var block: CGFloat {
        switch self {
        case .thin: return 8
        case .medium: return 12
        case .thick: return 18
        }
    }

    public var thinner: AnnotationWidth { self == .thick ? .medium : .thin }
    public var thicker: AnnotationWidth { self == .thin ? .medium : .thick }
}

/// Six curated high-contrast marking colors for visual communication on light and dark screens.
public enum AnnotationColor: String, CaseIterable, Identifiable, Codable, Sendable {
    case red
    case orange
    case yellow
    case green
    case blue
    case ink

    public var id: String { rawValue }

    public var nsColor: NSColor {
        switch self {
        case .red: return NSColor(srgbRed: 0.94, green: 0.27, blue: 0.27, alpha: 1)
        case .orange: return NSColor(srgbRed: 0.98, green: 0.52, blue: 0.12, alpha: 1)
        case .yellow: return NSColor(srgbRed: 0.98, green: 0.80, blue: 0.08, alpha: 1)
        case .green: return NSColor(srgbRed: 0.16, green: 0.76, blue: 0.41, alpha: 1)
        case .blue: return NSColor(srgbRed: 0.15, green: 0.47, blue: 0.96, alpha: 1)
        case .ink: return NSColor(srgbRed: 0.11, green: 0.11, blue: 0.13, alpha: 1)
        }
    }

    /// Foreground color for numerals rendered inside a counter badge of this ink.
    public var badgeForeground: NSColor {
        self == .yellow ? NSColor(srgbRed: 0.11, green: 0.11, blue: 0.13, alpha: 1) : .white
    }
}

/// Persisted user style preferences across screenshot editor windows.
public struct AnnotationPreferences: Equatable, Sendable {
    private static let colorKey = "gtmux.screenshot.pref.color"
    private static let widthKey = "gtmux.screenshot.pref.width"
    private static let privacyKey = "gtmux.screenshot.pref.privacyMode"

    public var color: AnnotationColor
    public var width: AnnotationWidth
    public var privacyMode: AnnotationPrivacyMode

    public init(color: AnnotationColor = .red, width: AnnotationWidth = .medium, privacyMode: AnnotationPrivacyMode = .redact) {
        self.color = color
        self.width = width
        self.privacyMode = privacyMode
    }

    public static func load(from defaults: UserDefaults = .standard) -> AnnotationPreferences {
        let color = defaults.string(forKey: colorKey).flatMap(AnnotationColor.init(rawValue:)) ?? .red
        let width = defaults.string(forKey: widthKey).flatMap(AnnotationWidth.init(rawValue:)) ?? .medium
        let privacy = defaults.string(forKey: privacyKey).flatMap(AnnotationPrivacyMode.init(rawValue:)) ?? .redact
        return AnnotationPreferences(color: color, width: width, privacyMode: privacy)
    }

    public func save(to defaults: UserDefaults = .standard) {
        defaults.set(color.rawValue, forKey: Self.colorKey)
        defaults.set(width.rawValue, forKey: Self.widthKey)
        defaults.set(privacyMode.rawValue, forKey: Self.privacyKey)
    }
}

public struct Annotation: Equatable, Identifiable, Sendable {
    public enum Kind: Equatable, Sendable {
        case arrow(from: CGPoint, to: CGPoint)
        /// A freehand or straight line path.
        case path([CGPoint])
        case rect(CGRect)
        case ellipse(CGRect)
        /// Translucent multiply highlight rectangle.
        case highlight(CGRect)
        /// Pixelated block concealment over the rectangle.
        case mosaic(CGRect)
        /// Irreversible opaque coverage in derived pixels.
        case redact(CGRect)
        case text(String, at: CGPoint)
        /// Numbered step badge (`1..99`) centered at `at`.
        case counter(Int, at: CGPoint)
    }

    public let id: UUID
    public var kind: Kind
    public var color: AnnotationColor
    public var width: AnnotationWidth

    public init(_ kind: Kind, color: AnnotationColor, width: AnnotationWidth = .medium, id: UUID = UUID()) {
        self.id = id
        self.kind = kind
        self.color = color
        self.width = width
    }

    /// Bounding rectangle of the mark in image points.
    public var boundingRect: CGRect {
        switch kind {
        case let .arrow(from, to):
            let pad = max(width.stroke * 2, 10)
            return CGRect(x: min(from.x, to.x), y: min(from.y, to.y), width: abs(to.x - from.x), height: abs(to.y - from.y))
                .insetBy(dx: -pad, dy: -pad)
        case let .path(pts):
            guard let first = pts.first else { return .zero }
            var minX = first.x, maxX = first.x, minY = first.y, maxY = first.y
            for p in pts.dropFirst() {
                minX = min(minX, p.x); maxX = max(maxX, p.x)
                minY = min(minY, p.y); maxY = max(maxY, p.y)
            }
            let pad = max(width.stroke, 6)
            return CGRect(x: minX, y: minY, width: maxX - minX, height: maxY - minY).insetBy(dx: -pad, dy: -pad)
        case let .rect(r), let .ellipse(r):
            let pad = max(width.stroke / 2, 4)
            return r.standardized.insetBy(dx: -pad, dy: -pad)
        case let .highlight(r), let .mosaic(r), let .redact(r):
            return r.standardized
        case let .text(s, at):
            return AnnotationRenderer.textBox(s, at: at, size: width.fontSize)
        case let .counter(_, at):
            let d = width.counterDiameter
            return CGRect(x: at.x - d / 2, y: at.y - d / 2, width: d, height: d)
        }
    }

    /// Returns whether `point` (in image points) hits this mark for selection.
    public func hitTest(_ point: CGPoint, tolerance: CGFloat = 8) -> Bool {
        let tol = max(tolerance, width.stroke + 4)
        switch kind {
        case let .arrow(from, to):
            return Self.distanceToSegment(point, a: from, b: to) <= tol
        case let .path(pts):
            guard pts.count >= 2 else {
                guard let p = pts.first else { return false }
                return hypot(point.x - p.x, point.y - p.y) <= tol
            }
            for i in 0..<(pts.count - 1) {
                if Self.distanceToSegment(point, a: pts[i], b: pts[i + 1]) <= tol { return true }
            }
            return false
        case let .rect(r):
            let std = r.standardized
            let outer = std.insetBy(dx: -tol, dy: -tol)
            let inner = std.insetBy(dx: tol, dy: tol)
            guard outer.contains(point) else { return false }
            if inner.width > 0, inner.height > 0, inner.contains(point) { return false }
            return true
        case let .ellipse(r):
            let std = r.standardized
            guard std.width > 0, std.height > 0 else { return false }
            let rx = std.width / 2, ry = std.height / 2
            let nx = (point.x - std.midX) / max(rx, 1)
            let ny = (point.y - std.midY) / max(ry, 1)
            let dist = hypot(nx, ny)
            let margin = tol / max(min(rx, ry), 1)
            return abs(dist - 1) <= max(margin, 0.14)
        case let .highlight(r), let .mosaic(r), let .redact(r):
            return r.standardized.insetBy(dx: -4, dy: -4).contains(point)
        case let .text(s, at):
            return AnnotationRenderer.textBox(s, at: at, size: width.fontSize).insetBy(dx: -4, dy: -4).contains(point)
        case let .counter(_, at):
            let radius = width.counterDiameter / 2 + 4
            return hypot(point.x - at.x, point.y - at.y) <= radius
        }
    }

    /// Returns a copy translated by `delta`, clamped so geometry remains within `bounds`.
    public func translated(by delta: CGVector, clampedTo bounds: CGRect) -> Annotation {
        guard delta.dx.isFinite, delta.dy.isFinite else { return self }
        func clampPoint(_ p: CGPoint) -> CGPoint {
            CGPoint(x: min(max(p.x, bounds.minX), bounds.maxX), y: min(max(p.y, bounds.minY), bounds.maxY))
        }
        func moveRect(_ r: CGRect) -> CGRect {
            let std = r.standardized
            let maxX = max(bounds.minX, bounds.maxX - std.width)
            let maxY = max(bounds.minY, bounds.maxY - std.height)
            let nx = min(max(std.minX + delta.dx, bounds.minX), maxX)
            let ny = min(max(std.minY + delta.dy, bounds.minY), maxY)
            return CGRect(x: nx, y: ny, width: std.width, height: std.height)
        }
        var copy = self
        switch kind {
        case let .arrow(from, to):
            let minX = min(from.x, to.x), maxX = max(from.x, to.x)
            let minY = min(from.y, to.y), maxY = max(from.y, to.y)
            let dx = min(max(delta.dx, bounds.minX - minX), bounds.maxX - maxX)
            let dy = min(max(delta.dy, bounds.minY - minY), bounds.maxY - maxY)
            copy.kind = .arrow(from: clampPoint(CGPoint(x: from.x + dx, y: from.y + dy)),
                               to: clampPoint(CGPoint(x: to.x + dx, y: to.y + dy)))
        case let .path(pts):
            guard let first = pts.first else { return self }
            var minX = first.x, maxX = first.x, minY = first.y, maxY = first.y
            for p in pts.dropFirst() {
                minX = min(minX, p.x); maxX = max(maxX, p.x)
                minY = min(minY, p.y); maxY = max(maxY, p.y)
            }
            let dx = min(max(delta.dx, bounds.minX - minX), bounds.maxX - maxX)
            let dy = min(max(delta.dy, bounds.minY - minY), bounds.maxY - maxY)
            copy.kind = .path(pts.map { clampPoint(CGPoint(x: $0.x + dx, y: $0.y + dy)) })
        case let .rect(r): copy.kind = .rect(moveRect(r))
        case let .ellipse(r): copy.kind = .ellipse(moveRect(r))
        case let .highlight(r): copy.kind = .highlight(moveRect(r))
        case let .mosaic(r): copy.kind = .mosaic(moveRect(r))
        case let .redact(r): copy.kind = .redact(moveRect(r))
        case let .text(s, at):
            let box = AnnotationRenderer.textBox(s, at: at, size: width.fontSize)
            let moved = moveRect(box)
            copy.kind = .text(s, at: moved.origin)
        case let .counter(n, at):
            let r = width.counterDiameter / 2
            let nx = min(max(at.x + delta.dx, bounds.minX + r), max(bounds.minX + r, bounds.maxX - r))
            let ny = min(max(at.y + delta.dy, bounds.minY + r), max(bounds.minY + r, bounds.maxY - r))
            copy.kind = .counter(n, at: CGPoint(x: nx, y: ny))
        }
        return copy
    }

    public enum ResizeHandle: Equatable, Hashable, Sendable {
        case topLeft
        case topRight
        case bottomLeft
        case bottomRight
        case start
        case end
    }

    public struct HandlePosition: Equatable, Sendable {
        public let handle: ResizeHandle
        public let point: CGPoint

        public init(handle: ResizeHandle, point: CGPoint) {
            self.handle = handle
            self.point = point
        }
    }

    public static let minimumResizeExtent: CGFloat = 8

    /// Standardized geometry rectangle for bounds-based resizable marks, or `nil` for non-rect marks.
    public var resizableRect: CGRect? {
        switch kind {
        case let .rect(r), let .ellipse(r), let .highlight(r), let .mosaic(r), let .redact(r):
            return r.standardized
        case .arrow, .path, .text, .counter:
            return nil
        }
    }

    /// Interactive resize handles in image points. Non-resizable marks return an empty array.
    public var resizeHandles: [HandlePosition] {
        switch kind {
        case let .rect(r), let .ellipse(r), let .highlight(r), let .mosaic(r), let .redact(r):
            let std = r.standardized
            return [
                HandlePosition(handle: .topLeft, point: CGPoint(x: std.minX, y: std.minY)),
                HandlePosition(handle: .topRight, point: CGPoint(x: std.maxX, y: std.minY)),
                HandlePosition(handle: .bottomLeft, point: CGPoint(x: std.minX, y: std.maxY)),
                HandlePosition(handle: .bottomRight, point: CGPoint(x: std.maxX, y: std.maxY)),
            ]
        case let .arrow(from, to):
            return [
                HandlePosition(handle: .start, point: from),
                HandlePosition(handle: .end, point: to),
            ]
        case let .path(pts) where pts.count == 2:
            return [
                HandlePosition(handle: .start, point: pts[0]),
                HandlePosition(handle: .end, point: pts[1]),
            ]
        case .path, .text, .counter:
            return []
        }
    }

    /// Returns the closest resize handle within `tolerance` image points, or `nil`.
    public func hitTestHandle(_ point: CGPoint, tolerance: CGFloat = 10) -> ResizeHandle? {
        guard point.x.isFinite, point.y.isFinite, tolerance >= 0 else { return nil }
        var best: (handle: ResizeHandle, distance: CGFloat)?
        for entry in resizeHandles {
            let d = hypot(point.x - entry.point.x, point.y - entry.point.y)
            if d <= tolerance && (best == nil || d < best!.distance) {
                best = (entry.handle, d)
            }
        }
        return best?.handle
    }

    /// Returns a copy with `handle` dragged to `target`, clamped to `bounds` with minimum extent.
    public func resized(handle: ResizeHandle, to target: CGPoint, clampedTo bounds: CGRect,
                        minimumExtent: CGFloat = Annotation.minimumResizeExtent) -> Annotation {
        guard target.x.isFinite, target.y.isFinite, bounds.width > 0, bounds.height > 0 else { return self }
        func clampPoint(_ p: CGPoint) -> CGPoint {
            CGPoint(x: min(max(p.x, bounds.minX), bounds.maxX), y: min(max(p.y, bounds.minY), bounds.maxY))
        }
        let pt = clampPoint(target)
        let minSide = min(max(minimumExtent, 1), min(bounds.width, bounds.height))

        func resizeAxis(anchor: CGFloat, dragged: CGFloat, origDir: CGFloat, minBound: CGFloat, maxBound: CGFloat) -> (CGFloat, CGFloat) {
            let delta = dragged - anchor
            if abs(delta) >= minSide {
                return (min(anchor, dragged), max(anchor, dragged))
            }
            let dir: CGFloat = delta == 0 ? origDir : (delta < 0 ? -1 : 1)
            let edge = anchor + dir * minSide
            if edge < minBound {
                return (minBound, min(maxBound, minBound + minSide))
            }
            if edge > maxBound {
                return (max(minBound, maxBound - minSide), maxBound)
            }
            return (min(anchor, edge), max(anchor, edge))
        }

        func resizeRect(_ r: CGRect) -> CGRect? {
            let std = r.standardized
            let anchor: CGPoint
            let origDirX: CGFloat
            let origDirY: CGFloat
            switch handle {
            case .topLeft:
                anchor = CGPoint(x: std.maxX, y: std.maxY); origDirX = -1; origDirY = -1
            case .topRight:
                anchor = CGPoint(x: std.minX, y: std.maxY); origDirX = 1; origDirY = -1
            case .bottomLeft:
                anchor = CGPoint(x: std.maxX, y: std.minY); origDirX = -1; origDirY = 1
            case .bottomRight:
                anchor = CGPoint(x: std.minX, y: std.minY); origDirX = 1; origDirY = 1
            case .start, .end:
                return nil
            }
            let (x0, x1) = resizeAxis(anchor: anchor.x, dragged: pt.x, origDir: origDirX, minBound: bounds.minX, maxBound: bounds.maxX)
            let (y0, y1) = resizeAxis(anchor: anchor.y, dragged: pt.y, origDir: origDirY, minBound: bounds.minY, maxBound: bounds.maxY)
            return CGRect(x: x0, y: y0, width: x1 - x0, height: y1 - y0)
        }

        func resizeEndpoint(start: CGPoint, end: CGPoint) -> (CGPoint, CGPoint)? {
            let anchor: CGPoint
            let originalMoving: CGPoint
            switch handle {
            case .start:
                anchor = end; originalMoving = start
            case .end:
                anchor = start; originalMoving = end
            case .topLeft, .topRight, .bottomLeft, .bottomRight:
                return nil
            }
            let minLen = min(max(minimumExtent, ScreenshotDocument.minimumDrag), hypot(bounds.width, bounds.height))
            var moved = pt
            let dist = hypot(moved.x - anchor.x, moved.y - anchor.y)
            if dist < minLen {
                let refX = dist >= 0.001 ? moved.x - anchor.x : originalMoving.x - anchor.x
                let refY = dist >= 0.001 ? moved.y - anchor.y : originalMoving.y - anchor.y
                let refLen = hypot(refX, refY)
                guard refLen >= 0.001 else { return nil }
                let candidate = clampPoint(CGPoint(x: anchor.x + (refX / refLen) * minLen,
                                                   y: anchor.y + (refY / refLen) * minLen))
                guard hypot(candidate.x - anchor.x, candidate.y - anchor.y) >= ScreenshotDocument.minimumDrag else {
                    return nil
                }
                moved = candidate
            }
            return handle == .start ? (moved, end) : (start, moved)
        }

        var copy = self
        switch kind {
        case let .rect(r):
            guard let updated = resizeRect(r) else { return self }
            copy.kind = .rect(updated)
        case let .ellipse(r):
            guard let updated = resizeRect(r) else { return self }
            copy.kind = .ellipse(updated)
        case let .highlight(r):
            guard let updated = resizeRect(r) else { return self }
            copy.kind = .highlight(updated)
        case let .mosaic(r):
            guard let updated = resizeRect(r) else { return self }
            copy.kind = .mosaic(updated)
        case let .redact(r):
            guard let updated = resizeRect(r) else { return self }
            copy.kind = .redact(updated)
        case let .arrow(from, to):
            guard let (newStart, newEnd) = resizeEndpoint(start: from, end: to) else { return self }
            copy.kind = .arrow(from: newStart, to: newEnd)
        case let .path(pts) where pts.count == 2:
            guard let (newStart, newEnd) = resizeEndpoint(start: pts[0], end: pts[1]) else { return self }
            copy.kind = .path([newStart, newEnd])
        case .path, .text, .counter:
            return self
        }
        return copy
    }

    private static func distanceToSegment(_ p: CGPoint, a: CGPoint, b: CGPoint) -> CGFloat {
        let vx = b.x - a.x, vy = b.y - a.y
        let lenSq = vx * vx + vy * vy
        guard lenSq > 0.0001 else { return hypot(p.x - a.x, p.y - a.y) }
        let t = min(max(((p.x - a.x) * vx + (p.y - a.y) * vy) / lenSq, 0), 1)
        return hypot(p.x - (a.x + t * vx), p.y - (a.y + t * vy))
    }
}

/// One capture, its marks, and optional non-destructive crop in image POINT space.
public final class ScreenshotDocument: ObservableObject {
    public let image: CGImage
    /// The image's full uncropped size in points, from its DPI.
    public let pointSize: CGSize
    @Published public private(set) var items: [Annotation] = []
    /// Optional crop rectangle in image points, always clamped to `bounds`.
    @Published public private(set) var cropRect: CGRect?
    /// Editor window undo manager so ⌘Z / ⇧⌘Z work seamlessly.
    public weak var undoManager: UndoManager?
    public var editingEnabled = true

    public var scale: CGFloat { pointSize.width > 0 ? CGFloat(image.width) / pointSize.width : 1 }
    public var bounds: CGRect { CGRect(origin: .zero, size: pointSize) }
    public var effectivePointSize: CGSize { cropRect?.size ?? pointSize }
    public var hasEdits: Bool { !items.isEmpty || cropRect != nil }

    /// Next sequential counter badge number (`1..99`).
    public var nextCounterNumber: Int {
        let highest = items.compactMap { item -> Int? in
            if case let .counter(n, _) = item.kind { return n }
            return nil
        }.max() ?? 0
        return min(99, max(1, highest + 1))
    }

    public init(image: CGImage, pointSize: CGSize) {
        self.image = image
        self.pointSize = pointSize
    }

    public convenience init?(contentsOf url: URL) {
        guard let data = try? Data(contentsOf: url),
              let rep = NSBitmapImageRep(data: data),
              let cg = rep.cgImage else { return nil }
        var size = rep.size
        if size.width <= 0 || size.height <= 0 {
            size = CGSize(width: cg.width, height: cg.height)
        }
        self.init(image: cg, pointSize: size)
    }

    public func add(_ a: Annotation) {
        guard editingEnabled else { return }
        items.append(a)
        undoManager?.registerUndo(withTarget: self) { $0.remove(a) }
    }

    public func addMany(_ batch: [Annotation]) {
        guard editingEnabled, !batch.isEmpty else { return }
        undoManager?.beginUndoGrouping()
        for item in batch {
            items.append(item)
            undoManager?.registerUndo(withTarget: self) { $0.remove(item) }
        }
        undoManager?.endUndoGrouping()
    }

    public func remove(_ a: Annotation) {
        guard editingEnabled, let i = items.lastIndex(where: { $0.id == a.id }) else { return }
        let removed = items.remove(at: i)
        undoManager?.registerUndo(withTarget: self) { $0.insert(removed, at: i) }
    }

    public func remove(id: UUID) {
        guard let item = items.first(where: { $0.id == id }) else { return }
        remove(item)
    }

    private func insert(_ a: Annotation, at index: Int) {
        guard editingEnabled else { return }
        let clamped = min(max(0, index), items.count)
        items.insert(a, at: clamped)
        undoManager?.registerUndo(withTarget: self) { $0.remove(a) }
    }

    /// Replaces an existing mark atomically with undo support.
    public func replace(_ updated: Annotation) {
        guard editingEnabled, let i = items.firstIndex(where: { $0.id == updated.id }) else { return }
        let previous = items[i]
        guard previous != updated else { return }
        items[i] = updated
        undoManager?.registerUndo(withTarget: self) { $0.replace(previous) }
    }

    /// Translates an existing mark by `delta` with undo support.
    public func move(id: UUID, by delta: CGVector) {
        guard editingEnabled, let existing = items.first(where: { $0.id == id }) else { return }
        let moved = existing.translated(by: delta, clampedTo: bounds)
        replace(moved)
    }

    /// Resizes an existing mark by dragging `handle` to `target` with undo support.
    public func resize(id: UUID, handle: Annotation.ResizeHandle, to target: CGPoint) {
        guard editingEnabled, let existing = items.first(where: { $0.id == id }) else { return }
        let updated = existing.resized(handle: handle, to: target, clampedTo: bounds)
        replace(updated)
    }

    /// Updates the color and/or width of an existing mark with undo support.
    public func setStyle(id: UUID, color: AnnotationColor? = nil, width: AnnotationWidth? = nil) {
        guard editingEnabled, var existing = items.first(where: { $0.id == id }) else { return }
        if let color { existing.color = color }
        if let width { existing.width = width }
        replace(existing)
    }

    /// Sets or clears the document's crop rectangle (clamped to `bounds`, >= 16×16 pt) with undo support.
    public func setCrop(_ rect: CGRect?) {
        guard editingEnabled else { return }
        let normalized: CGRect?
        if let rect {
            let clamped = rect.standardized.intersection(bounds)
            guard clamped.width >= Self.minimumCropSide, clamped.height >= Self.minimumCropSide else { return }
            normalized = clamped == bounds ? nil : clamped
        } else {
            normalized = nil
        }
        guard normalized != cropRect else { return }
        let previous = cropRect
        cropRect = normalized
        undoManager?.registerUndo(withTarget: self) { $0.setCrop(previous) }
    }

    /// Finds the topmost mark under `point` (in image points).
    public func hitTest(_ point: CGPoint, tolerance: CGFloat = 8) -> Annotation? {
        for item in items.reversed() {
            if item.hitTest(point, tolerance: tolerance) {
                return item
            }
        }
        return nil
    }

    // MARK: geometry

    public static let minimumDrag: CGFloat = 4
    public static let minimumCropSide: CGFloat = 16

    public func shape(_ tool: AnnotationTool, from a: CGPoint, to b: CGPoint, color: AnnotationColor,
                      width: AnnotationWidth = .medium, square: Bool = false) -> Annotation? {
        let p = clamp(a)
        var q = clamp(b)
        if square, tool == .rect || tool == .ellipse {
            let side = min(abs(q.x - p.x), abs(q.y - p.y))
            q = CGPoint(x: p.x + (q.x < p.x ? -side : side), y: p.y + (q.y < p.y ? -side : side))
        }
        guard hypot(q.x - p.x, q.y - p.y) >= Self.minimumDrag else { return nil }
        let r = CGRect(x: min(p.x, q.x), y: min(p.y, q.y), width: abs(q.x - p.x), height: abs(q.y - p.y))
        let big = r.width >= Self.minimumDrag && r.height >= Self.minimumDrag
        switch tool {
        case .arrow: return Annotation(.arrow(from: p, to: q), color: color, width: width)
        case .rect: return big ? Annotation(.rect(r), color: color, width: width) : nil
        case .ellipse: return big ? Annotation(.ellipse(r), color: color, width: width) : nil
        case .highlight: return big ? Annotation(.highlight(r), color: color, width: width) : nil
        case .mosaic: return big ? Annotation(.mosaic(r), color: color, width: width) : nil
        case .redact: return big ? Annotation(.redact(r), color: color, width: width) : nil
        case .line: return Annotation(.path([p, q]), color: color, width: width)
        case .select, .text, .counter, .crop: return nil
        }
    }

    public func counter(at point: CGPoint, color: AnnotationColor, width: AnnotationWidth = .medium, number: Int? = nil) -> Annotation {
        let value = min(99, max(1, number ?? nextCounterNumber))
        return Annotation(.counter(value, at: clamp(point)), color: color, width: width)
    }

    public func line(_ points: [CGPoint], color: AnnotationColor, width: AnnotationWidth = .medium,
                     straight: Bool = false) -> Annotation? {
        var pts = points.map(clamp)
        if straight, let first = pts.first, let last = pts.last { pts = [first, last] }
        guard let first = pts.first,
              pts.contains(where: { hypot($0.x - first.x, $0.y - first.y) >= Self.minimumDrag }) else { return nil }
        return Annotation(.path(pts), color: color, width: width)
    }

    public func clamp(_ p: CGPoint) -> CGPoint {
        CGPoint(x: min(max(p.x, 0), pointSize.width), y: min(max(p.y, 0), pointSize.height))
    }
}
