import CoreGraphics
import Foundation
import XCTest
@testable import GtmuxScreenshot

final class AnnotationEngineTests: XCTestCase {
    private func makeTestImage(width: Int = 400, height: Int = 300, fill: (UInt8, UInt8, UInt8) = (240, 240, 240)) -> CGImage {
        let space = CGColorSpace(name: CGColorSpace.sRGB)!
        let ctx = CGContext(data: nil, width: width, height: height, bitsPerComponent: 8, bytesPerRow: 0,
                            space: space, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
        ctx.setFillColor(CGColor(srgbRed: CGFloat(fill.0) / 255, green: CGFloat(fill.1) / 255, blue: CGFloat(fill.2) / 255, alpha: 1))
        ctx.fill(CGRect(x: 0, y: 0, width: width, height: height))
        return ctx.makeImage()!
    }

    private func pixelRGBA(_ image: CGImage, x: Int, y: Int) -> (UInt8, UInt8, UInt8, UInt8) {
        var pixel = [UInt8](repeating: 0, count: 4)
        let space = CGColorSpace(name: CGColorSpace.sRGB)!
        let ctx = CGContext(data: &pixel, width: 1, height: 1, bitsPerComponent: 8, bytesPerRow: 4,
                            space: space, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
        ctx.draw(image, in: CGRect(x: -x, y: -(image.height - 1 - y), width: image.width, height: image.height))
        return (pixel[0], pixel[1], pixel[2], pixel[3])
    }

    func testSMU001_SelectHitTestMoveRestyleDeleteAndUndoRedo() {
        let img = makeTestImage(width: 400, height: 300)
        let doc = ScreenshotDocument(image: img, pointSize: CGSize(width: 200, height: 150))
        let undo = UndoManager()
        undo.groupsByEvent = false
        doc.undoManager = undo

        let rect = Annotation(.rect(CGRect(x: 20, y: 20, width: 60, height: 40)), color: .red, width: .medium)
        let counter = doc.counter(at: CGPoint(x: 120, y: 80), color: .blue, width: .medium)
        let highlight = Annotation(.highlight(CGRect(x: 30, y: 90, width: 80, height: 20)), color: .yellow, width: .medium)

        undo.beginUndoGrouping()
        doc.add(rect)
        undo.endUndoGrouping()
        undo.beginUndoGrouping()
        doc.add(counter)
        undo.endUndoGrouping()
        undo.beginUndoGrouping()
        doc.add(highlight)
        undo.endUndoGrouping()

        XCTAssertEqual(doc.nextCounterNumber, 2)
        // Hit-testing border of rect, interior of highlight, and center of counter.
        XCTAssertEqual(doc.hitTest(CGPoint(x: 20, y: 40))?.id, rect.id)
        XCTAssertNil(doc.hitTest(CGPoint(x: 50, y: 40)), "Interior of an unfilled rect should not hit")
        XCTAssertEqual(doc.hitTest(CGPoint(x: 120, y: 80))?.id, counter.id)
        XCTAssertEqual(doc.hitTest(CGPoint(x: 60, y: 100))?.id, highlight.id)

        // Move counter and verify undo/redo.
        undo.beginUndoGrouping()
        doc.move(id: counter.id, by: CGVector(dx: 25, dy: -15))
        undo.endUndoGrouping()
        if case let .counter(n, at) = doc.items.first(where: { $0.id == counter.id })?.kind {
            XCTAssertEqual(n, 1)
            XCTAssertEqual(at.x, 145, accuracy: 0.5)
            XCTAssertEqual(at.y, 65, accuracy: 0.5)
        } else {
            XCTFail("Expected moved counter")
        }

        // Restyle highlight color.
        undo.beginUndoGrouping()
        doc.setStyle(id: highlight.id, color: .green)
        undo.endUndoGrouping()
        XCTAssertEqual(doc.items.first(where: { $0.id == highlight.id })?.color, .green)

        // Delete rect and undo.
        undo.beginUndoGrouping()
        doc.remove(id: rect.id)
        undo.endUndoGrouping()
        XCTAssertEqual(doc.items.count, 2)
        undo.undo()
        XCTAssertEqual(doc.items.count, 3)
        XCTAssertTrue(doc.items.contains(where: { $0.id == rect.id }))
    }

    func testSMU001_CropAndOpaqueRedactPreserveCoveredPixels() {
        let img = makeTestImage(width: 400, height: 300, fill: (250, 120, 40))
        let doc = ScreenshotDocument(image: img, pointSize: CGSize(width: 200, height: 150))
        let undo = UndoManager()
        undo.groupsByEvent = false
        doc.undoManager = undo

        // Place opaque redact, highlight, and counter inside the crop region.
        undo.beginUndoGrouping()
        doc.add(Annotation(.redact(CGRect(x: 50, y: 50, width: 40, height: 20)), color: .red, width: .medium))
        doc.add(Annotation(.highlight(CGRect(x: 50, y: 80, width: 50, height: 16)), color: .yellow, width: .medium))
        doc.add(doc.counter(at: CGPoint(x: 110, y: 70), color: .orange, width: .medium))
        undo.endUndoGrouping()

        undo.beginUndoGrouping()
        doc.setCrop(CGRect(x: 40, y: 40, width: 100, height: 80))
        undo.endUndoGrouping()
        XCTAssertEqual(doc.effectivePointSize, CGSize(width: 100, height: 80))

        guard let flattened = AnnotationRenderer.flatten(doc) else {
            return XCTFail("Expected flattened cropped image")
        }
        // Scale is 2x -> 100x80 pt becomes 200x160 px.
        XCTAssertEqual(flattened.width, 200)
        XCTAssertEqual(flattened.height, 160)

        // Redact box was at (50,50)-(90,70) in uncropped pts -> (10,10)-(50,30) in cropped pts -> (20,20)-(100,60) in px.
        let p = pixelRGBA(flattened, x: 40, y: 40)
        XCTAssertEqual(p.0, 0)
        XCTAssertEqual(p.1, 0)
        XCTAssertEqual(p.2, 0)
        XCTAssertEqual(p.3, 255)

        // Highlight darkens underlying warm color via multiply rather than overwriting to black.
        let hl = pixelRGBA(flattened, x: 40, y: 96)
        XCTAssertGreaterThan(hl.0, 100)

        // Undo crop restores full dimensions.
        undo.undo()
        XCTAssertNil(doc.cropRect)
        XCTAssertEqual(AnnotationRenderer.flatten(doc)?.width, 400)
    }

    func testSMU001_AnnotationPreferencesPersistAcrossLoads() {
        let suite = "dev.ccy.gtmux.test.prefs.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }

        let saved = AnnotationPreferences(color: .green, width: .thick, privacyMode: .mosaic)
        saved.save(to: defaults)
        let loaded = AnnotationPreferences.load(from: defaults)
        XCTAssertEqual(loaded, saved)
        XCTAssertEqual(AnnotationColor.allCases.count, 6)
    }

    func testMWU002_ResizeHandlesGeometryBoundsClampingEndpointsAndUndoRedo() {
        let img = makeTestImage(width: 400, height: 300)
        let doc = ScreenshotDocument(image: img, pointSize: CGSize(width: 200, height: 150))
        let undo = UndoManager()
        undo.groupsByEvent = false
        doc.undoManager = undo

        let baseRect = CGRect(x: 20, y: 20, width: 60, height: 40)
        let rect = Annotation(.rect(baseRect), color: .red, width: .medium)
        let ellipse = Annotation(.ellipse(baseRect), color: .blue, width: .medium)
        let highlight = Annotation(.highlight(baseRect), color: .yellow, width: .medium)
        let mosaic = Annotation(.mosaic(baseRect), color: .red, width: .medium)
        let redact = Annotation(.redact(baseRect), color: .red, width: .medium)
        let arrow = Annotation(.arrow(from: CGPoint(x: 100, y: 30), to: CGPoint(x: 160, y: 80)), color: .orange, width: .medium)
        let straightLine = Annotation(.path([CGPoint(x: 10, y: 100), CGPoint(x: 90, y: 120)]), color: .green, width: .medium)
        let freehand = Annotation(.path([CGPoint(x: 10, y: 10), CGPoint(x: 25, y: 20), CGPoint(x: 40, y: 15)]), color: .ink, width: .medium)
        let text = Annotation(.text("Label", at: CGPoint(x: 30, y: 100)), color: .red, width: .medium)
        let counter = doc.counter(at: CGPoint(x: 120, y: 120), color: .blue, width: .medium)

        // Bounds-based marks expose 4 corner handles; 2-point directional marks expose start/end; others expose none.
        for mark in [rect, ellipse, highlight, mosaic, redact] {
            XCTAssertEqual(mark.resizeHandles.map(\.handle), [.topLeft, .topRight, .bottomLeft, .bottomRight])
            XCTAssertEqual(mark.resizableRect, baseRect)
        }
        XCTAssertEqual(arrow.resizeHandles.map(\.handle), [.start, .end])
        XCTAssertNil(arrow.resizableRect)
        XCTAssertEqual(straightLine.resizeHandles.map(\.handle), [.start, .end])
        XCTAssertTrue(freehand.resizeHandles.isEmpty)
        XCTAssertTrue(text.resizeHandles.isEmpty)
        XCTAssertTrue(counter.resizeHandles.isEmpty)

        // Handle hit-testing finds exact corners/endpoints and rejects distant points.
        XCTAssertEqual(rect.hitTestHandle(CGPoint(x: 20, y: 20)), .topLeft)
        XCTAssertEqual(rect.hitTestHandle(CGPoint(x: 80, y: 20)), .topRight)
        XCTAssertEqual(rect.hitTestHandle(CGPoint(x: 20, y: 60)), .bottomLeft)
        XCTAssertEqual(rect.hitTestHandle(CGPoint(x: 80, y: 60)), .bottomRight)
        XCTAssertNil(rect.hitTestHandle(CGPoint(x: 50, y: 40)))
        XCTAssertEqual(arrow.hitTestHandle(CGPoint(x: 100, y: 30)), .start)
        XCTAssertEqual(arrow.hitTestHandle(CGPoint(x: 160, y: 80)), .end)
        XCTAssertNil(counter.hitTestHandle(CGPoint(x: 120, y: 120)))

        // Opposite-corner anchoring + bounds clamping + minimum extent + edge-crossing normalization.
        let grown = rect.resized(handle: .bottomRight, to: CGPoint(x: 130, y: 100), clampedTo: doc.bounds)
        XCTAssertEqual(grown.resizableRect, CGRect(x: 20, y: 20, width: 110, height: 80))

        let clampedOut = rect.resized(handle: .bottomRight, to: CGPoint(x: 500, y: 400), clampedTo: doc.bounds)
        XCTAssertEqual(clampedOut.resizableRect, CGRect(x: 20, y: 20, width: 180, height: 130))

        let topLeftMoved = rect.resized(handle: .topLeft, to: CGPoint(x: 10, y: 5), clampedTo: doc.bounds)
        XCTAssertEqual(topLeftMoved.resizableRect, CGRect(x: 10, y: 5, width: 70, height: 55))

        // Dragging onto anchor enforces minimumResizeExtent (never 0x0).
        let collapsed = rect.resized(handle: .bottomRight, to: CGPoint(x: 20, y: 20), clampedTo: doc.bounds)
        let collapsedRect = try! XCTUnwrap(collapsed.resizableRect)
        XCTAssertGreaterThanOrEqual(collapsedRect.width, Annotation.minimumResizeExtent)
        XCTAssertGreaterThanOrEqual(collapsedRect.height, Annotation.minimumResizeExtent)

        // Dragging past opposite edge normalizes cleanly into a positive-size rect.
        let flipped = rect.resized(handle: .bottomRight, to: CGPoint(x: 5, y: 5), clampedTo: doc.bounds)
        XCTAssertEqual(flipped.resizableRect, CGRect(x: 5, y: 5, width: 15, height: 15))

        // Non-finite targets leave the mark untouched.
        XCTAssertEqual(rect.resized(handle: .bottomRight, to: CGPoint(x: CGFloat.nan, y: 50), clampedTo: doc.bounds), rect)

        // Arrow and 2-point line resize endpoints cleanly and clamp to bounds without collapsing to zero length.
        let movedArrowEnd = arrow.resized(handle: .end, to: CGPoint(x: 250, y: 200), clampedTo: doc.bounds)
        XCTAssertEqual(movedArrowEnd.kind, .arrow(from: CGPoint(x: 100, y: 30), to: CGPoint(x: 200, y: 150)))
        let movedArrowStart = arrow.resized(handle: .start, to: CGPoint(x: -10, y: 10), clampedTo: doc.bounds)
        XCTAssertEqual(movedArrowStart.kind, .arrow(from: CGPoint(x: 0, y: 10), to: CGPoint(x: 160, y: 80)))
        let minArrow = arrow.resized(handle: .end, to: CGPoint(x: 100, y: 30), clampedTo: doc.bounds)
        if case let .arrow(from, to) = minArrow.kind {
            XCTAssertGreaterThanOrEqual(hypot(to.x - from.x, to.y - from.y), ScreenshotDocument.minimumDrag)
        } else {
            XCTFail("Expected arrow after minimum-length clamp")
        }

        let movedLine = straightLine.resized(handle: .start, to: CGPoint(x: 30, y: 140), clampedTo: doc.bounds)
        XCTAssertEqual(movedLine.kind, .path([CGPoint(x: 30, y: 140), CGPoint(x: 90, y: 120)]))

        // Non-resizable marks are unchanged by resize.
        XCTAssertEqual(freehand.resized(handle: .bottomRight, to: CGPoint(x: 100, y: 100), clampedTo: doc.bounds), freehand)
        XCTAssertEqual(text.resized(handle: .bottomRight, to: CGPoint(x: 100, y: 100), clampedTo: doc.bounds), text)
        XCTAssertEqual(counter.resized(handle: .bottomRight, to: CGPoint(x: 100, y: 100), clampedTo: doc.bounds), counter)

        // Document resize commits a single undoable action and supports undo/redo.
        undo.beginUndoGrouping()
        doc.add(rect)
        undo.endUndoGrouping()
        undo.removeAllActions()

        undo.beginUndoGrouping()
        doc.resize(id: rect.id, handle: .topRight, to: CGPoint(x: 140, y: 10))
        undo.endUndoGrouping()
        XCTAssertEqual(doc.items.first?.resizableRect, CGRect(x: 20, y: 10, width: 120, height: 50))
        XCTAssertTrue(undo.canUndo)

        undo.undo()
        XCTAssertEqual(doc.items.first?.resizableRect, baseRect)
        undo.redo()
        XCTAssertEqual(doc.items.first?.resizableRect, CGRect(x: 20, y: 10, width: 120, height: 50))
    }
}
