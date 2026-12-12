import AppKit
import Combine
import GtmuxScreenshot
import SwiftUI

/// AppKit drawing surface for smooth pointer-speed annotation, selection editing,
/// numbered counters, crop framing, and clickable secret redaction suggestions.
final class AnnotationCanvasView: NSView {
    let doc: ScreenshotDocument
    weak var model: ScreenshotEditorModel?
    var onCancel: () -> Void = {}
    let marks: MarksView
    private let imageLayer = CALayer()
    var imageContents: Any? { imageLayer.contents }

    private var dragStart: CGPoint?
    private var linePoints: [CGPoint] = []
    /// Active selection interaction in `.select` mode: moving a mark or resizing a handle.
    private enum SelectDrag {
        case move(original: Annotation, originPoint: CGPoint)
        case resize(original: Annotation, handle: Annotation.ResizeHandle)
    }
    private var selectDrag: SelectDrag?
    private var subscriptions: Set<AnyCancellable> = []
    private(set) var displaySize: CGSize
    private var scaledFor: CGFloat = 0

    init(model: ScreenshotEditorModel, displaySize: CGSize) {
        self.doc = model.doc
        self.model = model
        self.displaySize = displaySize
        self.marks = MarksView(factor: AnnotationCanvasView.factor(doc: model.doc, display: displaySize),
                               source: AnnotationRenderer.Source(image: model.doc.image, scale: model.doc.scale))
        super.init(frame: NSRect(origin: .zero, size: displaySize))
        wantsLayer = true
        layer?.cornerRadius = 8
        layer?.masksToBounds = true
        imageLayer.frame = bounds
        imageLayer.contentsGravity = .resize
        layer?.addSublayer(imageLayer)
        marks.frame = bounds
        marks.autoresizingMask = [.width, .height]
        addSubview(marks)
        marks.items = doc.items
        marks.cropRect = doc.cropRect

        doc.$items.sink { [weak self] items in
            guard let self else { return }
            self.marks.items = items
            if let sid = self.model?.selectedID, !items.contains(where: { $0.id == sid }) {
                self.model?.selectedID = nil
            }
            self.window?.invalidateCursorRects(for: self)
        }.store(in: &subscriptions)
        doc.$cropRect.sink { [weak self] crop in
            self?.marks.cropRect = crop
        }.store(in: &subscriptions)
        model.$selectedID.sink { [weak self] sid in
            guard let self else { return }
            self.marks.selectedID = sid
            self.window?.invalidateCursorRects(for: self)
        }.store(in: &subscriptions)
        model.$pendingCrop.sink { [weak self] crop in
            self?.marks.pendingCrop = crop
        }.store(in: &subscriptions)
        model.$secretSuggestions.sink { [weak self] suggestions in
            guard let self else { return }
            let scale = self.doc.scale
            let bounds = self.doc.bounds
            self.marks.suggestionRects = suggestions.map { $0.pointRect(scale: scale, clampedTo: bounds) }
        }.store(in: &subscriptions)
        model.$tool.sink { [weak self] tool in
            guard let self else { return }
            self.marks.showSuggestions = tool.isPrivacy
            self.window?.invalidateCursorRects(for: self)
        }.store(in: &subscriptions)
        let clearBlockedInteractions: (AnnotationCanvasView) -> Void = { view in
            view.dragStart = nil
            view.linePoints = []
            view.selectDrag = nil
            view.marks.draft = nil
            view.marks.movingPreview = nil
            view.window?.invalidateCursorRects(for: view)
        }
        model.$status.sink { [weak self] status in
            guard let self, ScreenshotEditorModel.blocksEditing(status) else { return }
            clearBlockedInteractions(self)
        }.store(in: &subscriptions)
        model.$busyExporting.sink { [weak self] busy in
            guard let self, busy else { return }
            clearBlockedInteractions(self)
        }.store(in: &subscriptions)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    override var isFlipped: Bool { true }
    override var acceptsFirstResponder: Bool { model?.editingBlocked != true }
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { model?.editingBlocked != true }

    static func factor(doc: ScreenshotDocument, display: CGSize) -> CGFloat {
        doc.pointSize.width > 0 ? display.width / doc.pointSize.width : 1
    }
    var factor: CGFloat { Self.factor(doc: doc, display: displaySize) }

    func setDisplaySize(_ size: CGSize) {
        guard size != displaySize else { return }
        displaySize = size
        setFrameSize(size)
        marks.factor = factor
        scaledFor = 0
        rescaleIfNeeded()
    }

    override func layout() {
        super.layout()
        imageLayer.frame = bounds
    }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        rescaleIfNeeded()
        window?.invalidateCursorRects(for: self)
    }

