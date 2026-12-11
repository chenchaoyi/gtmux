import AppKit
import XCTest
@testable import GtmuxBar

final class ScreenshotSelectorTests: XCTestCase {

    // MARK: geometry

    func testADragIsARectangleOnItsDisplay() {
        let bounds = CGRect(x: 0, y: 0, width: 1440, height: 900)
        XCTAssertEqual(SelectionGeometry.rect(from: CGPoint(x: 300, y: 200), to: CGPoint(x: 100, y: 50), in: bounds),
                       CGRect(x: 100, y: 50, width: 200, height: 150), "any direction")
        XCTAssertEqual(SelectionGeometry.rect(from: CGPoint(x: 1400, y: 880), to: CGPoint(x: 1600, y: 1000), in: bounds),
                       CGRect(x: 1400, y: 880, width: 40, height: 20), "a drag off the edge stops at it")
    }

    /// On Retina a point is two pixels; each edge lands on the nearest pixel.
    func testSelectionEdgesLandOnPixels() {
        let r = SelectionGeometry.pixelRect(CGRect(x: 10.3, y: 20.7, width: 50.4, height: 30.1), scale: 2, imageWidth: 4000, imageHeight: 3000)
        XCTAssertEqual(r, CGRect(x: 21, y: 41, width: 100, height: 61))
        XCTAssertEqual(SelectionGeometry.pixelRect(CGRect(x: 1990, y: 0, width: 100, height: 10), scale: 2, imageWidth: 4000, imageHeight: 3000).maxX,
                       4000, "never past the image")
    }

    /// The loupe is centred on the pixel under the hot spot, even at the image's edge.
    func testLoupeIsCentredOnThePointersPixel() {
        let s = SelectionGeometry.loupeSample(at: CGPoint(x: 10.3, y: 20.7), scale: 2, cells: 15)
        XCTAssertEqual(s, CGRect(x: 20 - 7, y: 41 - 7, width: 15, height: 15))
        let corner = SelectionGeometry.loupeSample(at: .zero, scale: 1, cells: 15)
        XCTAssertEqual(corner.midX, 0.5, accuracy: 0.001, "past the edge rather than shifted: the centre cell is still the pointer's")
    }

    func testLoupeStaysOnScreen() {
        let size = CGSize(width: 135, height: 135), screen = CGSize(width: 1440, height: 900)
        let mid = SelectionGeometry.loupeFrame(pointer: CGPoint(x: 400, y: 300), size: size, in: screen)
        XCTAssertGreaterThan(mid.minX, 400); XCTAssertGreaterThan(mid.minY, 300)
        let corner = SelectionGeometry.loupeFrame(pointer: CGPoint(x: 1430, y: 890), size: size, in: screen)
        XCTAssertLessThan(corner.maxX, 1430, "flipped left of the pointer")
        XCTAssertLessThan(corner.maxY, 890, "flipped above it")
        XCTAssertTrue(CGRect(origin: .zero, size: screen).contains(corner))
    }

    func testGlobalRectanglesBecomeLocal() {
        // A second display to the right of a 1440-wide main one.
        let local = SelectionGeometry.local(CGRect(x: 1500, y: 100, width: 300, height: 200),
                                            displayBounds: CGRect(x: 1440, y: 0, width: 1920, height: 1080))
        XCTAssertEqual(local, CGRect(x: 60, y: 100, width: 300, height: 200))
    }

    /// Space picks the frontmost ordinary window under the pointer — not a menu, not a
    /// sliver, never gtmux's own overlay.
    func testWindowModePicksTheFrontmostOrdinaryWindow() {
        let me: pid_t = 42
        let list = [
            WindowInfo(id: 1, bounds: CGRect(x: 0, y: 0, width: 2000, height: 1200), layer: 1000, pid: me),  // our overlay
            WindowInfo(id: 2, bounds: CGRect(x: 0, y: 0, width: 1440, height: 25), layer: 24, pid: 7),        // menu bar
            WindowInfo(id: 3, bounds: CGRect(x: 90, y: 90, width: 20, height: 20), layer: 0, pid: 8),          // a sliver
            WindowInfo(id: 4, bounds: CGRect(x: 50, y: 50, width: 600, height: 400), layer: 0, pid: 9),        // front
            WindowInfo(id: 5, bounds: CGRect(x: 0, y: 0, width: 1000, height: 800), layer: 0, pid: 10),        // behind
        ]
        XCTAssertEqual(SelectionGeometry.window(at: CGPoint(x: 100, y: 100), in: list, excludingPID: me)?.id, 4)
        XCTAssertEqual(SelectionGeometry.window(at: CGPoint(x: 900, y: 700), in: list, excludingPID: me)?.id, 5)
        XCTAssertNil(SelectionGeometry.window(at: CGPoint(x: 1300, y: 1100), in: list, excludingPID: me))
    }

