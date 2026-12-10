import CoreGraphics
import Foundation
import XCTest
@testable import GtmuxScreenshot

final class SelectionAndCacheTests: XCTestCase {
    func testSMU001_AutoDragThresholdSpacePanAndArrowNudge() {
        // Below drag threshold counts as a click (window capture in Auto mode).
        XCTAssertFalse(SelectionGeometry.isDrag(from: CGPoint(x: 100, y: 100), to: CGPoint(x: 103, y: 102)))
        XCTAssertTrue(SelectionGeometry.isDrag(from: CGPoint(x: 100, y: 100), to: CGPoint(x: 106, y: 100)))

        // Space-pan translates rect while preserving size and clamping within display bounds.
        let bounds = CGRect(x: 0, y: 0, width: 1000, height: 800)
        let start = CGRect(x: 100, y: 100, width: 200, height: 150)
        let panned = SelectionGeometry.translated(start, by: CGVector(dx: 50, dy: -20), within: bounds)
        XCTAssertEqual(panned, CGRect(x: 150, y: 80, width: 200, height: 150))

        let clamped = SelectionGeometry.translated(start, by: CGVector(dx: 900, dy: -500), within: bounds)
        XCTAssertEqual(clamped, CGRect(x: 800, y: 0, width: 200, height: 150))

        // Arrow nudge clamps to display bounds.
        let nudged = SelectionGeometry.nudgedPoint(CGPoint(x: 1, y: 799), dx: -10, dy: 10, within: bounds)
        XCTAssertEqual(nudged, CGPoint(x: 0, y: 800))
    }

    func testSMU001_OverlappingWindowsTabCycleAndSelfTimer() {
        let list = [
            WindowInfo(id: 1, bounds: CGRect(x: 0, y: 0, width: 500, height: 500), layer: 0, pid: 100, title: "Front"),
            WindowInfo(id: 2, bounds: CGRect(x: 0, y: 0, width: 600, height: 600), layer: 0, pid: 200, title: "Back"),
            WindowInfo(id: 3, bounds: CGRect(x: 0, y: 0, width: 600, height: 600), layer: 0, pid: 999, title: "Own"),
        ]
        let hits = SelectionGeometry.windows(at: CGPoint(x: 100, y: 100), in: list, excludingPID: 999)
        XCTAssertEqual(hits.map(\.id), [1, 2])

        var timer = SelfTimerState()
        XCTAssertEqual(timer.cyclePreset(), 3)
        XCTAssertEqual(timer.cyclePreset(), 5)
        XCTAssertEqual(timer.cyclePreset(), 0)
        XCTAssertEqual(timer.cyclePreset(), 3)
        XCTAssertTrue(timer.beginCountdown())
        XCTAssertEqual(timer.remainingSeconds, 3)
        XCTAssertFalse(timer.tick())
        XCTAssertFalse(timer.tick())
        XCTAssertTrue(timer.tick())
        XCTAssertFalse(timer.isCountingDown)

        // RememberedArea invalidates when display geometry changes.
        let saved = RememberedArea(rect: CGRect(x: 50, y: 60, width: 300, height: 200),
                                   displayID: 42, displayBounds: CGRect(x: 0, y: 0, width: 1440, height: 900))
        XCTAssertEqual(saved.resolved(for: 42, bounds: CGRect(x: 0, y: 0, width: 1440, height: 900)),
                       CGRect(x: 50, y: 60, width: 300, height: 200))
        XCTAssertNil(saved.resolved(for: 42, bounds: CGRect(x: 0, y: 0, width: 1728, height: 1117)))
        XCTAssertNil(saved.resolved(for: 99, bounds: CGRect(x: 0, y: 0, width: 1440, height: 900)))
    }

    func testSOF002_WindowHitTestingKeepsOwnOrdinaryWindowsWhileExcludingOverlayIDs() {
        let ownPID: pid_t = 4242
        let list = [
            WindowInfo(id: 900, bounds: CGRect(x: 0, y: 0, width: 1728, height: 1117), layer: 1000, pid: ownPID, title: "Overlay"),
            WindowInfo(id: 901, bounds: CGRect(x: 0, y: 33, width: 1728, height: 1007), layer: 0, pid: ownPID, title: "gtmux HQ"),
            WindowInfo(id: 902, bounds: CGRect(x: 0, y: 33, width: 1728, height: 1007), layer: 0, pid: 100, title: "Behind App"),
        ]
        let hits = SelectionGeometry.windows(at: CGPoint(x: 500, y: 400), in: list, excludingPID: nil, excludingWindowIDs: [900])
        XCTAssertEqual(hits.map(\.id), [901, 902], "own ordinary window stays frontmost when only overlay IDs are excluded")

        let excludedHQ = SelectionGeometry.windows(at: CGPoint(x: 500, y: 400), in: list, excludingPID: nil, excludingWindowIDs: [900, 901])
        XCTAssertEqual(excludedHQ.map(\.id), [902], "explicitly excluded window IDs are skipped")
    }

