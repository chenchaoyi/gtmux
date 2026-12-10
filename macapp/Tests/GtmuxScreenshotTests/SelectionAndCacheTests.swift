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
}