    /// Four quadrants of four colours: a crop at 2× takes the right pixels and keeps the DPI.
    func testCropIsTheSelectionAtFullResolution() throws {
        let img = quadrants(width: 400, height: 200)
        let cut = try XCTUnwrap(SelectionGeometry.crop(img, rect: CGRect(x: 100, y: 0, width: 100, height: 50), scale: 2))
        XCTAssertEqual([cut.width, cut.height], [200, 100])
        XCTAssertEqual(color(cut, 10, 10), "B", "the top-right quadrant (top-left origin)")
        XCTAssertNil(SelectionGeometry.crop(img, rect: CGRect(x: 10, y: 10, width: 0.1, height: 0.1), scale: 2))
        let png = try XCTUnwrap(AnnotationRenderer.pngData(cut, pointSize: CGSize(width: 100, height: 50)))
        XCTAssertEqual(NSBitmapImageRep(data: png)?.size, CGSize(width: 100, height: 50), "reopens at its point size")
    }

    // MARK: the overlay, driven by real events

    private final class Recorder: SelectionViewDelegate {
        var selected: CGRect?
        var window: WindowInfo?
        var scrollArea: CGRect?
        var scrollWindow: WindowInfo?
        var captureModes: [CaptureOverlayMode] = []
        var timerCycles = 0
        var cancelled = 0
        var modes: [Bool] = []
        func pointerEntered(_ view: SelectionView) {}
        func mode(_ windowMode: Bool) { modes.append(windowMode) }
        func cancel() { cancelled += 1 }
        func select(_ rect: CGRect, on display: FrozenDisplay) { selected = rect }
        func select(window info: WindowInfo, scale: CGFloat) { window = info }
        func setCaptureMode(_ mode: CaptureOverlayMode) { captureModes.append(mode) }
        func cycleSelfTimer() { timerCycles += 1 }
        func selectScrollArea(_ rect: CGRect, on display: FrozenDisplay) { scrollArea = rect }
        func selectScrollWindow(_ info: WindowInfo, on display: FrozenDisplay) { scrollWindow = info }
    }

    private func overlay(windows: [WindowInfo] = []) throws -> (SelectionView, NSWindow, Recorder) {
        guard let screen = NSScreen.screens.first else { throw XCTSkip("no display") }
        let size = CGSize(width: 800, height: 500)
        let display = FrozenDisplay(screen: screen, displayID: 1, bounds: CGRect(origin: .zero, size: size), scale: 2,
                                    image: quadrants(width: 1600, height: 1000))
        let rec = Recorder()
        let view = SelectionView(display: display, windows: windows, delegate: rec)
        view.frame = NSRect(origin: .zero, size: size)
        let w = NSWindow(contentRect: view.frame, styleMask: .borderless, backing: .buffered, defer: true)
        w.contentView = view
        return (view, w, rec)
    }

    /// A mouse event at a top-left point in the view.
    private func mouse(_ type: NSEvent.EventType, _ p: CGPoint, in w: NSWindow) -> NSEvent {
        NSEvent.mouseEvent(with: type, location: NSPoint(x: p.x, y: w.frame.height - p.y), modifierFlags: [], timestamp: 0,
                           windowNumber: w.windowNumber, context: nil, eventNumber: 0, clickCount: 1, pressure: 1)!
    }

    private func key(_ code: UInt16, _ chars: String, in w: NSWindow) -> NSEvent {
        NSEvent.keyEvent(with: .keyDown, location: .zero, modifierFlags: [], timestamp: 0, windowNumber: w.windowNumber,
                         context: nil, characters: chars, charactersIgnoringModifiers: chars, isARepeat: false, keyCode: code)!
    }

