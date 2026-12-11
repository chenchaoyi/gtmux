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

    /// Reads an RGBA pixel from a `CGImage` at top-left coordinates `(x, y)`.
    private func rgbaPixels(of image: CGImage) -> [UInt8] {
        let bpr = image.width * 4
        var out = [UInt8](repeating: 0, count: image.height * bpr)
        let ctx = CGContext(
            data: &out,
            width: image.width,
            height: image.height,
            bitsPerComponent: 8,
            bytesPerRow: bpr,
            space: CGColorSpace(name: CGColorSpace.sRGB)!,
            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
        )!
        ctx.draw(image, in: CGRect(x: 0, y: 0, width: image.width, height: image.height))
        return out
    }

    /// Renders a macOS-style window frame with a sticky top toolbar, light off-white content,
    /// optional static textured left sidebar, and 24px dark rounded bottom window corners.
    private func renderBrowserWindowViewport(
        width: Int,
        viewportHeight: Int,
        scrollOffset: Int,
        topToolbar: Int = 40,
        leftSidebarWidth: Int = 0,
        bottomCornerRadius: Int = 24,
        contentSeed: Int = 0
    ) -> CGImage {
        let bytesPerRow = width * 4
        var buf = [UInt8](repeating: 255, count: viewportHeight * bytesPerRow)

        func setPixel(_ x: Int, _ y: Int, _ r: UInt8, _ g: UInt8, _ b: UInt8) {
            let idx = y * bytesPerRow + x * 4
            buf[idx] = r; buf[idx + 1] = g; buf[idx + 2] = b; buf[idx + 3] = 255
        }

        // Fill light off-white webpage backdrop.
        for y in 0..<viewportHeight {
            for x in 0..<width {
                setPixel(x, y, 250, 249, 246)
            }
        }

        // Paint scrolling main content inside [contentLeft ..< contentRight].
        let contentLeft = leftSidebarWidth > 0 ? leftSidebarWidth + 56 : 36
        let contentRight = width - 48
        for y in topToolbar..<viewportHeight {
            let contentY = scrollOffset + (y - topToolbar)
            // Sparse text/chart rows simulating a rich article/diagram page on off-white background.
            let lineBlock = contentY / 18
            if (contentY % 18) < 10 {
                let hash = ((lineBlock &* 2654435761) &+ (contentSeed &* 97)) & 0xFFFF
                let barStart = contentLeft + (hash % max(1, (contentRight - contentLeft) / 2))
                let barWidth = 90 + ((hash >> 3) % max(1, (contentRight - contentLeft) / 3))
                let barEnd = min(contentRight, barStart + barWidth)
                let r = UInt8(30 + (lineBlock * 41 + contentSeed * 29) % 150)
                let g = UInt8(35 + (lineBlock * 67 + contentSeed * 17) % 140)
                let b = UInt8(40 + (lineBlock * 89 + contentSeed * 53) % 140)
                for x in barStart..<barEnd {
                    let glyph = ((x + contentY * 3) % 11) < 5 ? UInt8(0) : UInt8(35)
                    setPixel(x, y, r &+ glyph, g &+ glyph, b)
                }
            }
        }

        // Paint static textured left vertical-tab sidebar (does NOT scroll with main content).
        if leftSidebarWidth > 0 {
            for y in topToolbar..<viewportHeight {
                for x in 0..<leftSidebarWidth {
                    if x == leftSidebarWidth - 1 {
                        setPixel(x, y, 160, 195, 208) // crisp 1px divider
                    } else {
                        setPixel(x, y, 184, 227, 242) // light-blue sidebar backdrop
                    }
                }
                // Static vertical tab rows every 22px + bottom "+" button at viewportHeight - 48..<viewportHeight - 28.
                if (y >= topToolbar + 12 && y < viewportHeight - 64 && (y % 22) < 6) {
                    for x in 14..<(leftSidebarWidth - 18) {
                        setPixel(x, y, 36, 58, 72)
                    }
                } else if y >= viewportHeight - 48 && y < viewportHeight - 28 {
                    let mid = leftSidebarWidth / 2
                    for x in (mid - 8)...(mid + 8) {
                        setPixel(x, y, 32, 46, 58)
                    }
                }
            }
        }

        // Paint sticky top browser toolbar.
        for y in 0..<topToolbar {
            for x in 0..<width {
                setPixel(x, y, 225, 226, 228)
            }
        }

        // Paint macOS-style dark rounded bottom-left and bottom-right window corner cutouts.
        if bottomCornerRadius > 0 {
            let r = Double(bottomCornerRadius)
            for d in 0..<bottomCornerRadius {
                let y = viewportHeight - 1 - d
                let dy = r - Double(d) - 0.5
                let inset = Int(ceil(r - sqrt(max(0, r * r - dy * dy))))
                for x in 0..<min(inset, width) {
                    setPixel(x, y, 12, 12, 14)
                    setPixel(width - 1 - x, y, 12, 12, 14)
                }
            }
        }

        let provider = CGDataProvider(data: Data(buf) as CFData)!
        return CGImage(
            width: width, height: viewportHeight,
            bitsPerComponent: 8, bitsPerPixel: 32, bytesPerRow: bytesPerRow,
            space: CGColorSpace(name: CGColorSpace.sRGB)!,
            bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.premultipliedLast.rawValue),
            provider: provider, decode: nil, shouldInterpolate: false, intent: .defaultIntent
        )!
    }

    func testSSF001_ScrollStitcherEliminatesPeriodicBottomRoundedCornerNotches() throws {
        let width = 600
        let viewportHeight = 400
        let stitcher = ScrollStitcher(maxHeight: 4000)

        let deltas = [18, 23, 75, 140]
        var offset = 0
        XCTAssertEqual(
            stitcher.append(renderBrowserWindowViewport(width: width, viewportHeight: viewportHeight, scrollOffset: 0, bottomCornerRadius: 24)),
            .started
        )
        for delta in deltas {
            offset += delta
            let step = stitcher.append(renderBrowserWindowViewport(width: width, viewportHeight: viewportHeight, scrollOffset: offset, bottomCornerRadius: 24))
            XCTAssertEqual(step, .scrolled(offset: delta), "must recover exact scroll step \(delta) even below corner radius")
        }

        let expectedHeight = viewportHeight + offset
        XCTAssertEqual(stitcher.currentHeight, expectedHeight)
        let composed = try XCTUnwrap(stitcher.compose())
        XCTAssertEqual(composed.width, width)
        XCTAssertEqual(composed.height, expectedHeight)

        let pixels = rgbaPixels(of: composed)
        let bpr = composed.width * 4
        // Throughout the stitched interior (below toolbar, above the single final bottom corner cap),
        // outer left/right edges must have ZERO dark corner cutout notches.
        for y in 40..<(expectedHeight - 30) {
            let leftIdx = y * bpr + 2 * 4
            let rightIdx = y * bpr + (width - 3) * 4
            XCTAssertGreaterThan(pixels[leftIdx], 180, "periodic dark notch leaked into left edge at y=\(y)")
            XCTAssertGreaterThan(pixels[rightIdx], 180, "periodic dark notch leaked into right edge at y=\(y)")
        }
        // The single bottom cap at the very end preserves the final frame's rounded bottom corners.
        let bottomLeft = (expectedHeight - 1) * bpr + 2 * 4
        let bottomRight = (expectedHeight - 1) * bpr + (width - 3) * 4
        XCTAssertLessThan(pixels[bottomLeft], 40)
        XCTAssertLessThan(pixels[bottomRight], 40)
    }

    func testSSF002_FixedSidebarAndSparsePageRecoverExactOffsetsAndAvoidSidebarRepetition() throws {
        let width = 800
        let viewportHeight = 500
        let sidebarW = 120
        let stitcher = ScrollStitcher(maxHeight: 4000)

        // Include prime/non-grid deltas (34, 67, 113) that previously fell inside coarse-sweep blind spots.
        let deltas = [34, 67, 113]
        var offset = 0
        XCTAssertEqual(
            stitcher.append(renderBrowserWindowViewport(width: width, viewportHeight: viewportHeight, scrollOffset: 0, topToolbar: 48, leftSidebarWidth: sidebarW)),
            .started
        )
        for delta in deltas {
            offset += delta
            let step = stitcher.append(renderBrowserWindowViewport(width: width, viewportHeight: viewportHeight, scrollOffset: offset, topToolbar: 48, leftSidebarWidth: sidebarW))
            XCTAssertEqual(step, .scrolled(offset: delta), "static left sidebar must not pollute offset matching for dy=\(delta)")
        }

        let expectedHeight = viewportHeight + offset
        XCTAssertEqual(stitcher.currentHeight, expectedHeight)

        // Negative control: unrelated non-scrolling main content with identical static sidebar & toolbar must be rejected.
        let unrelated = renderBrowserWindowViewport(width: width, viewportHeight: viewportHeight, scrollOffset: 0, topToolbar: 48, leftSidebarWidth: sidebarW, contentSeed: 9)
        XCTAssertEqual(stitcher.append(unrelated), .lost, "unrelated main content must not falsely match on static sidebar or sparse backdrop")
        XCTAssertEqual(stitcher.currentHeight, expectedHeight)

        let composed = try XCTUnwrap(stitcher.compose())
        XCTAssertEqual(composed.width, width)
        XCTAssertEqual(composed.height, expectedHeight)

        let stitchedPx = rgbaPixels(of: composed)
        let bpr = width * 4

        // Verify main scrolling content across the stitched seam matches ground truth without doubled/sliced rows.
        let truthViewport = renderBrowserWindowViewport(width: width, viewportHeight: viewportHeight, scrollOffset: offset, topToolbar: 48, leftSidebarWidth: sidebarW)
        let truthPx = rgbaPixels(of: truthViewport)
        for relY in 0..<(viewportHeight - 48 - 30) {
            let stitchedY = 48 + offset + relY
            let truthY = 48 + relY
            for x in stride(from: sidebarW + 60, to: width - 52, by: 16) {
                let si = stitchedY * bpr + x * 4
                let ti = truthY * bpr + x * 4
                XCTAssertEqual(stitchedPx[si], truthPx[ti], "main content mismatch at x=\(x), y=\(stitchedY)")
                XCTAssertEqual(stitchedPx[si + 1], truthPx[ti + 1], "main content mismatch at x=\(x), y=\(stitchedY)")
                XCTAssertEqual(stitchedPx[si + 2], truthPx[ti + 2], "main content mismatch at x=\(x), y=\(stitchedY)")
            }
        }

        // Extended left sidebar rows below Frame 0 must be clean sidebar backdrop (no repeated dark tabs or "+" buttons).
        for y in viewportHeight..<(expectedHeight - 30) {
            for x in stride(from: 16, to: sidebarW - 16, by: 12) {
                let i = y * bpr + x * 4
                XCTAssertGreaterThan(stitchedPx[i], 150, "repeated dark sidebar item leaked at x=\(x), y=\(y)")
                XCTAssertGreaterThan(stitchedPx[i + 1], 190, "expected clean sidebar backdrop at x=\(x), y=\(y)")
                XCTAssertGreaterThan(stitchedPx[i + 2], 210, "expected clean sidebar backdrop at x=\(x), y=\(y)")
            }
        }
    }

    /// Renders a viewport with unique per-row scrolling content except identical non-uniform banner
    /// bands inside `repeatedBannerRanges`, above a sticky footer. When two frames align both
    /// identical banners right above the sticky footer, `maxBottom` transiently exceeds `keep`.
    private func renderViewportWithRepeatedBanners(
        width: Int,
        viewportHeight: Int,
        scrollOffset: Int,
        stickyFooter: Int,
        repeatedBannerRanges: [Range<Int>]
    ) -> CGImage {
        let bytesPerRow = width * 4
        var buf = [UInt8](repeating: 255, count: viewportHeight * bytesPerRow)

        for y in 0..<viewportHeight {
            let base = y * bytesPerRow
            if y >= viewportHeight - stickyFooter {
                for x in 0..<width {
                    let idx = base + x * 4
                    buf[idx] = 42; buf[idx + 1] = 44; buf[idx + 2] = 48; buf[idx + 3] = 255
                }
            } else {
                let contentY = scrollOffset + y
                if let banner = repeatedBannerRanges.first(where: { $0.contains(contentY) }) {
                    // Non-uniform striped dark-teal banner whose rows depend only on offset within the banner,
                    // so two occurrences at the same viewport position match cleanly without looking like a uniform margin.
                    let localY = contentY - banner.lowerBound
                    for x in 0..<width {
                        let idx = base + x * 4
                        let accent = ((x + localY) % 13) < 4
                        buf[idx] = accent ? 22 : 34
                        buf[idx + 1] = accent ? 92 : 52
                        buf[idx + 2] = accent ? 118 : 66
                        buf[idx + 3] = 255
                    }
                } else {
                    let band = contentY / 5
                    let r = UInt8((band * 53 + contentY * 11) % 200 + 30)
                    let g = UInt8((band * 97 + contentY * 17) % 200 + 30)
                    let b = UInt8((band * 149 + contentY * 7) % 200 + 30)
                    for x in 0..<width {
                        let idx = base + x * 4
                        let stripe = ((x + contentY * 3) % 29) < 8 ? UInt8(35) : UInt8(0)
                        buf[idx] = r &+ stripe
                        buf[idx + 1] = g &+ stripe
                        buf[idx + 2] = b
                        buf[idx + 3] = 255
                    }
                }
            }
        }

        let provider = CGDataProvider(data: Data(buf) as CFData)!
        return CGImage(
            width: width, height: viewportHeight,
            bitsPerComponent: 8, bitsPerPixel: 32, bytesPerRow: bytesPerRow,
            space: CGColorSpace(name: CGColorSpace.sRGB)!,
            bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.premultipliedLast.rawValue),
            provider: provider, decode: nil, shouldInterpolate: false, intent: .defaultIntent
        )!
    }

    func testR3H004_GrowingBottomStaticBandAboveStickyFooterNeverDuplicatesOrDropsRows() throws {
        let width = 280
        let viewportHeight = 200
        let footer = 16
        let banners = [244..<264, 294..<314] // Two identical 20px bands separated by 30px of unique content

        func verifyPixelExact(stitcher: ScrollStitcher, expectedMovingHeight: Int) throws {
            let expectedTotal = expectedMovingHeight + footer
            XCTAssertEqual(stitcher.state.stickyFooterRows, footer)
            XCTAssertEqual(stitcher.currentHeight, expectedTotal)
            let composed = try XCTUnwrap(stitcher.compose())
            XCTAssertEqual(composed.height, expectedTotal)
            let stitchedPx = rgbaPixels(of: composed)
            let bpr = width * 4

            // Render a single ground-truth page with zero footer so contentY == y for 0..<expectedMovingHeight.
            let truth = renderViewportWithRepeatedBanners(
                width: width,
                viewportHeight: expectedMovingHeight,
                scrollOffset: 0,
                stickyFooter: 0,
                repeatedBannerRanges: banners
            )
            let truthPx = rgbaPixels(of: truth)
            for y in 0..<expectedMovingHeight {
                for x in stride(from: 20, to: width - 20, by: 24) {
                    let i = y * bpr + x * 4
                    XCTAssertEqual(stitchedPx[i], truthPx[i], "red mismatch at x=\(x), y=\(y)")
                    XCTAssertEqual(stitchedPx[i + 1], truthPx[i + 1], "green mismatch at x=\(x), y=\(y)")
                    XCTAssertEqual(stitchedPx[i + 2], truthPx[i + 2], "blue mismatch at x=\(x), y=\(y)")
                }
            }
            // Footer rows stay intact at the bottom.
            for y in expectedMovingHeight..<expectedTotal {
                let i = y * bpr + (width / 2) * 4
                XCTAssertEqual(stitchedPx[i], 42)
                XCTAssertEqual(stitchedPx[i + 1], 44)
                XCTAssertEqual(stitchedPx[i + 2], 48)
            }
        }

        // 1. Locked sticky footer case: maxBottom grows from 16 to 36 on Frame 3, then returns to 16 on Frame 4.
        let locked = ScrollStitcher(maxHeight: 2000)
        XCTAssertEqual(locked.append(renderViewportWithRepeatedBanners(width: width, viewportHeight: viewportHeight, scrollOffset: 0, stickyFooter: footer, repeatedBannerRanges: banners)), .started)
        XCTAssertEqual(locked.append(renderViewportWithRepeatedBanners(width: width, viewportHeight: viewportHeight, scrollOffset: 40, stickyFooter: footer, repeatedBannerRanges: banners)), .scrolled(offset: 40))
        XCTAssertEqual(locked.append(renderViewportWithRepeatedBanners(width: width, viewportHeight: viewportHeight, scrollOffset: 80, stickyFooter: footer, repeatedBannerRanges: banners)), .scrolled(offset: 40))
        XCTAssertEqual(locked.state.stickyFooterRows, footer)
        // At scrollOffset=80, rows 164..<184 hold contentY=244..<264; at scrollOffset=130, rows 164..<184 hold contentY=294..<314.
        // Both match identically right above the 16px footer, making maxBottom = 36 > keep = 16.
        XCTAssertEqual(locked.append(renderViewportWithRepeatedBanners(width: width, viewportHeight: viewportHeight, scrollOffset: 130, stickyFooter: footer, repeatedBannerRanges: banners)), .scrolled(offset: 50))
        XCTAssertEqual(locked.append(renderViewportWithRepeatedBanners(width: width, viewportHeight: viewportHeight, scrollOffset: 180, stickyFooter: footer, repeatedBannerRanges: banners)), .scrolled(offset: 50))
        try verifyPixelExact(stitcher: locked, expectedMovingHeight: 180 + (viewportHeight - footer))

        // 2. Tentative footer promotion case: maxBottom grows from 16 to 36 on Frame 2 (the promotion frame).
        let promoting = ScrollStitcher(maxHeight: 2000)
        XCTAssertEqual(promoting.append(renderViewportWithRepeatedBanners(width: width, viewportHeight: viewportHeight, scrollOffset: 40, stickyFooter: footer, repeatedBannerRanges: banners)), .started)
        XCTAssertEqual(promoting.append(renderViewportWithRepeatedBanners(width: width, viewportHeight: viewportHeight, scrollOffset: 80, stickyFooter: footer, repeatedBannerRanges: banners)), .scrolled(offset: 40))
        XCTAssertEqual(promoting.state.stickyFooterRows, 0, "still tentative after 1 scrolled frame")
        XCTAssertEqual(promoting.append(renderViewportWithRepeatedBanners(width: width, viewportHeight: viewportHeight, scrollOffset: 130, stickyFooter: footer, repeatedBannerRanges: banners)), .scrolled(offset: 50))
        XCTAssertEqual(promoting.append(renderViewportWithRepeatedBanners(width: width, viewportHeight: viewportHeight, scrollOffset: 180, stickyFooter: footer, repeatedBannerRanges: banners)), .scrolled(offset: 50))

        // Compare against ground truth starting from scrollOffset=40.
        let expectedMovingH = (180 - 40) + (viewportHeight - footer)
        let expectedTotal = expectedMovingH + footer
        XCTAssertEqual(promoting.state.stickyFooterRows, footer)
        XCTAssertEqual(promoting.currentHeight, expectedTotal)
        let composed = try XCTUnwrap(promoting.compose())
        XCTAssertEqual(composed.height, expectedTotal)
        let stitchedPx = rgbaPixels(of: composed)
        let truth = renderViewportWithRepeatedBanners(
            width: width,
            viewportHeight: expectedMovingH,
            scrollOffset: 40,
            stickyFooter: 0,
            repeatedBannerRanges: banners
        )
        let truthPx = rgbaPixels(of: truth)
        let bpr = width * 4
        for y in 0..<expectedMovingH {
            for x in stride(from: 20, to: width - 20, by: 24) {
                let i = y * bpr + x * 4
                XCTAssertEqual(stitchedPx[i], truthPx[i], "promotion red mismatch at x=\(x), y=\(y)")
                XCTAssertEqual(stitchedPx[i + 1], truthPx[i + 1], "promotion green mismatch at x=\(x), y=\(y)")
                XCTAssertEqual(stitchedPx[i + 2], truthPx[i + 2], "promotion blue mismatch at x=\(x), y=\(y)")
            }
        }
    }
}
