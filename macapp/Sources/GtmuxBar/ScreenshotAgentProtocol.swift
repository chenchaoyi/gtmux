import AppKit
import CryptoKit
import GtmuxScreenshot
import ImageIO

enum ScreenshotAgentFailure: Error {
    case refused(String, String)
    var code: String { switch self { case let .refused(code, _): return code } }
    var message: String { switch self { case let .refused(_, message): return message } }
}

struct ScreenshotAgentRequest: Decodable {
    let schema_version: Int
    let request_id: String
    let host_nonce: String
    let operation: String
    let deadline_ms: Int64
    let app: String?
    let source_kind: String?
    let source_ref: String?
    let rect: [Double]?
    let max_height: Int?
    let image_sha256: String?
    let document: ScreenshotAgentFrame?
    let spec: ScreenshotAgentSpec?

    init(schema_version: Int, request_id: String, host_nonce: String, operation: String, deadline_ms: Int64,
         app: String? = nil, source_kind: String? = nil, source_ref: String? = nil, rect: [Double]? = nil,
         max_height: Int? = nil, image_sha256: String? = nil, document: ScreenshotAgentFrame? = nil,
         spec: ScreenshotAgentSpec? = nil) {
        self.schema_version = schema_version
        self.request_id = request_id
        self.host_nonce = host_nonce
        self.operation = operation
        self.deadline_ms = deadline_ms
        self.app = app
        self.source_kind = source_kind
        self.source_ref = source_ref
        self.rect = rect
        self.max_height = max_height
        self.image_sha256 = image_sha256
        self.document = document
        self.spec = spec
    }

    static func decode(_ data: Data) throws -> Self {
        let base: Set<String> = ["schema_version", "request_id", "host_nonce", "operation", "deadline_ms"]
        let fields: [String: Set<String>] = [
            "capabilities": [],
            "sources": ["app", "source_kind"],
            "capture": ["source_ref", "rect"],
            "scroll": ["source_ref", "rect", "max_height"],
            "import": ["image_sha256"],
            "annotate": ["image_sha256", "document", "spec"],
            "redact-scan": ["image_sha256", "document"],
            "edit": ["image_sha256", "document", "spec"],
        ]
        guard data.count <= 256 << 10,
              let object = try JSONSerialization.jsonObject(with: data) as? [String: Any],
              let operation = object["operation"] as? String, let allowed = fields[operation],
              Set(object.keys).isSubset(of: base.union(allowed)) else {
            throw ScreenshotAgentFailure.refused("invalid-request", "Invalid request fields or JSON budget")
        }
        let request = try JSONDecoder().decode(Self.self, from: data)
        guard request.schema_version == 1, request.request_id.count == 32,
              request.request_id.allSatisfy({ $0.isHexDigit && $0.isASCII }),
              fields.keys.contains(request.operation) else {
            throw ScreenshotAgentFailure.refused("unsupported-request", "Unsupported protocol version, request ID or operation")
        }
        return request
    }

    var descriptorCount: Int {
        switch operation {
        case "capture", "scroll": return 2
        case "import", "annotate": return 3
        case "edit", "redact-scan": return 1
        default: return 0
        }
    }
}

struct ScreenshotAgentFrame: Codable {
    var schema_version = 1
    var capture_id: String
    var source_kind: String
    var image_path = ""
    var image_sha256: String
    var pixel_width: Int
    var pixel_height: Int
    var point_width: Double
    var point_height: Double
    var preview_id: String
    var preview_path = ""
    var preview_sha256: String
    var preview_width: Int
    var preview_height: Int
    var source_rect_pt: [Double]?
    var source_to_image: [Double]?
    var captured_at: String

    func validate(image: CGImage) throws {
        guard schema_version == 1, !capture_id.isEmpty, image_sha256.count == 64,
              image.width == pixel_width, image.height == pixel_height,
              point_width.isFinite, point_height.isFinite, point_width > 0, point_height > 0,
              abs(Double(pixel_width)/point_width - Double(pixel_height)/point_height) <= 0.02,
              !preview_id.isEmpty, preview_width > 0, preview_height > 0,
              preview_width <= 1600, preview_height <= 1600
        else { throw ScreenshotAgentFailure.refused("invalid-document", "Image and document coordinate metadata disagree") }
    }
}