    func testDraggingSelectsAndTheLoupeFollows() throws {
        let (v, w, rec) = try overlay()
        v.mouseMoved(with: mouse(.mouseMoved, CGPoint(x: 120, y: 80), in: w))
        XCTAssertTrue(v.loupeShowsPixels, "the loupe shows the pixels under the pointer")
        XCTAssertEqual(v.readoutText, "120, 80", "and where the pointer is")
        v.mouseDown(with: mouse(.leftMouseDown, CGPoint(x: 120, y: 80), in: w))
        v.mouseDragged(with: mouse(.leftMouseDragged, CGPoint(x: 420, y: 230), in: w))
        XCTAssertEqual(v.readoutText, "300 × 150", "while dragging it says the size")
        v.mouseUp(with: mouse(.leftMouseUp, CGPoint(x: 420, y: 230), in: w))
        XCTAssertEqual(rec.selected, CGRect(x: 120, y: 80, width: 300, height: 150))
    }

    func testAClickSelectsNothingAndEscCancels() throws {
        let (v, w, rec) = try overlay()
        v.mouseDown(with: mouse(.leftMouseDown, CGPoint(x: 50, y: 50), in: w))
        v.mouseUp(with: mouse(.leftMouseUp, CGPoint(x: 51, y: 51), in: w))
        XCTAssertNil(rec.selected, "a click is not a selection: still selecting")
        XCTAssertEqual(rec.cancelled, 0)
        v.keyDown(with: key(53, "\u{1b}", in: w))
        XCTAssertEqual(rec.cancelled, 1)
    }

    func testSpacePicksAWholeWindow() throws {
        let target = WindowInfo(id: 9, bounds: CGRect(x: 100, y: 100, width: 400, height: 300), layer: 0, pid: 1)
        let (v, w, rec) = try overlay(windows: [target])
        v.keyDown(with: key(49, " ", in: w))
        XCTAssertEqual(rec.modes, [true], "Space switches to window mode")
        v.windowMode = true // what the session does for every display
        v.mouseMoved(with: mouse(.mouseMoved, CGPoint(x: 200, y: 200), in: w))
        XCTAssertEqual(v.hoveredWindow, target)
        XCTAssertEqual(v.readoutText, "400 × 300")
        v.mouseDown(with: mouse(.leftMouseDown, CGPoint(x: 200, y: 200), in: w))
        v.mouseUp(with: mouse(.leftMouseUp, CGPoint(x: 200, y: 200), in: w))
        XCTAssertEqual(rec.window, target)
        XCTAssertNil(rec.selected)
    }

    func testTheCrosshairIsTheBrandsCyan() {
        XCTAssertEqual(ScreenshotSelector.brand, Theme.Status.workingNS, "the lit pane of the brand mark (DESIGN §12)")
    }

    func testSMU003_AutoClickCapturesWindowDragCapturesAreaSpacePanTabAndScroll() throws {
        let front = WindowInfo(id: 11, bounds: CGRect(x: 80, y: 60, width: 320, height: 220), layer: 0, pid: 101, title: "Front")
        let back = WindowInfo(id: 12, bounds: CGRect(x: 50, y: 40, width: 500, height: 350), layer: 0, pid: 102, title: "Back")
        let (v, w, rec) = try overlay(windows: [front, back])

        // Auto mode naturally highlights the frontmost window and captures it on click without pressing Space.
        v.mouseMoved(with: mouse(.mouseMoved, CGPoint(x: 150, y: 120), in: w))
        XCTAssertEqual(v.hoveredWindow, front)
        // Tab cycles overlapping windows under the pointer.
        v.keyDown(with: key(48, "\t", in: w))
        XCTAssertEqual(v.hoveredWindow, back)
        v.mouseDown(with: mouse(.leftMouseDown, CGPoint(x: 150, y: 120), in: w))
        v.mouseUp(with: mouse(.leftMouseUp, CGPoint(x: 151, y: 121), in: w))
        XCTAssertEqual(rec.window, back)
        XCTAssertNil(rec.selected)

        // Dragging >= 6pt transitions seamlessly into area mode; holding Space pans the rect.
        rec.window = nil
        v.mouseDown(with: mouse(.leftMouseDown, CGPoint(x: 100, y: 100), in: w))
        v.mouseDragged(with: mouse(.leftMouseDragged, CGPoint(x: 260, y: 200), in: w))
        v.keyDown(with: key(49, " ", in: w))
        v.mouseDragged(with: mouse(.leftMouseDragged, CGPoint(x: 280, y: 210), in: w))
        v.mouseUp(with: mouse(.leftMouseUp, CGPoint(x: 280, y: 210), in: w))
        XCTAssertEqual(rec.selected, CGRect(x: 120, y: 110, width: 160, height: 100))

        // D cycles self-timer; S toggles scroll mode and captures scroll area on drag.
        v.keyDown(with: key(2, "d", in: w))
        XCTAssertEqual(rec.timerCycles, 1)
        v.keyDown(with: key(1, "s", in: w))
        XCTAssertEqual(rec.captureModes, [.scroll])
        v.captureMode = .scroll
        v.mouseDown(with: mouse(.leftMouseDown, CGPoint(x: 100, y: 80), in: w))
        v.mouseDragged(with: mouse(.leftMouseDragged, CGPoint(x: 340, y: 280), in: w))
        v.mouseUp(with: mouse(.leftMouseUp, CGPoint(x: 340, y: 280), in: w))
        XCTAssertEqual(rec.scrollArea, CGRect(x: 100, y: 80, width: 240, height: 200))
    }