    override func viewDidChangeBackingProperties() {
        super.viewDidChangeBackingProperties()
        rescaleIfNeeded()
    }

    private func rescaleIfNeeded() {
        let scale = window?.backingScaleFactor ?? NSScreen.main?.backingScaleFactor ?? 2
        guard scale != scaledFor else { return }
        scaledFor = scale
        imageLayer.contentsScale = scale
        imageLayer.contents = Self.scaled(doc.image, to: CGSize(width: displaySize.width * scale, height: displaySize.height * scale))
    }

    static func scaled(_ image: CGImage, to size: CGSize) -> CGImage {
        let w = Int(size.width.rounded()), h = Int(size.height.rounded())
        guard w > 0, h > 0, w < image.width || h < image.height,
              let space = CGColorSpace(name: CGColorSpace.sRGB),
              let ctx = CGContext(data: nil, width: w, height: h, bitsPerComponent: 8, bytesPerRow: 0,
                                  space: space, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)
        else { return image }
        ctx.interpolationQuality = .high
        ctx.draw(image, in: CGRect(x: 0, y: 0, width: w, height: h))
        return ctx.makeImage() ?? image
    }

    // MARK: pointer

    override func resetCursorRects() {
        let cursor: NSCursor
        if model?.editingBlocked == true { cursor = .arrow }
        else if model?.tool == .text { cursor = .iBeam }
        else if model?.tool == .select { cursor = .arrow }
        else { cursor = .crosshair }
        addCursorRect(bounds, cursor: cursor)
        if model?.editingBlocked != true,
           model?.tool == .select,
           let sid = model?.selectedID,
           let selected = doc.items.first(where: { $0.id == sid }) {
            let radius: CGFloat = 8
            for entry in selected.resizeHandles {
                let center = CGPoint(x: entry.point.x * factor, y: entry.point.y * factor)
                let rect = CGRect(x: center.x - radius, y: center.y - radius, width: radius * 2, height: radius * 2)
                    .intersection(bounds)
                if !rect.isEmpty {
                    addCursorRect(rect, cursor: .crosshair)
                }
            }
        }
    }

    var handleHitTolerance: CGFloat { max(10, 10 / max(factor, 0.25)) }

    func beginSelectDrag(at p: CGPoint) {
        guard let model, !model.editingBlocked, model.tool == .select else { return }
        if let sid = model.selectedID,
           let selected = doc.items.first(where: { $0.id == sid }),
           let handle = selected.hitTestHandle(p, tolerance: handleHitTolerance) {
            selectDrag = .resize(original: selected, handle: handle)
            return
        }
        if let hit = doc.hitTest(p, tolerance: max(8, 8 / max(factor, 0.25))) {
            model.selectedID = hit.id
            selectDrag = .move(original: hit, originPoint: p)
        } else {
            model.selectedID = nil
            selectDrag = nil
        }
    }

    func updateSelectDrag(to p: CGPoint) {
        guard let model, !model.editingBlocked, model.tool == .select, let drag = selectDrag else { return }
        switch drag {
        case let .move(orig, originPt):
            let delta = CGVector(dx: p.x - originPt.x, dy: p.y - originPt.y)
            marks.movingPreview = orig.translated(by: delta, clampedTo: doc.bounds)
        case let .resize(orig, handle):
            marks.movingPreview = orig.resized(handle: handle, to: p, clampedTo: doc.bounds)
        }
    }

    func endSelectDrag() {
        guard let model, !model.editingBlocked, model.tool == .select else { return }
        if let preview = marks.movingPreview {
            doc.replace(preview)
        }
        marks.movingPreview = nil
        selectDrag = nil
        window?.invalidateCursorRects(for: self)
    }