struct ScreenshotAgentSpec: Decodable {
    let schema_version: Int
    let capture_id: String
    let image_sha256: String
    let coordinate_space: String
    let preview_id: String?
    let annotations: [ScreenshotAgentAnnotationItem]

    func items(frame: ScreenshotAgentFrame, image: CGImage) throws -> [Annotation] {
        try itemsAndCrop(frame: frame, image: image).0
    }

    func itemsAndCrop(frame: ScreenshotAgentFrame, image: CGImage) throws -> ([Annotation], CGRect?) {
        try frame.validate(image: image)
        guard schema_version == 1, capture_id == frame.capture_id, image_sha256 == frame.image_sha256,
              annotations.count <= 500, ["image_px", "preview_px"].contains(coordinate_space),
              coordinate_space != "preview_px" || preview_id == frame.preview_id else {
            throw ScreenshotAgentFailure.refused("annotation-frame-mismatch", "Annotations must address this exact image and preview")
        }
        let width = coordinate_space == "preview_px" ? Double(frame.preview_width) : Double(image.width)
        let height = coordinate_space == "preview_px" ? Double(frame.preview_height) : Double(image.height)
        let sx = frame.point_width / width, sy = frame.point_height / height
        var pointCount = 0
        var marks: [Annotation] = []
        var cropRect: CGRect?
        for mark in annotations {
            pointCount += mark.points?.count ?? 0
            guard pointCount <= 10000 else { throw ScreenshotAgentFailure.refused("annotation-budget", "Too many path points") }
            if mark.type == "crop" {
                guard cropRect == nil else {
                    throw ScreenshotAgentFailure.refused("invalid-annotation", "At most one crop rectangle is allowed per specification")
                }
                cropRect = try mark.cropRect(width: width, height: height, sx: sx, sy: sy)
                continue
            }
            marks.append(try mark.item(width: width, height: height, sx: sx, sy: sy))
        }
        return (marks, cropRect)
    }
}

struct ScreenshotAgentAnnotationItem: Decodable {
    let type: String
    let x: Double?
    let y: Double?
    let width: Double?
    let height: Double?
    let from: [Double]?
    let to: [Double]?
    let points: [[Double]]?
    let text: String?
    let number: Int?
    let color: String?
    let width_style: String?

    init(type: String, x: Double? = nil, y: Double? = nil, width: Double? = nil, height: Double? = nil,
         from: [Double]? = nil, to: [Double]? = nil, points: [[Double]]? = nil, text: String? = nil,
         number: Int? = nil, color: String? = nil, width_style: String? = nil) {
        self.type = type
        self.x = x
        self.y = y
        self.width = width
        self.height = height
        self.from = from
        self.to = to
        self.points = points
        self.text = text
        self.number = number
        self.color = color
        self.width_style = width_style
    }

    func cropRect(width canvasWidth: Double, height canvasHeight: Double, sx: Double, sy: Double) throws -> CGRect {
        let rx = x ?? 0, ry = y ?? 0
        guard let rw = width, let rh = height,
              rx.isFinite, ry.isFinite, rw.isFinite, rh.isFinite,
              rx >= 0, ry >= 0, rw > 0, rh > 0,
              rx + rw <= canvasWidth, ry + rh <= canvasHeight else {
            throw ScreenshotAgentFailure.refused("invalid-annotation", "Invalid crop rectangle")
        }
        let ptRect = CGRect(x: rx * sx, y: ry * sy, width: rw * sx, height: rh * sy)
        guard ptRect.width >= ScreenshotDocument.minimumCropSide, ptRect.height >= ScreenshotDocument.minimumCropSide else {
            throw ScreenshotAgentFailure.refused("invalid-annotation", "Crop rectangle is too small")
        }
        return ptRect
    }