    func testSOF001_AutoHoverReadoutTracksLivePointerCoordinatesAndFollowsCursor() throws {
        let largeWindow = WindowInfo(id: 21, bounds: CGRect(x: 0, y: 0, width: 800, height: 500), layer: 0, pid: 101, title: "Editor")
        let (v, w, _) = try overlay(windows: [largeWindow])
        v.topSafeInsetOverride = 33

        // Move across two distinct points inside the SAME hovered window in default Auto mode.
        v.mouseMoved(with: mouse(.mouseMoved, CGPoint(x: 140, y: 180), in: w))
        let firstText = v.readoutText
        let firstFrame = v.readoutFrame
        XCTAssertEqual(firstText, "140, 180 · 800 × 500")

        v.mouseMoved(with: mouse(.mouseMoved, CGPoint(x: 360, y: 290), in: w))
        let secondText = v.readoutText
        let secondFrame = v.readoutFrame
        XCTAssertEqual(secondText, "360, 290 · 800 × 500")
        XCTAssertNotEqual(firstText, secondText, "crosshair coordinate readout must update as pointer moves within the same window")
        XCTAssertNotEqual(firstFrame.origin, secondFrame.origin, "readout capsule must follow the crosshair")

        // Space-pan while dragging shows live origin coordinates alongside dimensions.
        v.mouseDown(with: mouse(.leftMouseDown, CGPoint(x: 100, y: 120), in: w))
        v.mouseDragged(with: mouse(.leftMouseDragged, CGPoint(x: 260, y: 220), in: w))
        XCTAssertEqual(v.readoutText, "160 × 100")
        v.keyDown(with: key(49, " ", in: w))
        v.mouseDragged(with: mouse(.leftMouseDragged, CGPoint(x: 290, y: 240), in: w))
        XCTAssertEqual(v.readoutText, "160 × 100 · 130, 140")
        v.keyUp(with: NSEvent.keyEvent(with: .keyUp, location: .zero, modifierFlags: [], timestamp: 0,
                                       windowNumber: w.windowNumber, context: nil, characters: " ",
                                       charactersIgnoringModifiers: " ", isARepeat: false, keyCode: 49)!)
        v.mouseUp(with: mouse(.leftMouseUp, CGPoint(x: 290, y: 240), in: w))

        // Area-only mode shows live pointer coordinates cleanly.
        v.captureMode = .areaOnly
        v.mouseMoved(with: mouse(.mouseMoved, CGPoint(x: 215, y: 305), in: w))
        XCTAssertEqual(v.readoutText, "215, 305")
    }