    func cancelSelectDrag() {
        marks.movingPreview = nil
        selectDrag = nil
        window?.invalidateCursorRects(for: self)
    }

    func imagePoint(_ event: NSEvent) -> CGPoint {
        let p = convert(event.locationInWindow, from: nil)
        return CGPoint(x: p.x / factor, y: p.y / factor)
    }

    override func mouseDown(with event: NSEvent) {
        guard let model, !model.editingBlocked else { return }
        window?.makeFirstResponder(self)
        let p = imagePoint(event)

        // Clicking a suggested secret box while in Privacy mode immediately redacts it.
        if model.tool.isPrivacy, let hit = model.secretSuggestions.first(where: {
            $0.pointRect(scale: doc.scale, clampedTo: doc.bounds).insetBy(dx: -4, dy: -4).contains(p)
        }) {
            model.redactSuggestion(hit)
            return
        }

        if model.tool == .select {
            beginSelectDrag(at: p)
            return
        }

        if model.tool == .counter {
            doc.add(doc.counter(at: p, color: model.color, width: model.width))
            return
        }

        if model.tool == .text { return }
        dragStart = p
        linePoints = [p]
    }

    override func mouseDragged(with event: NSEvent) {
        guard let model, !model.editingBlocked else { return }
        let p = imagePoint(event)

        if model.tool == .select {
            updateSelectDrag(to: p)
            return
        }

        guard let start = dragStart else { return }
        if model.tool == .crop {
            let r = SelectionGeometry.rect(from: start, to: p, in: doc.bounds)
            if r.width >= ScreenshotDocument.minimumCropSide && r.height >= ScreenshotDocument.minimumCropSide {
                model.pendingCrop = r
            }
            return
        }
        if model.tool == .line {
            if let last = linePoints.last, hypot(p.x - last.x, p.y - last.y) >= 0.5 / max(factor, 0.01) { linePoints.append(p) }
            marks.draft = doc.line(linePoints, color: model.color, width: model.width,
                                   straight: event.modifierFlags.contains(.shift))
            return
        }
        drag(from: start, to: p, tool: model.tool, color: model.color,
             width: model.width, square: event.modifierFlags.contains(.shift))
    }

    override func mouseUp(with event: NSEvent) {
        guard let model, !model.editingBlocked else { return }
        let p = imagePoint(event)

        if model.tool == .select {
            endSelectDrag()
            return
        }

        if model.tool == .counter { return }
        if model.tool == .crop {
            dragStart = nil
            return
        }
        if model.tool == .text {
            if model.textAt != nil { model.commitText() }
            model.textAt = doc.clamp(p)
            return
        }
        if model.tool == .line {
            if dragStart != nil {
                linePoints.append(p)
                if let a = doc.line(linePoints, color: model.color, width: model.width,
                                    straight: event.modifierFlags.contains(.shift)) { doc.add(a) }
            }
            dragStart = nil
            linePoints = []
            marks.draft = nil
            return
        }
        if let start = dragStart {
            finish(from: start, to: p, tool: model.tool, color: model.color,
                   width: model.width, square: event.modifierFlags.contains(.shift))
        }
    }

    func drag(from a: CGPoint, to b: CGPoint, tool: AnnotationTool, color: AnnotationColor,
              width: AnnotationWidth = .medium, square: Bool = false) {
        guard model?.editingBlocked != true else { return }
        marks.draft = doc.shape(tool, from: a, to: b, color: color, width: width, square: square)
    }

    func finish(from a: CGPoint, to b: CGPoint, tool: AnnotationTool, color: AnnotationColor,
                width: AnnotationWidth = .medium, square: Bool = false) {
        guard model?.editingBlocked != true else { return }
        if let shape = doc.shape(tool, from: a, to: b, color: color, width: width, square: square) { doc.add(shape) }
        dragStart = nil
        marks.draft = nil
    }

    // MARK: keyboard shortcuts

