import AppKit
import CoreGraphics

/// Renders annotations onto a capture at full pixel resolution. Copy, Save, Send, and
/// CLI `annotate` all share `flatten` so every surface produces identical pixels.
public enum AnnotationRenderer {
    public struct Source {
        public let image: CGImage
        public let scale: CGFloat

        public init(image: CGImage, scale: CGFloat) {
            self.image = image
            self.scale = scale
        }
    }

    public static func flatten(_ doc: ScreenshotDocument) -> CGImage? {
        flatten(image: doc.image, pointSize: doc.pointSize, items: doc.items, cropRect: doc.cropRect)
    }

    public static func flatten(image: CGImage, pointSize: CGSize, items: [Annotation],
                               cropRect: CGRect? = nil, pixelScaleY: CGFloat? = nil) -> CGImage? {
        let w = image.width, h = image.height
        guard w > 0, h > 0, pointSize.width > 0, pointSize.height > 0,
              let space = CGColorSpace(name: CGColorSpace.sRGB),
              let ctx = CGContext(data: nil, width: w, height: h, bitsPerComponent: 8, bytesPerRow: 0,
                                  space: space, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)
        else { return nil }
        ctx.draw(image, in: CGRect(x: 0, y: 0, width: w, height: h))
        let scale = CGFloat(w) / pointSize.width
        let scaleY = pixelScaleY ?? scale
        guard scale.isFinite, scale > 0, scaleY.isFinite, scaleY > 0 else { return nil }
        ctx.translateBy(x: 0, y: CGFloat(h))
        ctx.scaleBy(x: scale, y: -scaleY)
        let source = Source(image: image, scale: scale)
        for a in items { draw(a, in: ctx, source: source) }
        guard let full = ctx.makeImage() else { return nil }
        guard let cropRect else { return full }
        let clamped = cropRect.standardized.intersection(CGRect(origin: .zero, size: pointSize))
        guard clamped.width >= 1, clamped.height >= 1 else { return full }
        let px = SelectionGeometry.pixelRect(clamped, scale: scale, imageWidth: full.width, imageHeight: full.height)
        guard px.width >= 1, px.height >= 1 else { return full }
        return full.cropping(to: px)
    }

    /// Draws one mark into a top-left-origin context in image points.
    public static func draw(_ a: Annotation, in ctx: CGContext, source: Source?, tile: CGImage? = nil) {
        let color = a.color.nsColor.cgColor
        ctx.saveGState()
        defer { ctx.restoreGState() }
        ctx.setStrokeColor(color)
        ctx.setFillColor(color)
        ctx.setLineWidth(a.width.stroke)
        ctx.setLineCap(.round)
        ctx.setLineJoin(.round)
        switch a.kind {
        case .rect(let r):
            ctx.stroke(r.standardized)
        case .ellipse(let r):
            ctx.strokeEllipse(in: r.standardized)
        case .highlight(let r):
            let std = r.standardized
            ctx.setBlendMode(.multiply)
            ctx.setFillColor(a.color.nsColor.withAlphaComponent(0.36).cgColor)
            ctx.addPath(CGPath(roundedRect: std, cornerWidth: 3, cornerHeight: 3, transform: nil))
            ctx.fillPath()
        case .path(let pts):
            ctx.addPath(smoothPath(pts))
            ctx.strokePath()
        case .mosaic(let r):
            let std = r.standardized
            guard let t = tile ?? source.flatMap({ mosaicTile($0, rect: std, block: a.width.block) }) else { return }
            ctx.translateBy(x: std.minX, y: std.maxY)
            ctx.scaleBy(x: 1, y: -1)
            ctx.interpolationQuality = .none
            ctx.draw(t, in: CGRect(origin: .zero, size: std.size))
        case .redact(let r):
            // Expand outward in device pixels so fractional edges never blend source pixels.
            let device = ctx.convertToDeviceSpace(r.standardized).standardized
            let x0 = floor(device.minX), y0 = floor(device.minY)
            let x1 = ceil(device.maxX), y1 = ceil(device.maxY)
            let covered = ctx.convertToUserSpace(CGRect(x: x0, y: y0, width: x1 - x0, height: y1 - y0)).standardized
            ctx.setShouldAntialias(false)
            ctx.setBlendMode(.copy)
            ctx.setFillColor(CGColor(gray: 0, alpha: 1))
            ctx.fill(covered)
        case let .arrow(from, to):
            let head = arrowHead(from: from, to: to, width: a.width.stroke)
            ctx.move(to: from)
            ctx.addLine(to: head.base)
            ctx.strokePath()
            ctx.move(to: to)
            ctx.addLine(to: head.left)
            ctx.addLine(to: head.right)
            ctx.closePath()
            ctx.fillPath()
        case let .text(s, at):
            drawText(s, at: at, size: a.width.fontSize, color: a.color.nsColor, in: ctx)
        case let .counter(number, at):
            drawCounter(number, at: at, diameter: a.width.counterDiameter, color: a.color, in: ctx)
        }
    }

    public static func mosaicTile(_ source: Source, rect: CGRect, block: CGFloat) -> CGImage? {
        let s = source.scale
        let px = CGRect(x: rect.minX * s, y: rect.minY * s, width: rect.width * s, height: rect.height * s)
            .integral.intersection(CGRect(x: 0, y: 0, width: source.image.width, height: source.image.height))
        let cols = max(1, Int((rect.width / block).rounded(.up)))
        let rows = max(1, Int((rect.height / block).rounded(.up)))
        guard !px.isEmpty, let crop = source.image.cropping(to: px),
              let space = CGColorSpace(name: CGColorSpace.sRGB),
              let ctx = CGContext(data: nil, width: cols, height: rows, bitsPerComponent: 8, bytesPerRow: 0,
                                  space: space, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)
        else { return nil }
        ctx.interpolationQuality = .high
        ctx.draw(crop, in: CGRect(x: 0, y: 0, width: cols, height: rows))
        return ctx.makeImage()
    }