    func testSOF002_SelectorPreservesOwnWindowsAndUsesNonActivatingOverlayPanel() throws {
        XCTAssertFalse(ScreenshotSelector.freezeExcludesOwnApp, "freeze must preserve Gtmux windows such as gtmux HQ and the menubar popover")

        // Own ordinary window (e.g. gtmux HQ) stays selectable while overlay IDs are excluded.
        let ownPID = ProcessInfo.processInfo.processIdentifier
        let hqWindow = WindowInfo(id: 301, bounds: CGRect(x: 20, y: 40, width: 700, height: 420), layer: 0, pid: ownPID, title: "gtmux HQ")
        let behindWindow = WindowInfo(id: 302, bounds: CGRect(x: 0, y: 0, width: 800, height: 500), layer: 0, pid: 101, title: "Behind")
        let (v, w, rec) = try overlay(windows: [hqWindow, behindWindow])
        v.excludedWindowIDs = [999]

        v.mouseMoved(with: mouse(.mouseMoved, CGPoint(x: 200, y: 200), in: w))
        XCTAssertEqual(v.hoveredWindow, hqWindow, "hovering over gtmux HQ must select gtmux HQ instead of jumping to the window behind it")
        v.mouseDown(with: mouse(.leftMouseDown, CGPoint(x: 200, y: 200), in: w))
        v.mouseUp(with: mouse(.leftMouseUp, CGPoint(x: 200, y: 200), in: w))
        XCTAssertEqual(rec.window, hqWindow)

        // SelectionWindow must be a non-activating panel so presenting it never switches Spaces or raises other Gtmux windows.
        guard let screen = NSScreen.screens.first else { throw XCTSkip("no display") }
        let panel = SelectionWindow.makeOverlay(for: screen)
        XCTAssertTrue(panel.styleMask.contains(.nonactivatingPanel))
        XCTAssertTrue(panel.canBecomeKey)
        XCTAssertFalse(panel.canBecomeMain)
        XCTAssertFalse(panel.hidesOnDeactivate)
        XCTAssertEqual(panel.level, .screenSaver)
        XCTAssertTrue(panel.collectionBehavior.contains(.canJoinAllSpaces))
        XCTAssertTrue(panel.collectionBehavior.contains(.fullScreenAuxiliary))
    }

    func testSOF003_TopModePillClearsCameraNotchAndMeasuresChineseHintsWithoutClipping() throws {
        let (v, w, _) = try overlay()
        v.topSafeInsetOverride = 33
        v.mouseMoved(with: mouse(.mouseMoved, CGPoint(x: 400, y: 250), in: w))

        XCTAssertGreaterThanOrEqual(v.modePillFrame.minY, 47, "top mode pill must sit strictly below the 32-33pt camera notch and menu bar")
        let measured = (v.modePillText as NSString).size(withAttributes: [.font: NSFont.systemFont(ofSize: 12, weight: .medium)]).width
        XCTAssertGreaterThanOrEqual(v.modePillFrame.width, measured + 20, "top mode pill must be wide enough for measured English/CJK text")
    }

    func testSOF004_LiveColorHexFollowsCrosshairAndKeyCCopiesToPasteboard() throws {
        // overlay() uses a 4-quadrant 800x500pt image (red TL, blue TR, green BL, yellow BR).
        let win = WindowInfo(id: 41, bounds: CGRect(x: 0, y: 0, width: 800, height: 500), layer: 0, pid: 101, title: "Canvas")
        let (v, w, rec) = try overlay(windows: [win])
        let pb = NSPasteboard.withUniqueName()
        defer { pb.releaseGlobally() }
        v.copyColorPasteboard = pb

        // Moving across distinct quadrants in Auto window-hover mode updates the live hex color every time.
        v.mouseMoved(with: mouse(.mouseMoved, CGPoint(x: 100, y: 80), in: w))
        XCTAssertEqual(v.readoutColorHex, "#FF0000")
        v.mouseMoved(with: mouse(.mouseMoved, CGPoint(x: 600, y: 80), in: w))
        XCTAssertEqual(v.readoutColorHex, "#0000FF")
        v.mouseMoved(with: mouse(.mouseMoved, CGPoint(x: 100, y: 380), in: w))
        XCTAssertEqual(v.readoutColorHex, "#00FF00")
        v.mouseMoved(with: mouse(.mouseMoved, CGPoint(x: 600, y: 380), in: w))
        XCTAssertEqual(v.readoutColorHex, "#FFFF00")

        // Pressing C copies the live #RRGGBB hex string without cancelling selection.
        v.keyDown(with: key(8, "c", in: w))
        XCTAssertEqual(pb.string(forType: .string), "#FFFF00")
        XCTAssertEqual(rec.cancelled, 0)
        XCTAssertTrue(v.readoutColorHex?.contains("#FFFF00") == true)
    }