    func item(width canvasWidth: Double, height canvasHeight: Double, sx: Double, sy: Double) throws -> Annotation {
        func point(_ values: [Double]?) throws -> CGPoint {
            guard let values, values.count == 2, values.allSatisfy({ $0.isFinite }),
                  values[0] >= 0, values[1] >= 0, values[0] <= canvasWidth, values[1] <= canvasHeight else {
                throw ScreenshotAgentFailure.refused("invalid-annotation", "Annotation lies outside the selected image")
            }
            return CGPoint(x: values[0] * sx, y: values[1] * sy)
        }
        let defaultColor = type == "highlight" ? "yellow" : "red"
        guard let tint = AnnotationColor(rawValue: color ?? defaultColor),
              let stroke = AnnotationWidth(rawValue: width_style ?? "medium") else {
            throw ScreenshotAgentFailure.refused("invalid-annotation", "Unsupported marking color or width")
        }
        let kind: Annotation.Kind
        switch type {
        case "rect", "ellipse", "highlight", "mosaic", "redact":
            let origin = try point([x ?? 0, y ?? 0])
            guard let width, let height, width.isFinite, height.isFinite, width > 0, height > 0,
                  (x ?? 0) + width <= canvasWidth, (y ?? 0) + height <= canvasHeight else {
                throw ScreenshotAgentFailure.refused("invalid-annotation", "Invalid annotation rectangle")
            }
            let rect = CGRect(origin: origin, size: CGSize(width: width * sx, height: height * sy))
            switch type {
            case "rect": kind = .rect(rect)
            case "ellipse": kind = .ellipse(rect)
            case "highlight": kind = .highlight(rect)
            case "mosaic": kind = .mosaic(rect)
            default: kind = .redact(rect)
            }
        case "arrow": kind = .arrow(from: try point(from), to: try point(to))
        case "line":
            guard let points, points.count >= 2 else { throw ScreenshotAgentFailure.refused("invalid-annotation", "A line requires at least two points") }
            kind = .path(try points.map { try point($0) })
        case "text":
            guard let text, !text.isEmpty, text.utf8.count <= 2048 else { throw ScreenshotAgentFailure.refused("invalid-annotation", "Invalid annotation text") }
            kind = .text(text, at: try point([x ?? 0, y ?? 0]))
        case "counter":
            let num = number ?? 1
            guard (1...99).contains(num) else { throw ScreenshotAgentFailure.refused("invalid-annotation", "Counter number must be between 1 and 99") }
            kind = .counter(num, at: try point([x ?? 0, y ?? 0]))
        default: throw ScreenshotAgentFailure.refused("invalid-annotation", "Unsupported annotation type")
        }
        return Annotation(kind, color: tint, width: stroke)
    }
}

enum ScreenshotAgentRendering {
    static let maximumBytes = 30 << 20
    static let maximumPixels = 32_000_000
    static func hash(_ data: Data) -> String { SHA256.hash(data: data).map { String(format: "%02x", $0) }.joined() }