    override func keyDown(with event: NSEvent) {
        guard let model, !model.editingBlocked else {
            super.keyDown(with: event)
            return
        }
        // Delete / Backspace removes the currently selected annotation.
        if (event.keyCode == 51 || event.keyCode == 117), model.selectedID != nil {
            model.deleteSelected()
            return
        }
        // Return commits active crop.
        if (event.keyCode == 36 || event.keyCode == 76), model.tool == .crop {
            model.applyCrop()
            return
        }
        guard event.modifierFlags.intersection([.command, .control, .option]).isEmpty,
              let key = event.charactersIgnoringModifiers?.lowercased(),
              let action = Self.keyAction(key) else {
            super.keyDown(with: event)
            return
        }
        switch action {
        case .tool(let t):
            if t == .mosaic || t == .redact { model.selectPrivacyTool() }
            else { model.tool = t }
        case .color(let c): model.color = c
        case .thinner: model.width = model.width.thinner
        case .thicker: model.width = model.width.thicker
        }
    }

    enum KeyAction: Equatable {
        case tool(AnnotationTool)
        case color(AnnotationColor)
        case thinner, thicker
    }

    static func keyAction(_ key: String) -> KeyAction? {
        switch key {
        case "v": return .tool(.select)
        case "a": return .tool(.arrow)
        case "l": return .tool(.line)
        case "r": return .tool(.rect)
        case "o": return .tool(.ellipse)
        case "h": return .tool(.highlight)
        case "t": return .tool(.text)
        case "n": return .tool(.counter)
        case "m": return .tool(.mosaic)
        case "c": return .tool(.crop)
        case "[": return .thinner
        case "]": return .thicker
        case "1": return .color(.red)
        case "2": return .color(.orange)
        case "3": return .color(.yellow)
        case "4": return .color(.green)
        case "5": return .color(.blue)
        case "6": return .color(.ink)
        default: return nil
        }
    }

    override func cancelOperation(_ sender: Any?) {
        if selectDrag != nil { cancelSelectDrag() }
        else if model?.textAt != nil { model?.cancelText() }
        else if model?.tool == .crop { model?.cancelCrop() }
        else if model?.selectedID != nil { model?.selectedID = nil }
        else { onCancel() }
    }
}

/// Renders committed marks, active drag draft, selection handles, crop mask, and secret suggestion overlays.
final class MarksView: NSView {
    var factor: CGFloat { didSet { needsDisplay = true } }
    var items: [Annotation] = [] { didSet { syncTiles(); needsDisplay = true } }
    var draft: Annotation? { didSet { needsDisplay = true } }
    var selectedID: UUID? { didSet { needsDisplay = true } }
    var movingPreview: Annotation? { didSet { needsDisplay = true } }
    var cropRect: CGRect? { didSet { needsDisplay = true } }
    var pendingCrop: CGRect? { didSet { needsDisplay = true } }
    var suggestionRects: [CGRect] = [] { didSet { needsDisplay = true } }
    var showSuggestions: Bool = false { didSet { needsDisplay = true } }
    struct MosaicTileKey: Equatable {
        let rect: CGRect
        let block: CGFloat
    }
    private struct CachedMosaicTile {
        let key: MosaicTileKey
        let image: CGImage
    }
    private(set) var draws = 0
    private let source: AnnotationRenderer.Source
    private var tiles: [UUID: CachedMosaicTile] = [:]

    func cachedTileForTesting(id: UUID) -> CGImage? { tiles[id]?.image }

