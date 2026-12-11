import AppKit
import GtmuxScreenshot
import XCTest
@testable import GtmuxBar

final class ScreenshotAgentSourceTests: XCTestCase {
    @MainActor func testASC003SourcesExpireAndNeverWidenChangedOwnershipOrRegion() throws {
        let s = ScreenshotAgentSources(); var clock = 100.0; s.uptime = { clock }
        let birth = Date(timeIntervalSince1970: 100)
        let bounds = CGRect(x: -1200, y: -50, width: 800, height: 600)
        let result = s.insert(kind: "window", id: 99, pid: 55, birth: birth, bounds: bounds, scale: 2, title: "synthetic")
        let ref = try XCTUnwrap(result["source_ref"] as? String); let source = try s.resolve(ref)
        XCTAssertTrue(ScreenshotAgentSources.matches(source, owner: 55, birth: birth, bounds: bounds))
        XCTAssertFalse(ScreenshotAgentSources.matches(source, owner: 56, birth: birth, bounds: bounds))
        XCTAssertFalse(ScreenshotAgentSources.matches(source, owner: 55, birth: birth.addingTimeInterval(1), bounds: bounds))
        XCTAssertFalse(ScreenshotAgentSources.matches(source, owner: 55, birth: birth, bounds: bounds.offsetBy(dx: 1, dy: 0)))
        XCTAssertEqual(try ScreenshotAgentSources.region([0, 0, 20, 30], in: bounds.size), CGRect(x: 0, y: 0, width: 20, height: 30))
        XCTAssertThrowsError(try ScreenshotAgentSources.region([-1, 0, 20, 30], in: bounds.size))
        XCTAssertThrowsError(try ScreenshotAgentSources.region([799, 0, 20, 30], in: bounds.size))
        XCTAssertThrowsError(try ScreenshotAgentSources.region([Double.nan, 0, 20, 30], in: bounds.size))
        let c = ScreenshotCapture.configuration(pointSize: bounds.size, scale: 2, window: true)
        XCTAssertEqual(c.width, 1600); XCTAssertEqual(c.height, 1200); XCTAssertTrue(c.ignoreShadowsSingleWindow)
        clock = 130; XCTAssertThrowsError(try s.resolve(ref))
    }
    @MainActor func testASC003MissingPermissionDoesNotPromptOrListOtherApps() async {
        let sources = ScreenshotAgentSources(); sources.recordingAllowed = { false }
        do { _ = try await sources.inventory(app: "synthetic.app", displays: false); XCTFail("permission fabricated") }
        catch { XCTAssertEqual((error as? ScreenshotAgentFailure)?.code, "screen-recording-unavailable") }
    }