    public static func smoothPath(_ pts: [CGPoint]) -> CGPath {
        let path = CGMutablePath()
        guard let first = pts.first else { return path }
        path.move(to: first)
        if pts.count < 3 {
            for p in pts.dropFirst() { path.addLine(to: p) }
            return path
        }
        for i in 1..<(pts.count - 1) {
            let mid = CGPoint(x: (pts[i].x + pts[i + 1].x) / 2, y: (pts[i].y + pts[i + 1].y) / 2)
            path.addQuadCurve(to: mid, control: pts[i])
        }
        path.addLine(to: pts[pts.count - 1])
        return path
    }

    public struct ArrowHead {
        public let base, left, right: CGPoint
        public init(base: CGPoint, left: CGPoint, right: CGPoint) {
            self.base = base; self.left = left; self.right = right
        }
    }

    public static func arrowHead(from: CGPoint, to: CGPoint, width: CGFloat = AnnotationWidth.medium.stroke) -> ArrowHead {
        let length = max(width * 4, 14)
        let angle = atan2(to.y - from.y, to.x - from.x)
        let spread: CGFloat = .pi / 7
        let left = CGPoint(x: to.x - length * cos(angle - spread), y: to.y - length * sin(angle - spread))
        let right = CGPoint(x: to.x - length * cos(angle + spread), y: to.y - length * sin(angle + spread))
        let base = CGPoint(x: (left.x + right.x) / 2, y: (left.y + right.y) / 2)
        return ArrowHead(base: base, left: left, right: right)
    }

    public static func textAttributes(size: CGFloat, color: NSColor) -> [NSAttributedString.Key: Any] {
        [.font: NSFont.boldSystemFont(ofSize: size), .foregroundColor: color]
    }

    public static func textBox(_ s: String, at: CGPoint, size: CGFloat) -> CGRect {
        let m = (s as NSString).size(withAttributes: textAttributes(size: size, color: .black))
        return CGRect(x: at.x, y: at.y, width: ceil(m.width) + 12, height: ceil(m.height) + 6)
    }

    private static func drawText(_ s: String, at: CGPoint, size: CGFloat, color: NSColor, in ctx: CGContext) {
        let box = textBox(s, at: at, size: size)
        ctx.setFillColor(NSColor(white: 1, alpha: 0.90).cgColor)
        ctx.addPath(CGPath(roundedRect: box, cornerWidth: 5, cornerHeight: 5, transform: nil))
        ctx.fillPath()
        let previous = NSGraphicsContext.current
        NSGraphicsContext.current = NSGraphicsContext(cgContext: ctx, flipped: true)
        (s as NSString).draw(at: CGPoint(x: box.minX + 6, y: box.minY + 3), withAttributes: textAttributes(size: size, color: color))
        NSGraphicsContext.current = previous
    }

    private static func drawCounter(_ number: Int, at: CGPoint, diameter: CGFloat, color: AnnotationColor, in ctx: CGContext) {
        let rect = CGRect(x: at.x - diameter / 2, y: at.y - diameter / 2, width: diameter, height: diameter)
        ctx.saveGState()
        ctx.setShadow(offset: CGSize(width: 0, height: 1.5), blur: 3, color: NSColor(white: 0, alpha: 0.35).cgColor)
        ctx.setFillColor(color.nsColor.cgColor)
        ctx.fillEllipse(in: rect)
        ctx.restoreGState()
        ctx.setStrokeColor(NSColor(white: 1, alpha: 0.92).cgColor)
        ctx.setLineWidth(1.5)
        ctx.strokeEllipse(in: rect.insetBy(dx: 0.75, dy: 0.75))

        let label = "\(min(99, max(1, number)))"
        let fontSize = diameter * (label.count > 1 ? 0.48 : 0.56)
        let font = NSFont.systemFont(ofSize: fontSize, weight: .bold)
        let attrs: [NSAttributedString.Key: Any] = [.font: font, .foregroundColor: color.badgeForeground]
        let size = (label as NSString).size(withAttributes: attrs)
        let origin = CGPoint(x: rect.midX - size.width / 2, y: rect.midY - size.height / 2)
        let previous = NSGraphicsContext.current
        NSGraphicsContext.current = NSGraphicsContext(cgContext: ctx, flipped: true)
        (label as NSString).draw(at: origin, withAttributes: attrs)
        NSGraphicsContext.current = previous
    }

    // MARK: export

    public static func pngData(_ cg: CGImage, pointSize: CGSize) -> Data? {
        let rep = NSBitmapImageRep(cgImage: cg)
        rep.size = pointSize
        return rep.representation(using: .png, properties: [:])
    }

    @discardableResult
    public static func copy(_ cg: CGImage, pointSize: CGSize, to pb: NSPasteboard = .general) -> Bool {
        guard let png = pngData(cg, pointSize: pointSize) else { return false }
        let rep = NSBitmapImageRep(cgImage: cg)
        rep.size = pointSize
        pb.clearContents()
        pb.declareTypes([.png, .tiff], owner: nil)
        let okPNG = pb.setData(png, forType: .png)
        let okTIFF = rep.tiffRepresentation.map { pb.setData($0, forType: .tiff) } ?? false
        return okPNG && okTIFF
    }
}