    func testSSF003_FocusPolicySKeyRoutingAndScrollHandoffProtectMenubarWindows() throws {
        // 1. Activation policy never calls force activation when other Gtmux windows are open or key tap is active.
        XCTAssertEqual(
            ScreenshotFocusPolicy.selectionActivation(
                wasAppActive: true,
                hasOtherVisibleGtmuxWindows: true,
                nonActivatingKeyTapInstalled: false
            ),
            .none
        )
        XCTAssertEqual(
            ScreenshotFocusPolicy.selectionActivation(
                wasAppActive: false,
                hasOtherVisibleGtmuxWindows: true,
                nonActivatingKeyTapInstalled: true
            ),
            .none,
            "when non-activating key tap is installed, Gtmux must never activate or raise other windows"
        )
        XCTAssertEqual(
            ScreenshotFocusPolicy.selectionActivation(
                wasAppActive: false,
                hasOtherVisibleGtmuxWindows: true,
                nonActivatingKeyTapInstalled: false
            ),
            .cooperativeWithoutAllWindows,
            "with other open Gtmux windows, fallback activation must avoid activateAllWindows"
        )
        XCTAssertEqual(
            ScreenshotFocusPolicy.selectionActivation(
                wasAppActive: false,
                hasOtherVisibleGtmuxWindows: false,
                nonActivatingKeyTapInstalled: false
            ),
            .forceWhenNoOtherWindows
        )

        // 2. Scroll handoff resolves the target app BEFORE closing overlay so AppKit never jumps to Gtmux HQ/Settings.
        let ownPID: pid_t = 42
        let chromePID: pid_t = 500
        let chrome = WindowInfo(id: 10, bounds: CGRect(x: 0, y: 0, width: 1200, height: 800), layer: 0, pid: chromePID, title: "Chrome")
        let hq = WindowInfo(id: 11, bounds: CGRect(x: 100, y: 100, width: 900, height: 600), layer: 0, pid: ownPID, title: "gtmux HQ")

        XCTAssertEqual(
            ScreenshotFocusPolicy.scrollHandoffTarget(
                selectedWindow: chrome,
                areaGlobalRect: chrome.bounds,
                windows: [chrome, hq],
                excludingWindowIDs: [999],
                previousAppPID: ownPID,
                ownPID: ownPID
            ),
            .externalApp(pid: chromePID)
        )
        XCTAssertEqual(
            ScreenshotFocusPolicy.scrollHandoffTarget(
                selectedWindow: nil,
                areaGlobalRect: CGRect(x: 200, y: 200, width: 400, height: 400),
                windows: [chrome, hq],
                excludingWindowIDs: [999],
                previousAppPID: ownPID,
                ownPID: ownPID
            ),
            .externalApp(pid: chromePID),
            "dragging a scroll area over Chrome must hand off to Chrome even when started from Gtmux menubar"
        )
        XCTAssertEqual(
            ScreenshotFocusPolicy.scrollHandoffTarget(
                selectedWindow: hq,
                areaGlobalRect: hq.bounds,
                windows: [hq, chrome],
                excludingWindowIDs: [999],
                previousAppPID: chromePID,
                ownPID: ownPID
            ),
            .ownWindow(id: hq.id)
        )
        XCTAssertEqual(
            ScreenshotFocusPolicy.scrollHandoffTarget(
                selectedWindow: nil,
                areaGlobalRect: CGRect(x: 1300, y: 900, width: 100, height: 100),
                windows: [chrome, hq],
                excludingWindowIDs: [999],
                previousAppPID: chromePID,
                ownPID: ownPID
            ),
            .externalApp(pid: chromePID)
        )
        XCTAssertEqual(
            ScreenshotFocusPolicy.cancelHandoffTarget(wasAppActive: false, previousAppPID: chromePID, ownPID: ownPID),
            .externalApp(pid: chromePID)
        )
        XCTAssertEqual(
            ScreenshotFocusPolicy.cancelHandoffTarget(wasAppActive: true, previousAppPID: ownPID, ownPID: ownPID),
            .restorePreviousKeyWindow
        )

        // 3. Pressing S (plain or non-Latin keyCode 1) is consumed by SelectionView; Command+S is ignored.
        let (v, w, rec) = try overlay(windows: [chrome, hq])
        XCTAssertTrue(v.handleOverlayKeyDown(key(1, "s", in: w)))
        XCTAssertEqual(rec.captureModes, [.scroll])
        v.captureMode = .scroll

        let nonLatinS = NSEvent.keyEvent(
            with: .keyDown, location: .zero, modifierFlags: [], timestamp: 0,
            windowNumber: w.windowNumber, context: nil, characters: "ы",
            charactersIgnoringModifiers: "ы", isARepeat: false, keyCode: 1
        )!
        XCTAssertTrue(v.handleOverlayKeyDown(nonLatinS))
        XCTAssertEqual(rec.captureModes, [.scroll, .auto])
        v.captureMode = .auto

        let cmdS = NSEvent.keyEvent(
            with: .keyDown, location: .zero, modifierFlags: [.command], timestamp: 0,
            windowNumber: w.windowNumber, context: nil, characters: "s",
            charactersIgnoringModifiers: "s", isARepeat: false, keyCode: 1
        )!
        XCTAssertFalse(v.handleOverlayKeyDown(cmdS), "Command+S must not toggle scroll capture mode")
        XCTAssertEqual(rec.captureModes, [.scroll, .auto])
    }