    @MainActor func testSMU004_ScrollRefusesWithoutAccessibilityAndRevalidatesSource() async throws {
        let sources = ScreenshotAgentSources()
        sources.recordingAllowed = { true }
        sources.accessibilityAllowed = { false }
        let bounds = CGRect(x: 0, y: 0, width: 400, height: 300)
        let birth = Date(timeIntervalSince1970: 200)
        sources.displaySnapshot = { [ScreenshotAgentSources.DisplayMapping(id: 1, bounds: CGRect(x: 0, y: 0, width: 1440, height: 900), scale: 2)] }
        sources.windowObservation = { _ in ScreenshotAgentSources.WindowObservation(owner: 77, birth: birth, bounds: bounds) }
        let inserted = sources.insert(kind: "window", id: 55, pid: 77, birth: birth, bounds: bounds, scale: 2, title: "Docs")
        let ref = try XCTUnwrap(inserted["source_ref"] as? String)
        let ctx = ScreenshotAgentCancellation(end: ProcessInfo.processInfo.systemUptime + 5)
        defer { ctx.finish() }

        do {
            _ = try await sources.scroll(reference: ref, rect: nil, maxHeight: 8000, context: ctx)
            XCTFail("Expected accessibility-required refusal")
        } catch {
            XCTAssertEqual((error as? ScreenshotAgentFailure)?.code, "accessibility-required")
        }

        // With Accessibility granted, mock scrollProvider returns stitched scroll result cleanly.
        sources.accessibilityAllowed = { true }
        sources.scrollProvider = { _, _, _, _ in
            let c = CGContext(data: nil, width: 800, height: 1200, bitsPerComponent: 8, bytesPerRow: 0,
                              space: CGColorSpace(name: CGColorSpace.sRGB)!, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
            return (c.makeImage()!, CGSize(width: 400, height: 600))
        }
        let (img, size, _, scale, kind) = try await sources.scroll(reference: ref, rect: nil, maxHeight: 8000, context: ctx)
        XCTAssertEqual(img.height, 1200)
        XCTAssertEqual(size, CGSize(width: 400, height: 600))
        XCTAssertEqual(scale, 2)
        XCTAssertEqual(kind, "scroll")
    }

    @MainActor func testR3H003_HeadlessScrollCancelsEngineOnPostLoopContextFailureAndMidLoopErrors() async throws {
        let sources = ScreenshotAgentSources()
        let bounds = CGRect(x: 0, y: 0, width: 400, height: 300)
        let birth = Date(timeIntervalSince1970: 200)
        var currentBounds = bounds
        sources.displaySnapshot = { [ScreenshotAgentSources.DisplayMapping(id: 1, bounds: CGRect(x: 0, y: 0, width: 1440, height: 900), scale: 2)] }
        sources.windowObservation = { _ in ScreenshotAgentSources.WindowObservation(owner: 77, birth: birth, bounds: currentBounds) }
        let inserted = sources.insert(kind: "window", id: 55, pid: 77, birth: birth, bounds: bounds, scale: 2, title: "Docs")
        let ref = try XCTUnwrap(inserted["source_ref"] as? String)
        let source = try sources.resolve(ref)

        // 1. Post-loop context.check() failure (e.g. caller disconnected right as loop exits) must cancel engine.
        let ctxPostLoop = ScreenshotAgentCancellation(end: ProcessInfo.processInfo.systemUptime + 5)
        defer { ctxPostLoop.finish() }
        var cancelCalls1 = 0
        var composeCalls1 = 0
        let scroller1 = AutoScroller(areaQuartz: bounds, accessibilityCheck: { true }, postWheel: { _, _ in true })
        do {
            _ = try await sources.driveHeadlessScroll(
                source: source,
                clampedSourceRect: CGRect(x: 0, y: 0, width: 400, height: 300),
                scroller: scroller1,
                context: ctxPostLoop,
                startEngine: { _, onStopped in
                    // Mark capture done and cancel context immediately so loop exits and post-loop context.check() throws.
                    onStopped(nil)
                    ctxPostLoop.cancel()
                },
                stopAndCompose: {
                    composeCalls1 += 1
                    return nil
                },
                cancelEngine: {
                    cancelCalls1 += 1
                }
            )
            XCTFail("Expected cancellation error after scroll loop")
        } catch {
            XCTAssertEqual((error as? ScreenshotAgentFailure)?.code, "request-cancelled")
        }
        XCTAssertEqual(cancelCalls1, 1, "engine.cancel() must be called when post-loop context.check() throws")
        XCTAssertEqual(composeCalls1, 0)
        XCTAssertFalse(scroller1.isRunning)

        // 2. Source movement mid-loop must stop scroller and cancel engine.
        let ctxMoved = ScreenshotAgentCancellation(end: ProcessInfo.processInfo.systemUptime + 5)
        defer { ctxMoved.finish() }
        var cancelCalls2 = 0
        currentBounds = bounds.offsetBy(dx: 20, dy: 0)
        let scroller2 = AutoScroller(areaQuartz: bounds, accessibilityCheck: { true }, postWheel: { _, _ in true })
        do {
            _ = try await sources.driveHeadlessScroll(
                source: source,
                clampedSourceRect: CGRect(x: 0, y: 0, width: 400, height: 300),
                scroller: scroller2,
                context: ctxMoved,
                startEngine: { _, _ in },
                stopAndCompose: { nil },
                cancelEngine: { cancelCalls2 += 1 }
            )
            XCTFail("Expected source-changed error")
        } catch {
            XCTAssertEqual((error as? ScreenshotAgentFailure)?.code, "source-changed")
        }
        XCTAssertEqual(cancelCalls2, 1)
        XCTAssertFalse(scroller2.isRunning)

        // 3. Expired deadline mid-loop must cancel engine cleanly before throwing deadline-exceeded.
        currentBounds = bounds
        let ctxExpired = ScreenshotAgentCancellation(end: ProcessInfo.processInfo.systemUptime - 1)
        defer { ctxExpired.finish() }
        var cancelCalls3 = 0
        let scroller3 = AutoScroller(areaQuartz: bounds, accessibilityCheck: { true }, postWheel: { _, _ in true })
        do {
            _ = try await sources.driveHeadlessScroll(
                source: source,
                clampedSourceRect: CGRect(x: 0, y: 0, width: 400, height: 300),
                scroller: scroller3,
                context: ctxExpired,
                startEngine: { _, _ in },
                stopAndCompose: { nil },
                cancelEngine: { cancelCalls3 += 1 }
            )
            XCTFail("Expected deadline-exceeded error")
        } catch {
            XCTAssertEqual((error as? ScreenshotAgentFailure)?.code, "deadline-exceeded")
        }
        XCTAssertEqual(cancelCalls3, 1)
        XCTAssertFalse(scroller3.isRunning)

        // 4. scroller.start() refusal must cancel engine before throwing accessibility-required.
        let ctxDenied = ScreenshotAgentCancellation(end: ProcessInfo.processInfo.systemUptime + 5)
        defer { ctxDenied.finish() }
        var cancelCalls4 = 0
        let scroller4 = AutoScroller(areaQuartz: bounds, accessibilityCheck: { false }, postWheel: { _, _ in true })
        do {
            _ = try await sources.driveHeadlessScroll(
                source: source,
                clampedSourceRect: CGRect(x: 0, y: 0, width: 400, height: 300),
                scroller: scroller4,
                context: ctxDenied,
                startEngine: { _, _ in },
                stopAndCompose: { nil },
                cancelEngine: { cancelCalls4 += 1 }
            )
            XCTFail("Expected accessibility-required error")
        } catch {
            XCTAssertEqual((error as? ScreenshotAgentFailure)?.code, "accessibility-required")
        }
        XCTAssertEqual(cancelCalls4, 1)
    }

    @MainActor func testR3H004_ClampedScrollROIKeepsLocalGlobalAndSourceRectConsistent() async throws {
        let displayBounds = CGRect(x: 1440, y: 0, width: 1920, height: 1080)
        // Window overhangs 100pt off the left edge and 120pt off the bottom edge of the secondary display.
        let sourceBounds = CGRect(x: 1340, y: 100, width: 600, height: 1100)
        let clamped = try ScreenshotAgentSources.clampedScrollROI(
            globalROI: sourceBounds,
            displayBounds: displayBounds,
            sourceBounds: sourceBounds
        )
        XCTAssertEqual(clamped.localRect, CGRect(x: 0, y: 100, width: 500, height: 980))
        XCTAssertEqual(clamped.globalRect, CGRect(x: 1440, y: 100, width: 500, height: 980))
        XCTAssertTrue(displayBounds.contains(clamped.globalRect), "AutoScroller global rect must stay inside target display")
        XCTAssertEqual(clamped.sourceRect, CGRect(x: 100, y: 0, width: 500, height: 980))

        // Verify driveHeadlessScroll returns clamped.sourceRect as the reported source_rect_pt.
        let sources = ScreenshotAgentSources()
        let birth = Date(timeIntervalSince1970: 300)
        sources.displaySnapshot = { [ScreenshotAgentSources.DisplayMapping(id: 2, bounds: displayBounds, scale: 2)] }
        sources.windowObservation = { _ in ScreenshotAgentSources.WindowObservation(owner: 88, birth: birth, bounds: sourceBounds) }
        let inserted = sources.insert(kind: "window", id: 66, pid: 88, birth: birth, bounds: sourceBounds, scale: 2, title: "Overhang")
        let ref = try XCTUnwrap(inserted["source_ref"] as? String)
        let source = try sources.resolve(ref)
        let ctx = ScreenshotAgentCancellation(end: ProcessInfo.processInfo.systemUptime + 5)
        defer { ctx.finish() }

        let scroller = AutoScroller(areaQuartz: clamped.globalRect, accessibilityCheck: { true }, postWheel: { _, _ in true })
        var cancelCalls = 0
        let (_, size, outRect, scale, kind) = try await sources.driveHeadlessScroll(
            source: source,
            clampedSourceRect: clamped.sourceRect,
            scroller: scroller,
            context: ctx,
            startEngine: { _, onStopped in onStopped(nil) },
            stopAndCompose: {
                let c = CGContext(data: nil, width: 1000, height: 1960, bitsPerComponent: 8, bytesPerRow: 0,
                                  space: CGColorSpace(name: CGColorSpace.sRGB)!, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
                return (c.makeImage()!, CGSize(width: 500, height: 980))
            },
            cancelEngine: { cancelCalls += 1 }
        )
        XCTAssertEqual(cancelCalls, 0)
        XCTAssertEqual(size, CGSize(width: 500, height: 980))
        XCTAssertEqual(outRect, clamped.sourceRect, "output source_rect_pt must reflect the clamped capture region")
        XCTAssertEqual(scale, 2)
        XCTAssertEqual(kind, "scroll")
    }
}