    static func decode(_ data: Data) throws -> (CGImage, CGSize) {
        guard !data.isEmpty, data.count <= maximumBytes,
              let source = CGImageSourceCreateWithData(data as CFData, nil),
              let props = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any],
              let w = props[kCGImagePropertyPixelWidth] as? NSNumber,
              let h = props[kCGImagePropertyPixelHeight] as? NSNumber,
              w.intValue > 0, h.intValue > 0, w.intValue <= maximumPixels, h.intValue <= maximumPixels,
              Int64(w.intValue) * Int64(h.intValue) <= maximumPixels,
              let image = CGImageSourceCreateThumbnailAtIndex(source, 0, [
                kCGImageSourceShouldCacheImmediately: true,
                kCGImageSourceCreateThumbnailFromImageAlways: true,
                kCGImageSourceCreateThumbnailWithTransform: true,
                kCGImageSourceThumbnailMaxPixelSize: max(w.intValue, h.intValue),
              ] as CFDictionary)
        else { throw ScreenshotAgentFailure.refused("invalid-image", "Image exceeds its decode budget or cannot be decoded") }
        let dpi = (props[kCGImagePropertyDPIWidth] as? NSNumber)?.doubleValue ?? 72
        let scale = dpi.isFinite && dpi >= 72 && dpi <= 288 ? dpi / 72 : 1
        return (image, CGSize(width: Double(image.width) / scale, height: Double(image.height) / scale))
    }

    static func preview(_ image: CGImage) throws -> CGImage {
        let ratio = min(1, 1600 / Double(max(image.width, image.height)))
        let w = max(1, Int((Double(image.width) * ratio).rounded())), h = max(1, Int((Double(image.height) * ratio).rounded()))
        guard let space = CGColorSpace(name: CGColorSpace.sRGB),
              let ctx = CGContext(data: nil, width: w, height: h, bitsPerComponent: 8, bytesPerRow: 0, space: space, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)
        else { throw ScreenshotAgentFailure.refused("render-failed", "Could not create the preview") }
        ctx.interpolationQuality = .high
        ctx.draw(image, in: CGRect(x: 0, y: 0, width: w, height: h))
        guard let output = ctx.makeImage() else { throw ScreenshotAgentFailure.refused("render-failed", "Could not render the preview") }
        return output
    }

    static func encode(image: CGImage, pointSize: CGSize, kind: String, rect: CGRect? = nil, sourceScale: CGFloat = 1,
                       annotations: [Annotation] = [], cropOrigin: CGPoint = .zero) throws -> (Data, Data, ScreenshotAgentFrame) {
        guard image.width > 0, image.height > 0, Int64(image.width) * Int64(image.height) <= maximumPixels,
              let full = AnnotationRenderer.pngData(image, pointSize: pointSize) else {
            throw ScreenshotAgentFailure.refused("render-failed", "Could not encode the image")
        }
        let thumbnail = try preview(image)
        let redactions: [Annotation] = annotations.compactMap { a in
            guard case .redact(let r) = a.kind else { return nil }
            let shifted = r.offsetBy(dx: -cropOrigin.x, dy: -cropOrigin.y)
                .intersection(CGRect(origin: .zero, size: pointSize))
            guard !shifted.isNull, shifted.width > 0, shifted.height > 0 else { return nil }
            return Annotation(.redact(shifted), color: a.color, width: a.width)
        }
        let small: CGImage
        if redactions.isEmpty { small = thumbnail }
        else {
            guard let covered = AnnotationRenderer.flatten(image: thumbnail, pointSize: pointSize, items: redactions,
                pixelScaleY: CGFloat(thumbnail.height) / pointSize.height) else {
                throw ScreenshotAgentFailure.refused("render-failed", "Could not preserve redactions in the preview")
            }
            small = covered
        }
        guard let png = AnnotationRenderer.pngData(small, pointSize: CGSize(width: small.width, height: small.height)),
              full.count <= maximumBytes, png.count <= maximumBytes else {
            throw ScreenshotAgentFailure.refused("image-too-large", "PNG exceeds the 30 MiB attachment budget")
        }
        var frame = ScreenshotAgentFrame(
            capture_id: UUID().uuidString.lowercased(),
            source_kind: kind,
            image_sha256: hash(full),
            pixel_width: image.width,
            pixel_height: image.height,
            point_width: pointSize.width,
            point_height: pointSize.height,
            preview_id: UUID().uuidString.lowercased(),
            preview_sha256: hash(png),
            preview_width: small.width,
            preview_height: small.height,
            captured_at: ISO8601DateFormatter().string(from: Date())
        )
        if let rect {
            frame.source_rect_pt = [rect.minX, rect.minY, rect.width, rect.height]
            frame.source_to_image = [sourceScale, 0, 0, sourceScale, -rect.minX * sourceScale, -rect.minY * sourceScale]
        }
        return (full, png, frame)
    }
}
