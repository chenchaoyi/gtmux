import CoreGraphics
import Foundation
import XCTest
@testable import GtmuxScreenshot

/// Property-based tests for PBT-029: ScrollStitcher & AnnotationDocument invariants.
final class ScreenshotPBTTests: XCTestCase {
    private struct SeededRNG {
        var state: UInt64
        mutating func next() -> UInt64 {
            state = state &* 6364136223846793005 &+ 1442695040888963407
            return state
        }
        mutating func int(in range: ClosedRange<Int>) -> Int {
            let span = UInt64(range.upperBound - range.lowerBound + 1)
            return range.lowerBound + Int(next() % span)
        }
        mutating func double(in range: ClosedRange<Double>) -> Double {
            let unit = Double(next() >> 11) / Double(1 << 53)
            return range.lowerBound + unit * (range.upperBound - range.lowerBound)
        }
    }

    private func makeScrollFrame(width: Int, height: Int, offset: Int) -> CGImage {
        let bpr = width * 4
        var data = [UInt8](repeating: 255, count: height * bpr)
        for y in 0..<height {
            let cy = offset + y
            let base = y * bpr
            let r = UInt8((cy * 37 + 19) % 210 + 20)
            let g = UInt8((cy * 73 + 41) % 210 + 20)
            let b = UInt8((cy * 113 + 7) % 210 + 20)
            for x in 0..<width {
                let i = base + x * 4
                let pat = ((x + cy * 5) % 23) < 6 ? UInt8(30) : UInt8(0)
                data[i] = r &+ pat; data[i + 1] = g &+ pat; data[i + 2] = b; data[i + 3] = 255
            }
        }
        let provider = CGDataProvider(data: Data(data) as CFData)!
        return CGImage(width: width, height: height, bitsPerComponent: 8, bitsPerPixel: 32, bytesPerRow: bpr,
                       space: CGColorSpace(name: CGColorSpace.sRGB)!,
                       bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.premultipliedLast.rawValue),
                       provider: provider, decode: nil, shouldInterpolate: false, intent: .defaultIntent)!
    }

    func testPBT029_ScrollStitcherHeightBoundsIdempotenceAndDeterminism() {
        var rng = SeededRNG(state: 0x5EED_029A)
        for _ in 0..<40 {
            let width = rng.int(in: 80...200)
            let height = rng.int(in: 80...160)
            let cap = rng.int(in: height...(height + 320))
            let steps = rng.int(in: 2...8)
            var offsets: [Int] = [0]
            var cur = 0
            for _ in 1..<steps {
                // Mix zero-scroll duplicates and positive downward steps.
                let delta = rng.int(in: 0...4) == 0 ? 0 : rng.int(in: 8...max(9, height / 3))
                cur += delta
                offsets.append(cur)
            }
            let frames = offsets.map { makeScrollFrame(width: width, height: height, offset: $0) }

            let s1 = ScrollStitcher(maxHeight: cap)
            let s2 = ScrollStitcher(maxHeight: cap)
            var prevH = 0
            for (idx, frame) in frames.enumerated() {
                let step1 = s1.append(frame)
                let step2 = s2.append(frame)
                XCTAssertEqual(step1, step2, "Stitching must be deterministic")
                XCTAssertGreaterThanOrEqual(s1.currentHeight, prevH, "Height must be monotonic")
                XCTAssertLessThanOrEqual(s1.currentHeight, cap, "Height must never exceed cap")
                if idx > 0 && offsets[idx] == offsets[idx - 1] && !s1.state.isFull {
                    XCTAssertEqual(s1.currentHeight, prevH, "Duplicate frame must add zero height")
                }
                prevH = s1.currentHeight
            }
            if let img1 = s1.compose(), let img2 = s2.compose() {
                XCTAssertEqual(img1.width, img2.width)
                XCTAssertEqual(img1.height, img2.height)
                XCTAssertLessThanOrEqual(img1.height, cap)
            } else {
                XCTFail("Expected composed image")
            }
        }
    }

    func testPBT029_AnnotationDocumentCropMoveAndOpaqueRedactInvariants() {
        var rng = SeededRNG(state: 0x5EED_029B)
        let space = CGColorSpace(name: CGColorSpace.sRGB)!
        let ctx = CGContext(data: nil, width: 300, height: 240, bitsPerComponent: 8, bytesPerRow: 0,
                            space: space, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
        ctx.setFillColor(CGColor(srgbRed: 0.9, green: 0.4, blue: 0.2, alpha: 1))
        ctx.fill(CGRect(x: 0, y: 0, width: 300, height: 240))
        let baseImage = ctx.makeImage()!

        for _ in 0..<100 {
            let doc = ScreenshotDocument(image: baseImage, pointSize: CGSize(width: 150, height: 120))
            let undo = UndoManager()
            undo.groupsByEvent = false
            doc.undoManager = undo

            let rx = rng.double(in: 5...90), ry = rng.double(in: 5...70)
            let rw = rng.double(in: 12...40), rh = rng.double(in: 12...30)
            let redact = Annotation(.redact(CGRect(x: rx, y: ry, width: rw, height: rh)), color: .red, width: .medium)
            let counter = doc.counter(at: CGPoint(x: rng.double(in: 10...140), y: rng.double(in: 10...110)),
                                      color: AnnotationColor.allCases[rng.int(in: 0...(AnnotationColor.allCases.count - 1))])
            undo.beginUndoGrouping()
            doc.add(redact)
            doc.add(counter)
            undo.endUndoGrouping()

            // Random move stays finite and inside bounds, and undo restores exact original.
            let dx = rng.double(in: -200...200), dy = rng.double(in: -200...200)
            let beforeCounter = counter
            undo.beginUndoGrouping()
            doc.move(id: counter.id, by: CGVector(dx: dx, dy: dy))
            undo.endUndoGrouping()
            if case let .counter(_, pt) = doc.items.first(where: { $0.id == counter.id })?.kind {
                XCTAssertTrue(pt.x.isFinite && pt.y.isFinite)
                XCTAssertGreaterThanOrEqual(pt.x, 0)
                XCTAssertLessThanOrEqual(pt.x, doc.pointSize.width)
                XCTAssertGreaterThanOrEqual(pt.y, 0)
                XCTAssertLessThanOrEqual(pt.y, doc.pointSize.height)
            }
            undo.undo()
            XCTAssertEqual(doc.items.first(where: { $0.id == counter.id }), beforeCounter)

            // Random crop always stays clamped inside bounds and flattens cleanly.
            let cx = rng.double(in: -20...100), cy = rng.double(in: -20...80)
            let cw = rng.double(in: 20...180), ch = rng.double(in: 20...150)
            undo.beginUndoGrouping()
            doc.setCrop(CGRect(x: cx, y: cy, width: cw, height: ch))
            undo.endUndoGrouping()
            if let crop = doc.cropRect {
                XCTAssertTrue(doc.bounds.contains(crop))
                XCTAssertGreaterThanOrEqual(crop.width, ScreenshotDocument.minimumCropSide)
                XCTAssertGreaterThanOrEqual(crop.height, ScreenshotDocument.minimumCropSide)
            }
            XCTAssertNotNil(AnnotationRenderer.flatten(doc))
        }
    }
}
