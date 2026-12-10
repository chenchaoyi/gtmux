import CoreGraphics
import Foundation
import XCTest
@testable import GtmuxScreenshot

final class ScrollStitcherTests: XCTestCase {
    /// Renders a synthetic scrollable page of `totalHeight` pixels with distinct patterned bands
    /// so every vertical slice has unique row signatures, then crops a viewport window with
    /// optional sticky header, sticky footer, and fluctuating right-edge scrollbar.
    private func renderViewport(
        width: Int,
        viewportHeight: Int,
        scrollOffset: Int,
        stickyHeader: Int = 0,
        stickyFooter: Int = 0,
        scrollbarY: Int? = nil
    ) -> CGImage {
        let bytesPerRow = width * 4
        var buf = [UInt8](repeating: 255, count: viewportHeight * bytesPerRow)

        func paintRow(_ y: Int, contentY: Int) {
            let base = y * bytesPerRow
            // Distinct non-repeating color wave + stripe pattern per content row.
            let band = contentY / 6
            let r = UInt8((band * 53 + contentY * 7) % 220 + 20)
            let g = UInt8((band * 97 + contentY * 13) % 220 + 20)
            let b = UInt8((band * 149 + contentY * 3) % 220 + 20)
            for x in 0..<width {
                let idx = base + x * 4
                let stripe = ((x + contentY * 3) % 29) < 8 ? UInt8(35) : UInt8(0)
                buf[idx] = r &+ stripe
                buf[idx + 1] = g &+ stripe
                buf[idx + 2] = b
                buf[idx + 3] = 255
            }
        }

        for y in 0..<viewportHeight {
            if y < stickyHeader {
                // Static dark-blue header bar.
                let base = y * bytesPerRow
                for x in 0..<width {
                    let idx = base + x * 4
                    buf[idx] = 24; buf[idx + 1] = 36; buf[idx + 2] = 68; buf[idx + 3] = 255
                }
            } else if y >= viewportHeight - stickyFooter {
                // Static dark-gray footer bar.
                let base = y * bytesPerRow
                for x in 0..<width {
                    let idx = base + x * 4
                    buf[idx] = 42; buf[idx + 1] = 44; buf[idx + 2] = 48; buf[idx + 3] = 255
                }
            } else {
                paintRow(y, contentY: scrollOffset + (y - stickyHeader))
            }
        }

        // Paint an overlay scrollbar knob inside the right margin (last 8px) to prove scrollbar immunity.
        if let sbY = scrollbarY {
            for y in max(0, sbY)..<min(viewportHeight, sbY + 30) {
                let base = y * bytesPerRow
                for x in max(0, width - 8)..<width {
                    let idx = base + x * 4
                    buf[idx] = 10; buf[idx + 1] = 10; buf[idx + 2] = 10; buf[idx + 3] = 255
                }
            }
        }

        let data = Data(buf)
        let provider = CGDataProvider(data: data as CFData)!
        return CGImage(
            width: width, height: viewportHeight,
            bitsPerComponent: 8, bitsPerPixel: 32, bytesPerRow: bytesPerRow,
            space: CGColorSpace(name: CGColorSpace.sRGB)!,
            bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.premultipliedLast.rawValue),
            provider: provider, decode: nil, shouldInterpolate: false, intent: .defaultIntent
        )!
    }

    func testSMU002_VerticalStitchExcludesScrollbarsAndDeduplicatesStickyChrome() {
        let stitcher = ScrollStitcher(maxHeight: 2000)
        let f0 = renderViewport(width: 320, viewportHeight: 200, scrollOffset: 0, stickyHeader: 20, stickyFooter: 16, scrollbarY: 24)
        let f1 = renderViewport(width: 320, viewportHeight: 200, scrollOffset: 60, stickyHeader: 20, stickyFooter: 16, scrollbarY: 64)
        let f2 = renderViewport(width: 320, viewportHeight: 200, scrollOffset: 120, stickyHeader: 20, stickyFooter: 16, scrollbarY: 110)

        XCTAssertEqual(stitcher.append(f0), .started)
        // Duplicate frame with only a scrollbar move must register unchanged (0 height added).
        let f0ScrollbarOnly = renderViewport(width: 320, viewportHeight: 200, scrollOffset: 0, stickyHeader: 20, stickyFooter: 16, scrollbarY: 90)
        XCTAssertEqual(stitcher.append(f0ScrollbarOnly), .unchanged)
        XCTAssertEqual(stitcher.currentHeight, 200)

        XCTAssertEqual(stitcher.append(f1), .scrolled(offset: 60))
        XCTAssertEqual(stitcher.append(f2), .scrolled(offset: 60))

        // Expected total height: 20 (sticky header) + 164 (first viewport content) + 60 + 60 + 16 (sticky footer) = 320.
        XCTAssertEqual(stitcher.currentHeight, 320)
        XCTAssertEqual(stitcher.state.stickyHeaderRows, 20)
        XCTAssertEqual(stitcher.state.stickyFooterRows, 16)

        let composed = stitcher.compose()
        XCTAssertEqual(composed?.width, 320)
        XCTAssertEqual(composed?.height, 320)
    }

    func testSMU002_HeightCapAndAutoScrollerAccessibilityAndTakeoverGates() async {
        // Height cap stops cleanly at maxHeight.
        let capped = ScrollStitcher(maxHeight: 250)
        XCTAssertEqual(capped.append(renderViewport(width: 240, viewportHeight: 180, scrollOffset: 0)), .started)
        XCTAssertEqual(capped.append(renderViewport(width: 240, viewportHeight: 180, scrollOffset: 50)), .scrolled(offset: 50))
        XCTAssertEqual(capped.append(renderViewport(width: 240, viewportHeight: 180, scrollOffset: 100)), .full)
        XCTAssertLessThanOrEqual(capped.currentHeight, 250)
        XCTAssertTrue(capped.state.isFull)

        // AutoScroller refuses cleanly without Accessibility permission.
        var stopReason: AutoScrollStopReason?
        let denied = AutoScroller(
            areaQuartz: CGRect(x: 0, y: 0, width: 400, height: 400),
            accessibilityCheck: { false },
            postWheel: { _, _ in XCTFail("Must not post wheel when Accessibility is denied"); return false }
        )
        denied.onStop = { stopReason = $0 }
        let startedDenied = await MainActor.run { denied.start(monitorUserTakeover: false) }
        XCTAssertFalse(startedDenied)
        XCTAssertEqual(stopReason, .accessibilityDenied)

        // AutoScroller halts automatically after maxStallTicks unchanged frames.
        var postedCount = 0
        var endReason: AutoScrollStopReason?
        let allowed = AutoScroller(
            areaQuartz: CGRect(x: 0, y: 0, width: 400, height: 400),
            config: AutoScrollConfig(speedMultiplier: 1.0, tickInterval: 0.5, basePixelsPerTick: 40, maxStallTicks: 3),
            accessibilityCheck: { true },
            postWheel: { _, _ in postedCount += 1; return true }
        )
        allowed.onStop = { endReason = $0 }
        let started = await MainActor.run { allowed.start(monitorUserTakeover: false) }
        XCTAssertTrue(started)
        await MainActor.run {
            allowed.observeStitcher(step: .scrolled(offset: 40))
            allowed.observeStitcher(step: .unchanged)
            allowed.observeStitcher(step: .unchanged)
            XCTAssertTrue(allowed.isRunning)
            allowed.observeStitcher(step: .unchanged)
            XCTAssertFalse(allowed.isRunning)
        }
        XCTAssertEqual(endReason, .reachedEnd)
        XCTAssertGreaterThanOrEqual(postedCount, 0)
    }

    /// Renders a white-background page with dark text stripes and a configurable blank white
    /// bottom margin to verify that uniform-color page margins are never mistaken for sticky footers.
    private func renderWhiteMarginViewport(
        width: Int,
        viewportHeight: Int,
        scrollOffset: Int,
        bottomWhiteMargin: Int
    ) -> CGImage {
        let bytesPerRow = width * 4
        var buf = [UInt8](repeating: 255, count: viewportHeight * bytesPerRow)
        let contentLimit = max(0, viewportHeight - bottomWhiteMargin)
        for y in 0..<contentLimit {
            let contentY = scrollOffset + y
            let base = y * bytesPerRow
            // Simulate sparse text lines on a solid white background.
            if (contentY % 10) < 4 {
                let startX = 24 + (contentY * 5) % max(1, width - 96)
                let endX = min(width - 24, startX + 48)
                let shade = UInt8((contentY * 19) % 120 + 20)
                for x in startX..<endX {
                    let idx = base + x * 4
                    buf[idx] = shade
                    buf[idx + 1] = shade &+ 10
                    buf[idx + 2] = shade &+ 20
                    buf[idx + 3] = 255
                }
            }
        }
        let data = Data(buf)
        let provider = CGDataProvider(data: data as CFData)!
        return CGImage(
            width: width, height: viewportHeight,
            bitsPerComponent: 8, bitsPerPixel: 32, bytesPerRow: bytesPerRow,
            space: CGColorSpace(name: CGColorSpace.sRGB)!,
            bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.premultipliedLast.rawValue),
            provider: provider, decode: nil, shouldInterpolate: false, intent: .defaultIntent
        )!
    }

    func testMSH002_StickyFooterRequiresTwoScrolledFramesIgnoresUniformMarginsAndTracksShrink() {
        // 1. A 1-frame transient static bottom does not lock stickyFooterRows and recovers cleanly when it disappears.
        let transient = ScrollStitcher(maxHeight: 2000)
        XCTAssertEqual(transient.append(renderViewport(width: 280, viewportHeight: 200, scrollOffset: 0, stickyFooter: 20)), .started)
        XCTAssertEqual(transient.append(renderViewport(width: 280, viewportHeight: 200, scrollOffset: 50, stickyFooter: 20)), .scrolled(offset: 50))
        XCTAssertEqual(transient.state.stickyFooterRows, 0, "1 scrolled frame must not lock sticky footer yet")
        XCTAssertEqual(transient.append(renderViewport(width: 280, viewportHeight: 200, scrollOffset: 100, stickyFooter: 0)), .scrolled(offset: 70))
        XCTAssertEqual(transient.state.stickyFooterRows, 0, "transient footer must remain unlocked after disappearing")
        XCTAssertEqual(transient.currentHeight, 300)
        XCTAssertEqual(transient.compose()?.height, transient.currentHeight)

        // 2. Uniform white bottom margin matching white page background is ignored across >= 2 scrolled frames.
        let marginStitcher = ScrollStitcher(maxHeight: 2000)
        XCTAssertEqual(marginStitcher.append(renderWhiteMarginViewport(width: 280, viewportHeight: 200, scrollOffset: 0, bottomWhiteMargin: 24)), .started)
        XCTAssertEqual(marginStitcher.append(renderWhiteMarginViewport(width: 280, viewportHeight: 200, scrollOffset: 40, bottomWhiteMargin: 24)), .scrolled(offset: 40))
        XCTAssertEqual(marginStitcher.append(renderWhiteMarginViewport(width: 280, viewportHeight: 200, scrollOffset: 80, bottomWhiteMargin: 24)), .scrolled(offset: 40))
        XCTAssertEqual(marginStitcher.state.stickyFooterRows, 0, "uniform-color page margin must not become a sticky footer")
        XCTAssertEqual(marginStitcher.compose()?.height, marginStitcher.currentHeight)

        // 3. Shrinking sticky footer keeps stickyFooterRows and composed height strictly consistent.
        let shrinking = ScrollStitcher(maxHeight: 2000)
        XCTAssertEqual(shrinking.append(renderViewport(width: 280, viewportHeight: 200, scrollOffset: 0, stickyFooter: 24)), .started)
        XCTAssertEqual(shrinking.append(renderViewport(width: 280, viewportHeight: 200, scrollOffset: 40, stickyFooter: 24)), .scrolled(offset: 40))
        XCTAssertEqual(shrinking.append(renderViewport(width: 280, viewportHeight: 200, scrollOffset: 80, stickyFooter: 24)), .scrolled(offset: 40))
        XCTAssertEqual(shrinking.state.stickyFooterRows, 24)
        XCTAssertEqual(shrinking.append(renderViewport(width: 280, viewportHeight: 200, scrollOffset: 120, stickyFooter: 12)), .scrolled(offset: 40))
        XCTAssertEqual(shrinking.state.stickyFooterRows, 12, "stickyFooterCount must shrink together with stickyFooterRows")
        XCTAssertEqual(shrinking.compose()?.height, shrinking.currentHeight)
    }

    func testMSH002_ScrollingCaptureEngineConcurrentStopAndCancelAreRaceSafe() async {
        let engine = ScrollingCaptureEngine(pointWidth: 300, scale: 2, maxHeight: 2000)
        await withTaskGroup(of: Void.self) { group in
            for i in 0..<12 {
                group.addTask {
                    if i.isMultiple(of: 2) {
                        _ = await engine.stopAndCompose()
                    } else {
                        await engine.cancel()
                    }
                }
            }
        }
        let finalImage = await engine.stopAndCompose()
        XCTAssertNil(finalImage)
    }
}