    init(factor: CGFloat, source: AnnotationRenderer.Source) {
        self.factor = factor
        self.source = source
        super.init(frame: .zero)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    override var isFlipped: Bool { true }
    override func hitTest(_ point: NSPoint) -> NSView? { nil }

    private func syncTiles() {
        let keep = Set(items.map(\.id))
        tiles = tiles.filter { keep.contains($0.key) }
        for item in items {
            guard case .mosaic(let r) = item.kind else {
                tiles.removeValue(forKey: item.id)
                continue
            }
            let key = MosaicTileKey(rect: r, block: item.width.block)
            if tiles[item.id]?.key != key {
                if let tile = AnnotationRenderer.mosaicTile(source, rect: r, block: item.width.block) {
                    tiles[item.id] = CachedMosaicTile(key: key, image: tile)
                } else {
                    tiles.removeValue(forKey: item.id)
                }
            }
        }
    }

    override func draw(_ dirtyRect: NSRect) {
        draws += 1
        guard let ctx = NSGraphicsContext.current?.cgContext else { return }
        ctx.saveGState()
        ctx.scaleBy(x: factor, y: factor)

        for item in items {
            if let moving = movingPreview, moving.id == item.id {
                AnnotationRenderer.draw(moving, in: ctx, source: source, tile: nil)
            } else {
                AnnotationRenderer.draw(item, in: ctx, source: source, tile: tiles[item.id]?.image)
            }
        }
        if let draft {
            AnnotationRenderer.draw(draft, in: ctx, source: source, tile: nil)
        }

        // Draw selection chrome and real resize handles only for resizable marks.
        if let active = movingPreview ?? items.first(where: { $0.id == selectedID }) {
            let handles = active.resizeHandles
            let invScale = 1 / max(factor, 0.25)
            ctx.saveGState()
            ctx.setStrokeColor(NSColor.controlAccentColor.cgColor)
            ctx.setLineWidth(1.5 * invScale)
            ctx.setLineDash(phase: 0, lengths: [4 * invScale, 3 * invScale])
            if let rect = active.resizableRect {
                ctx.stroke(rect)
            } else if handles.count == 2 {
                ctx.move(to: handles[0].point)
                ctx.addLine(to: handles[1].point)
                ctx.strokePath()
            } else {
                ctx.stroke(active.boundingRect.insetBy(dx: -3, dy: -3))
            }
            if !handles.isEmpty {
                ctx.setLineDash(phase: 0, lengths: [])
                let handle = 7 * invScale
                ctx.setFillColor(NSColor.white.cgColor)
                for entry in handles {
                    let hRect = CGRect(x: entry.point.x - handle / 2, y: entry.point.y - handle / 2,
                                       width: handle, height: handle)
                    ctx.fillEllipse(in: hRect)
                    ctx.strokeEllipse(in: hRect)
                }
            }
            ctx.restoreGState()
        }

        // Draw clickable secret suggestion highlights when Privacy tool is active.
        if showSuggestions && !suggestionRects.isEmpty {
            ctx.saveGState()
            ctx.setFillColor(NSColor.systemOrange.withAlphaComponent(0.18).cgColor)
            ctx.setStrokeColor(NSColor.systemOrange.cgColor)
            ctx.setLineWidth(1.5 / max(factor, 0.25))
            ctx.setLineDash(phase: 0, lengths: [4 / max(factor, 0.25), 3 / max(factor, 0.25)])
            for r in suggestionRects {
                ctx.fill(r)
                ctx.stroke(r)
            }
            ctx.restoreGState()
        }

        // Dim outside active/committed crop region.
        if let activeCrop = pendingCrop ?? cropRect {
            let full = CGRect(x: 0, y: 0, width: bounds.width / max(factor, 0.01), height: bounds.height / max(factor, 0.01))
            let mask = CGMutablePath()
            mask.addRect(full)
            mask.addRect(activeCrop)
            ctx.saveGState()
            ctx.setFillColor(NSColor(white: 0, alpha: pendingCrop != nil ? 0.48 : 0.32).cgColor)
            ctx.addPath(mask)
            ctx.fillPath(using: .evenOdd)
            ctx.setStrokeColor((pendingCrop != nil ? ScreenshotSelector.brand : NSColor.white.withAlphaComponent(0.7)).cgColor)
            ctx.setLineWidth(1.5 / max(factor, 0.25))
            ctx.stroke(activeCrop)
            ctx.restoreGState()
        }

        ctx.restoreGState()
    }
}

struct AnnotationCanvas: NSViewRepresentable {
    @ObservedObject var model: ScreenshotEditorModel
    let displaySize: CGSize
    let onCancel: () -> Void

    func makeNSView(context: Context) -> AnnotationCanvasView {
        let v = AnnotationCanvasView(model: model, displaySize: displaySize)
        v.onCancel = onCancel
        return v
    }

    func updateNSView(_ v: AnnotationCanvasView, context: Context) {
        v.onCancel = onCancel
        v.setDisplaySize(displaySize)
    }
}