    @MainActor func testSSF004_ScrollOverlayAndControlBarPanelsAreNonActivatingAndStayVisibleWhenInactive() {
        let border = ScrollOverlayPanel.makeBorderOverlay(frame: NSRect(x: 100, y: 100, width: 500, height: 400))
        let bar = ScrollControlPanel.makeControlBar(frame: NSRect(x: 150, y: 40, width: 380, height: 48))

        for panel in [border as NSPanel, bar as NSPanel] {
            XCTAssertTrue(panel.styleMask.contains(.nonactivatingPanel))
            XCTAssertTrue(panel.styleMask.contains(.borderless))
            XCTAssertFalse(panel.canBecomeKey)
            XCTAssertFalse(panel.canBecomeMain)
            XCTAssertFalse(panel.hidesOnDeactivate, "scroll overlay chrome must remain visible while target app stays active")
            XCTAssertTrue(panel.isFloatingPanel)
            XCTAssertEqual(panel.level, .floating)
            XCTAssertTrue(panel.collectionBehavior.contains(.canJoinAllSpaces))
            XCTAssertTrue(panel.collectionBehavior.contains(.fullScreenAuxiliary))
            XCTAssertTrue(panel.collectionBehavior.contains(.stationary))
            XCTAssertTrue(panel.collectionBehavior.contains(.ignoresCycle))
        }
        XCTAssertTrue(border.ignoresMouseEvents)
        XCTAssertTrue(bar.becomesKeyOnlyIfNeeded)
    }