    func testSOF003_NotchTopSafeInsetHudAndReadoutClearance() {
        // Real MacBook Pro 16" notch display geometry (1728x1117, safeAreaTop=32, menu bar=33).
        let screen = CGRect(x: 0, y: 0, width: 1728, height: 1117)
        let visibleWithMenuBar = CGRect(x: 0, y: 77, width: 1728, height: 1007)
        let visibleAutoHideMenu = CGRect(x: 0, y: 0, width: 1728, height: 1117)

        let insetStd = SelectionGeometry.topSafeInset(screenFrame: screen, visibleFrame: visibleWithMenuBar, safeAreaTop: 32)
        XCTAssertEqual(insetStd, 33, accuracy: 0.01)
        let insetAutoHide = SelectionGeometry.topSafeInset(screenFrame: screen, visibleFrame: visibleAutoHideMenu, safeAreaTop: 32)
        XCTAssertEqual(insetAutoHide, 32, accuracy: 0.01)

        // safeVisibleFrame must keep top edge below camera housing even when menu bar auto-hides.
        let safeAutoHide = SelectionGeometry.safeVisibleFrame(screenFrame: screen, visibleFrame: visibleAutoHideMenu, safeAreaTop: 32)
        XCTAssertEqual(safeAutoHide.maxY, 1085, accuracy: 0.01)
        let safeStd = SelectionGeometry.safeVisibleFrame(screenFrame: screen, visibleFrame: visibleWithMenuBar, safeAreaTop: 32)
        XCTAssertEqual(safeStd.maxY, 1084, accuracy: 0.01)

        // Top HUD sits strictly below camera notch (y >= 33 + 14 = 47).
        let hud = SelectionGeometry.topHudFrame(contentWidth: 320, pillHeight: 28, bounds: screen.size, topSafeInset: insetStd)
        XCTAssertGreaterThanOrEqual(hud.minY, 47, "top HUD must clear the MacBook camera notch and menu bar")
        XCTAssertEqual(hud.midX, screen.width / 2, accuracy: 1.0)

        // Readout near the top center avoids both the notch and the top HUD capsule.
        let readoutNearHud = SelectionGeometry.readoutFrame(
            pointer: CGPoint(x: 860, y: 40),
            loupeFrame: nil,
            size: CGSize(width: 150, height: 22),
            bounds: screen.size,
            topSafeInset: insetStd,
            avoidingTopHud: hud
        )
        XCTAssertGreaterThanOrEqual(readoutNearHud.minY, hud.maxY, "readout must not overlap the top mode HUD")
        XCTAssertFalse(readoutNearHud.intersects(hud))

        // Readout near bottom-right corner flips inside display bounds without clipping.
        let readoutCorner = SelectionGeometry.readoutFrame(
            pointer: CGPoint(x: 1720, y: 1110),
            loupeFrame: nil,
            size: CGSize(width: 160, height: 22),
            bounds: screen.size,
            topSafeInset: insetStd,
            avoidingTopHud: hud
        )
        XCTAssertLessThanOrEqual(readoutCorner.maxX, screen.width - 8)
        XCTAssertLessThanOrEqual(readoutCorner.maxY, screen.height - 8)
    }

    func testSOF004_SampleColorReadsExactSRGBHexAcrossQuadrantsAndRejectsOutOfBounds() throws {
        // 400x200 image at 2x (200x100pt): red top-left, blue top-right, green bottom-left, yellow bottom-right.
        let ctx = try XCTUnwrap(CGContext(
            data: nil, width: 400, height: 200, bitsPerComponent: 8, bytesPerRow: 0,
            space: CGColorSpace(name: CGColorSpace.sRGB)!,
            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
        ))
        ctx.setFillColor(CGColor(srgbRed: 1, green: 0, blue: 0, alpha: 1)); ctx.fill(CGRect(x: 0, y: 100, width: 200, height: 100))
        ctx.setFillColor(CGColor(srgbRed: 0, green: 0, blue: 1, alpha: 1)); ctx.fill(CGRect(x: 200, y: 100, width: 200, height: 100))
        ctx.setFillColor(CGColor(srgbRed: 0, green: 1, blue: 0, alpha: 1)); ctx.fill(CGRect(x: 0, y: 0, width: 200, height: 100))
        ctx.setFillColor(CGColor(srgbRed: 1, green: 1, blue: 0, alpha: 1)); ctx.fill(CGRect(x: 200, y: 0, width: 200, height: 100))
        let img = try XCTUnwrap(ctx.makeImage())

        XCTAssertEqual(SelectionGeometry.sampleColor(in: img, at: CGPoint(x: 20, y: 20), scale: 2)?.hex, "#FF0000")
        XCTAssertEqual(SelectionGeometry.sampleColor(in: img, at: CGPoint(x: 150, y: 20), scale: 2)?.hex, "#0000FF")
        XCTAssertEqual(SelectionGeometry.sampleColor(in: img, at: CGPoint(x: 20, y: 75), scale: 2)?.hex, "#00FF00")
        let yellow = SelectionGeometry.sampleColor(in: img, at: CGPoint(x: 150, y: 75), scale: 2)
        XCTAssertEqual(yellow?.hex, "#FFFF00")
        XCTAssertEqual(yellow?.isLight, true)
        XCTAssertNil(SelectionGeometry.sampleColor(in: img, at: CGPoint(x: -1, y: 10), scale: 2))
        XCTAssertNil(SelectionGeometry.sampleColor(in: img, at: CGPoint(x: 205, y: 10), scale: 2))
    }
}
