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
}