    func testSUH005_StatusBarWindowsExcludedFromUserAppWindowCheckAndKeyRepeatsIgnored() throws {
        // 1. Status-bar and system-chrome windows must not count as visible user Gtmux windows.
        XCTAssertTrue(
            ScreenshotFocusPolicy.isUserAppWindow(
                level: .normal, className: "NSWindow", isVisible: true, isMiniaturized: false
            )
        )
        XCTAssertFalse(
            ScreenshotFocusPolicy.isUserAppWindow(
                level: .normal, className: "NSWindow", isVisible: false, isMiniaturized: false
            )
        )
        XCTAssertFalse(
            ScreenshotFocusPolicy.isUserAppWindow(
                level: .normal, className: "NSWindow", isVisible: true, isMiniaturized: true
            )
        )
        XCTAssertFalse(
            ScreenshotFocusPolicy.isUserAppWindow(
                level: .statusBar, className: "NSStatusBarWindow", isVisible: true, isMiniaturized: false
            )
        )
        XCTAssertFalse(
            ScreenshotFocusPolicy.isUserAppWindow(
                level: .popUpMenu, className: "NSPanel", isVisible: true, isMiniaturized: false
            )
        )
        XCTAssertFalse(
            ScreenshotFocusPolicy.isUserAppWindow(
                level: .normal, className: "NSStatusBarWindow", isVisible: true, isMiniaturized: false
            )
        )

        // 2. Repeated keyDown events on mode toggle keys (S/D/A/Space) are consumed without re-toggling.
        let target = WindowInfo(id: 51, bounds: CGRect(x: 0, y: 0, width: 800, height: 500), layer: 0, pid: 101, title: "Editor")
        let (v, w, rec) = try overlay(windows: [target])
        let pb = NSPasteboard.withUniqueName()
        defer { pb.releaseGlobally() }
        v.copyColorPasteboard = pb
        v.mouseMoved(with: mouse(.mouseMoved, CGPoint(x: 100, y: 80), in: w))

        func repeatKey(_ code: UInt16, _ chars: String) -> NSEvent {
            NSEvent.keyEvent(
                with: .keyDown, location: .zero, modifierFlags: [], timestamp: 0,
                windowNumber: w.windowNumber, context: nil, characters: chars,
                charactersIgnoringModifiers: chars, isARepeat: true, keyCode: code
            )!
        }

        XCTAssertTrue(v.handleOverlayKeyDown(key(1, "s", in: w)))
        XCTAssertTrue(v.handleOverlayKeyDown(repeatKey(1, "s")))
        XCTAssertEqual(rec.captureModes, [.scroll], "Repeated S keyDown must not bounce capture mode back")

        XCTAssertTrue(v.handleOverlayKeyDown(key(2, "d", in: w)))
        XCTAssertTrue(v.handleOverlayKeyDown(repeatKey(2, "d")))
        XCTAssertEqual(rec.timerCycles, 1, "Repeated D keyDown must not cycle self-timer again")

        XCTAssertTrue(v.handleOverlayKeyDown(key(0, "a", in: w)))
        XCTAssertTrue(v.handleOverlayKeyDown(repeatKey(0, "a")))
        XCTAssertEqual(rec.captureModes, [.scroll, .areaOnly], "Repeated A keyDown must not toggle areaOnly back")

        XCTAssertTrue(v.handleOverlayKeyDown(key(49, " ", in: w)))
        XCTAssertTrue(v.handleOverlayKeyDown(repeatKey(49, " ")))
        XCTAssertEqual(rec.modes, [true], "Repeated Space keyDown must not toggle window mode back")
    }

    // MARK: helpers

    /// Red, blue over green, yellow: four quadrants, top-left origin as a screen reads.
    private func quadrants(width: Int, height: Int) -> CGImage {
        let ctx = CGContext(data: nil, width: width, height: height, bitsPerComponent: 8, bytesPerRow: 0,
                            space: CGColorSpace(name: CGColorSpace.sRGB)!, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
        let w = CGFloat(width) / 2, h = CGFloat(height) / 2
        // CGContext is bottom-left: the top row of the image is y = h...height here.
        ctx.setFillColor(CGColor(srgbRed: 1, green: 0, blue: 0, alpha: 1)); ctx.fill(CGRect(x: 0, y: h, width: w, height: h))
        ctx.setFillColor(CGColor(srgbRed: 0, green: 0, blue: 1, alpha: 1)); ctx.fill(CGRect(x: w, y: h, width: w, height: h))
        ctx.setFillColor(CGColor(srgbRed: 0, green: 1, blue: 0, alpha: 1)); ctx.fill(CGRect(x: 0, y: 0, width: w, height: h))
        ctx.setFillColor(CGColor(srgbRed: 1, green: 1, blue: 0, alpha: 1)); ctx.fill(CGRect(x: w, y: 0, width: w, height: h))
        return ctx.makeImage()!
    }

    private func color(_ img: CGImage, _ x: Int, _ y: Int) -> String {
        let c = NSBitmapImageRep(cgImage: img).colorAt(x: x, y: y)!.usingColorSpace(.sRGB)!
        switch (c.redComponent > 0.5, c.greenComponent > 0.5, c.blueComponent > 0.5) {
        case (true, false, false): return "R"
        case (false, false, true): return "B"
        case (false, true, false): return "G"
        case (true, true, false): return "Y"
        default: return "?"
        }
    }
}
