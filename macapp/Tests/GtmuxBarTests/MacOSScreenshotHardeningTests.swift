import AppKit
@testable import GtmuxScreenshot
import XCTest
@testable import GtmuxBar

final class MacOSScreenshotHardeningTests: XCTestCase {

    private func solidImage(width: Int, height: Int, r: CGFloat = 0.2, g: CGFloat = 0.5, b: CGFloat = 0.8) -> CGImage {
        let ctx = CGContext(
            data: nil, width: width, height: height, bitsPerComponent: 8, bytesPerRow: 0,
            space: CGColorSpace(name: CGColorSpace.sRGB)!,
            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
        )!
        ctx.setFillColor(CGColor(red: r, green: g, blue: b, alpha: 1))
        ctx.fill(CGRect(x: 0, y: 0, width: width, height: height))
        // Paint a distinct patch so mosaic tiles at different rects differ in pixel content.
        ctx.setFillColor(CGColor(red: 0.9, green: 0.1, blue: 0.1, alpha: 1))
        ctx.fill(CGRect(x: 0, y: 0, width: width / 2, height: height / 2))
        return ctx.makeImage()!
    }

    // MARK: - MSH-001: MenuView digit reply guards

    func testMSH001_MenuViewDigitReplyGuardBlocksSearchModifiersAndUnloadedOptions() {
        // Valid loaded option with no modifiers and search inactive succeeds.
        XCTAssertEqual(
            MenuView.replyOptionNumber(
                characters: "2", modifiersEmpty: true, searchActive: false,
                expandedPane: "%7", loadedOptionNumbers: [1, 2]
            ),
            2
        )
        // Typing a digit while search is active must never dispatch a reply.
        XCTAssertNil(
            MenuView.replyOptionNumber(
                characters: "1", modifiersEmpty: true, searchActive: true,
                expandedPane: "%7", loadedOptionNumbers: [1, 2]
            )
        )
        // Modifier combinations (e.g. Cmd+1) must be ignored.
        XCTAssertNil(
            MenuView.replyOptionNumber(
                characters: "1", modifiersEmpty: false, searchActive: false,
                expandedPane: "%7", loadedOptionNumbers: [1, 2]
            )
        )
        // Digits outside the loaded option numbers (or before options load) must be rejected.
        XCTAssertNil(
            MenuView.replyOptionNumber(
                characters: "3", modifiersEmpty: true, searchActive: false,
                expandedPane: "%7", loadedOptionNumbers: [1, 2]
            )
        )
        XCTAssertNil(
            MenuView.replyOptionNumber(
                characters: "1", modifiersEmpty: true, searchActive: false,
                expandedPane: "%7", loadedOptionNumbers: []
            )
        )
        XCTAssertNil(
            MenuView.replyOptionNumber(
                characters: "1", modifiersEmpty: true, searchActive: false,
                expandedPane: nil, loadedOptionNumbers: [1, 2]
            )
        )
    }

    // MARK: - MSH-002: Retina scroll auto-clamp, localRect clamp, cancellation, and crop geometry

    @MainActor func testMSH002_ScrollBudgetAutoClampsRetinaAndRefusesExplicitOversize() throws {
        // 2x Retina 1000pt-wide window -> pxW = 2000; 32 MP / 2000 = 16000 px max height.
        let autoCap = try ScreenshotAgentSources.resolveScrollMaxHeight(requested: nil, pixelWidth: 2000, pixelHeight: 1200)
        XCTAssertEqual(autoCap, 16_000, "omitted maxHeight must auto-clamp to the 32 MP pixel budget instead of refusing")

        // Narrower widths stay capped at ScrollStitcher.defaultMaxHeight (18000).
        let narrowCap = try ScreenshotAgentSources.resolveScrollMaxHeight(requested: nil, pixelWidth: 800, pixelHeight: 600)
        XCTAssertEqual(narrowCap, ScrollStitcher.defaultMaxHeight)

        // Explicit caller maxHeight within budget succeeds.
        let explicitOK = try ScreenshotAgentSources.resolveScrollMaxHeight(requested: 12_000, pixelWidth: 2000, pixelHeight: 1200)
        XCTAssertEqual(explicitOK, 12_000)

        // Explicit caller maxHeight exceeding 32 MP refuses upfront.
        XCTAssertThrowsError(
            try ScreenshotAgentSources.resolveScrollMaxHeight(requested: 20_000, pixelWidth: 2000, pixelHeight: 1200)
        ) { err in
            XCTAssertEqual((err as? ScreenshotAgentFailure)?.code, "image-budget")
        }
    }

    @MainActor func testMSH002_ScrollLocalRectClampsToDisplayBounds() throws {
        let display = CGRect(x: 0, y: 0, width: 1440, height: 900)
        let overhanging = CGRect(x: -100, y: 50, width: 500, height: 1000)
        let clamped = try ScreenshotAgentSources.clampedScrollLocalRect(globalROI: overhanging, displayBounds: display)
        XCTAssertEqual(clamped, CGRect(x: 0, y: 50, width: 400, height: 850))

        let offscreen = CGRect(x: 2000, y: 0, width: 400, height: 400)
        XCTAssertThrowsError(try ScreenshotAgentSources.clampedScrollLocalRect(globalROI: offscreen, displayBounds: display)) { err in
            XCTAssertEqual((err as? ScreenshotAgentFailure)?.code, "invalid-region")
        }
    }

    @MainActor func testMSH002_AgentAnnotateWithCropOffsetsSourceRectAndTransform() async throws {
        let src = solidImage(width: 200, height: 120) // 100x60 pt at 2x
        let origRect = CGRect(x: 50, y: 30, width: 100, height: 60)
        let encoded = try ScreenshotAgentRendering.encode(
            image: src, pointSize: origRect.size, kind: "window", rect: origRect, sourceScale: 2
        )
        XCTAssertEqual(encoded.2.source_rect_pt, [50, 30, 100, 60])
        XCTAssertEqual(encoded.2.source_to_image, [2, 0, 0, 2, -100, -60])

        let specData = try JSONSerialization.data(withJSONObject: [
            "schema_version": 1,
            "capture_id": encoded.2.capture_id,
            "image_sha256": encoded.2.image_sha256,
            "coordinate_space": "image_px",
            "preview_id": encoded.2.preview_id,
            "annotations": [
                ["type": "crop", "x": 20, "y": 10, "width": 80, "height": 60],
            ],
        ])
        let spec = try JSONDecoder().decode(ScreenshotAgentSpec.self, from: specData)

        let dir = FileManager.default.temporaryDirectory.appendingPathComponent("msh-crop-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: dir) }

        let inURL = dir.appendingPathComponent("in.png")
        let outURL = dir.appendingPathComponent("out.png")
        let prevURL = dir.appendingPathComponent("prev.png")
        try encoded.0.write(to: inURL)
        FileManager.default.createFile(atPath: outURL.path, contents: nil)
        FileManager.default.createFile(atPath: prevURL.path, contents: nil)

        let fdIn = open(inURL.path, O_RDONLY)
        let fdOut = open(outURL.path, O_RDWR)
        let fdPrev = open(prevURL.path, O_RDWR)
        XCTAssertGreaterThanOrEqual(fdIn, 0)
        XCTAssertGreaterThanOrEqual(fdOut, 0)
        XCTAssertGreaterThanOrEqual(fdPrev, 0)
        defer { close(fdIn); close(fdOut); close(fdPrev) }

        let service = ScreenshotAgentService { _, _ in XCTFail("annotate must not open editor") }
        let req = ScreenshotAgentRequest(
            schema_version: 1, request_id: String(repeating: "c", count: 32), host_nonce: "fixture",
            operation: "annotate", deadline_ms: 0, app: nil, source_kind: nil, source_ref: nil,
            rect: nil, image_sha256: encoded.2.image_sha256, document: encoded.2, spec: spec
        )
        let data = try await service.perform(
            req, files: [fdIn, fdOut, fdPrev],
            budget: ScreenshotAgentBudget(end: ProcessInfo.processInfo.systemUptime + 5)
        )
        let result = try JSONDecoder().decode(ScreenshotAgentFrame.self, from: data)
        XCTAssertEqual(result.pixel_width, 80)
        XCTAssertEqual(result.pixel_height, 60)
        XCTAssertEqual(result.source_rect_pt, [60, 35, 40, 30])
        XCTAssertEqual(result.source_to_image, [2, 0, 0, 2, -120, -70])
    }

    // MARK: - MSH-003: Async screenshot render snapshot helper

    nonisolated private static func isOnMainThread() -> Bool {
        Thread.isMainThread
    }

    func testMSH003_EditorRenderSnapshotFlattensAndEncodesOffMainActor() async throws {
        let doc = ScreenshotDocument(image: solidImage(width: 120, height: 80), pointSize: CGSize(width: 60, height: 40))
        doc.add(Annotation(.rect(CGRect(x: 4, y: 4, width: 20, height: 20)), color: .red))
        let model = ScreenshotEditorModel(doc: doc, captureFile: URL(fileURLWithPath: "/tmp/msh-async.png"), target: "%1")
        let snapshot = model.renderSnapshot()
        let (offMain, pngBytes) = await Task.detached(priority: .userInitiated) {
            let rendered = ScreenshotEditorModel.flattenAndEncodePNG(snapshot)
            return (!Self.isOnMainThread(), rendered?.1.count ?? 0)
        }.value
        XCTAssertTrue(offMain)
        XCTAssertGreaterThan(pngBytes, 0)
    }

    // MARK: - MSH-004: HQWorkspaceStore caching, MarksView mosaic cache, multi-monitor framing, and UI polish

    @MainActor func testMSH004_HQWorkspaceStoreCachesConversationRowsAcrossDraftTyping() async throws {
        final class StubHQClient: HQWorkspaceServing, @unchecked Sendable {
            func summary() throws -> HQWorkspaceSnapshot {
                let json = #"{"schema":1,"revision":1,"source_revision":"1","sources_included":true,"matters":[],"conversations":[]}"#
                return try JSONDecoder().decode(HQWorkspaceSnapshot.self, from: Data(json.utf8))
            }
            func snapshot() throws -> HQWorkspaceSnapshot { try summary() }
            func detail(_ scope: String, before: UInt64?, earlier: Int) throws -> HQWorkspaceDetail {
                let json = """
                {
                  "schema": 1,
                  "messages": [
                    {"id": "m1", "seq": 1, "at": 1700000000, "speaker": "user", "kind": "message", "body": "Hello", "delivery": "delivered"}
                  ],
                  "turns": [
                    {"time": "2026-12-10T10:00:00Z", "prompt": "Check fleet", "response": "All nominal"}
                  ],
                  "earlierAvailable": false,
                  "changes": [],
                  "events": [],
                  "warnings": []
                }
                """
                return try JSONDecoder().decode(HQWorkspaceDetail.self, from: Data(json.utf8))
            }
            func participant(_ matter: String, association: String) throws -> HQWorkspaceDetail {
                try detail(matter, before: nil, earlier: 0)
            }
            func act(_ action: HQWorkspaceAction) throws {}
            func drain() throws {}
            func actOnProposal(id: String, action: String, reason: String?) async throws {}
        }

        let store = HQWorkspaceStore(client: StubHQClient())
        store.select(.conversation)
        let deadline = Date().addingTimeInterval(3)
        while store.detail == nil, Date() < deadline {
            try await Task.sleep(nanoseconds: 10_000_000)
        }
        XCTAssertNotNil(store.detail)
        XCTAssertEqual(store.cachedConversationRows.count, 2)
        let derivesAfterLoad = store.conversationDeriveCount
        XCTAssertGreaterThan(derivesAfterLoad, 0)

        // Simulating rapid typing in draft must not recompute derived rows or SHA256 change tokens.
        for ch in ["a", "ab", "abc", "abcd", "abcde"] {
            store.draft = ch
        }
        XCTAssertEqual(store.conversationDeriveCount, derivesAfterLoad, "typing in draft must not re-derive rows/SHA256")
    }

    @MainActor func testMSH004_MarksViewMosaicTileCacheInvalidatesOnMoveAndBlockWidthChange() throws {
        let img = solidImage(width: 200, height: 200)
        let source = AnnotationRenderer.Source(image: img, scale: 1)
        let view = MarksView(factor: 1, source: source)
        let id = UUID()
        let first = Annotation(.mosaic(CGRect(x: 10, y: 10, width: 60, height: 60)), color: .ink, width: .thin, id: id)
        view.items = [first]
        let tile1 = try XCTUnwrap(view.cachedTileForTesting(id: id))

        // Moving the mosaic rect must invalidate the cache and produce a fresh tile.
        let moved = Annotation(.mosaic(CGRect(x: 110, y: 110, width: 60, height: 60)), color: .ink, width: .thin, id: id)
        view.items = [moved]
        let tile2 = try XCTUnwrap(view.cachedTileForTesting(id: id))
        XCTAssertFalse(tile1 === tile2, "moving a mosaic annotation must invalidate its cached tile")

        // Changing block width must also invalidate the cache.
        let widerBlock = Annotation(.mosaic(CGRect(x: 110, y: 110, width: 60, height: 60)), color: .ink, width: .thick, id: id)
        view.items = [widerBlock]
        let tile3 = try XCTUnwrap(view.cachedTileForTesting(id: id))
        XCTAssertFalse(tile2 === tile3, "changing mosaic block width must invalidate its cached tile")
    }

    @MainActor func testMSH004_MultiMonitorHQWindowPreservesSecondaryDisplayAndRecentersOffscreen() {
        let mainScreen = NSRect(x: 0, y: 0, width: 1512, height: 945)
        let secondaryScreen = NSRect(x: 1512, y: 0, width: 2560, height: 1415)
        let savedOnSecondary = NSRect(x: 1800, y: 200, width: 1100, height: 760)
        XCTAssertNil(
            HQWorkspaceController.adjustedWindowFrame(
                savedOnSecondary,
                visibleFrames: [mainScreen, secondaryScreen],
                mainVisibleFrame: mainScreen
            ),
            "window positioned on a connected secondary monitor must not be yanked back to main"
        )

        let disconnected = NSRect(x: -3000, y: 200, width: 1100, height: 760)
        let recentered = HQWorkspaceController.adjustedWindowFrame(
            disconnected,
            visibleFrames: [mainScreen],
            mainVisibleFrame: mainScreen
        )
        XCTAssertNotNil(recentered)
        if let recentered {
            XCTAssertTrue(mainScreen.contains(recentered))
        }
    }

    @MainActor func testMSH004_ScrollBarSizingTextFieldClampGlyphStateBoardAlertAndFormatters() {
        // Scroll overlay bar expands dynamically when statusNote adds height and stays inside safe screen frame.
        let safe = NSRect(x: 0, y: 40, width: 1280, height: 720)
        let compact = ScreenshotScrollSession.barFrame(
            fittingSize: CGSize(width: 410, height: 48),
            regionCenterX: 640, regionBottomY: 200, regionTopY: 600, safeFrame: safe
        )
        let withNote = ScreenshotScrollSession.barFrame(
            fittingSize: CGSize(width: 410, height: 70),
            regionCenterX: 640, regionBottomY: 60, regionTopY: 600, safeFrame: safe
        )
        XCTAssertEqual(compact.height, 48)
        XCTAssertEqual(withNote.height, 70)
        XCTAssertTrue(safe.contains(withNote))

        // TextField placement clamps inside displaySize near right/bottom edges.
        let display = CGSize(width: 400, height: 300)
        let placed = ScreenshotLayout.textFieldPlacement(
            at: CGPoint(x: 390, y: 295), factor: 1, fontSize: 18, displaySize: display
        )
        XCTAssertGreaterThanOrEqual(placed.offset.x, 0)
        XCTAssertGreaterThanOrEqual(placed.offset.y, 0)
        XCTAssertLessThanOrEqual(placed.offset.x + placed.width, display.width)
        XCTAssertLessThan(placed.offset.y, display.height)

        // Shared AppDelegate statusGlyphState keeps remote waiting urgent even with zero local agents.
        let remoteOnly = AppDelegate.statusGlyphState(localMostUrgent: .idle, localTotal: 0, remoteWaiting: 2)
        XCTAssertEqual(remoteOnly.urgent, .waiting)
        XCTAssertFalse(remoteOnly.empty)
        let allEmpty = AppDelegate.statusGlyphState(localMostUrgent: .idle, localTotal: 0, remoteWaiting: 0)
        XCTAssertTrue(allEmpty.empty)

        // HQBoardView resource alert includes both yellow and red.
        XCTAssertTrue(HQBoardView.isResourceTierAlert("red"))
        XCTAssertTrue(HQBoardView.isResourceTierAlert("yellow"))
        XCTAssertTrue(HQBoardView.isResourceTierAlert("YELLOW"))
        XCTAssertFalse(HQBoardView.isResourceTierAlert("green"))

        // Cached EN/ZH relative formatters return non-empty localized strings.
        let now = Date(timeIntervalSince1970: 1_700_003_600)
        let ts: Int64 = 1_700_000_000
        let en = HQKnowledgeDateFormatters.relativeString(for: ts, lang: "en", relativeTo: now)
        let zh = HQKnowledgeDateFormatters.relativeString(for: ts, lang: "zh", relativeTo: now)
        XCTAssertFalse(en.isEmpty)
        XCTAssertFalse(zh.isEmpty)
        XCTAssertNotEqual(en, zh)
    }

    // MARK: - SUH-005: ScreenshotScrollSession deferred auto-scroll race guard & unconditional teardown stop

    @MainActor func testSUH005_ScrollSessionAutoScrollGuardAndTeardownStop() throws {
        guard let screen = NSScreen.screens.first else { throw XCTSkip("no display") }
        let rect = CGRect(x: 0, y: 0, width: 320, height: 240)
        let display = FrozenDisplay(
            screen: screen, displayID: 1, bounds: rect, scale: 2,
            image: solidImage(width: 640, height: 480)
        )
        let outURL = FileManager.default.temporaryDirectory.appendingPathComponent("suh005-\(UUID().uuidString).png")

        // 1. Cancelling before the 180ms auto-scroll delay must prevent auto-scroll from starting.
        let scroller1 = AutoScroller(areaQuartz: rect, accessibilityCheck: { true }, postWheel: { _, _ in true })
        let session1 = ScreenshotScrollSession(display: display, localRect: rect, output: outURL, scroller: scroller1) { _ in }
        session1.cancelCapture()
        session1.startDeferredAutoScrollIfActive()
        XCTAssertFalse(scroller1.isRunning, "Deferred auto-scroll must not start once stopping or finished")

        // 2. tearDownWindows() unconditionally stops a running AutoScroller.
        let scroller2 = AutoScroller(areaQuartz: rect, accessibilityCheck: { true }, postWheel: { _, _ in true })
        let session2 = ScreenshotScrollSession(display: display, localRect: rect, output: outURL, scroller: scroller2) { _ in }
        session2.startDeferredAutoScrollIfActive()
        XCTAssertTrue(scroller2.isRunning)
        session2.tearDownWindows()
        XCTAssertFalse(scroller2.isRunning, "tearDownWindows() must stop AutoScroller unconditionally")

        // 3. finish(_:) unconditionally stops a running AutoScroller and reports outcome once.
        let scroller3 = AutoScroller(areaQuartz: rect, accessibilityCheck: { true }, postWheel: { _, _ in true })
        var outcomes: [CaptureOutcome] = []
        let session3 = ScreenshotScrollSession(display: display, localRect: rect, output: outURL, scroller: scroller3) {
            outcomes.append($0)
        }
        session3.startDeferredAutoScrollIfActive()
        XCTAssertTrue(scroller3.isRunning)
        session3.finish(.cancelled)
        XCTAssertFalse(scroller3.isRunning, "finish(_:) must stop AutoScroller unconditionally")
        XCTAssertEqual(outcomes.count, 1)
    }

    // MARK: - R3H-003: SCStream startup cancellation leak guards and AutoScroller local takeover monitor

    @MainActor func testR3H003_ScrollSessionCancelDuringFreshOrEngineStartNeverLeaksStream() async throws {
        guard let screen = NSScreen.screens.first else { throw XCTSkip("no display") }
        let rect = CGRect(x: 0, y: 0, width: 320, height: 240)
        let display = FrozenDisplay(
            screen: screen, displayID: 1, bounds: rect, scale: 2,
            image: solidImage(width: 640, height: 480)
        )
        let outURL = FileManager.default.temporaryDirectory.appendingPathComponent("r3h003-session-\(UUID().uuidString).png")

        // 1. Cancelling while awaiting ShareableContentCache.shared.fresh() must skip engine.start() entirely.
        let scroller1 = AutoScroller(areaQuartz: rect, accessibilityCheck: { true }, postWheel: { _, _ in true })
        let session1 = ScreenshotScrollSession(display: display, localRect: rect, output: outURL, scroller: scroller1) { _ in }
        var startCalled1 = false
        var cancelCalled1 = false
        await session1.performStartup(
            refreshShareable: {
                session1.cancelCapture()
            },
            startEngine: {
                startCalled1 = true
            },
            cancelEngine: {
                cancelCalled1 = true
            },
            autoScrollDelayNs: 0
        )
        XCTAssertFalse(startCalled1, "engine.start() must not be called when cancelled during shareable refresh")
        XCTAssertFalse(cancelCalled1)
        XCTAssertFalse(scroller1.isRunning)

        // 2. Cancelling while engine.start() is in flight must immediately call engine.cancel() when start returns.
        let scroller2 = AutoScroller(areaQuartz: rect, accessibilityCheck: { true }, postWheel: { _, _ in true })
        let session2 = ScreenshotScrollSession(display: display, localRect: rect, output: outURL, scroller: scroller2) { _ in }
        var startCalled2 = false
        var cancelCalled2 = false
        await session2.performStartup(
            refreshShareable: {},
            startEngine: {
                startCalled2 = true
                session2.cancelCapture()
            },
            cancelEngine: {
                cancelCalled2 = true
            },
            autoScrollDelayNs: 0
        )
        XCTAssertTrue(startCalled2)
        XCTAssertTrue(cancelCalled2, "engine.cancel() must run immediately if cancelled while engine.start() was in flight")
        XCTAssertFalse(scroller2.isRunning, "auto-scroll must never start after mid-startup cancellation")
    }

    // Order-independent async one-shot latch that avoids lost wakeups and never blocks
    // a Swift Concurrency cooperative thread on DispatchSemaphore.wait().
    private final class AsyncSignal: @unchecked Sendable {
        private let lock = NSLock()
        private var signaled = false
        private var waiters: [CheckedContinuation<Void, Never>] = []

        func signal() {
            let pending: [CheckedContinuation<Void, Never>] = lock.withLock {
                if signaled { return [] }
                signaled = true
                let copy = waiters
                waiters.removeAll()
                return copy
            }
            for cont in pending {
                cont.resume()
            }
        }

        func wait() async {
            await withCheckedContinuation { cont in
                let alreadySignaled: Bool = lock.withLock {
                    if signaled { return true }
                    waiters.append(cont)
                    return false
                }
                if alreadySignaled {
                    cont.resume()
                }
            }
        }
    }

    func testR3H003_ScrollingCaptureEngineCancelBeforeAndDuringStartStopsStream() async throws {
        // 1. Cancel before stream assignment prevents startCapture() from ever running.
        let engine1 = ScrollingCaptureEngine(pointWidth: 320, scale: 2, maxHeight: 2000)
        var startCount1 = 0
        var stopCount1 = 0
        try await engine1.startStreamForTesting(prepare: {
            let box = ScrollStreamBox(
                startCapture: { startCount1 += 1 },
                stopCapture: { stopCount1 += 1 }
            )
            // Simulate concurrent cancel() arriving before stream assignment completes
            // without blocking a cooperative thread.
            await engine1.cancel()
            return box
        })
        XCTAssertEqual(startCount1, 0, "startCapture must not be invoked when engine was cancelled before assignment")
        XCTAssertEqual(stopCount1, 0)
        XCTAssertFalse(engine1.hasLiveStreamForTesting)

        // 2. Cancel while startCapture() is in flight must stop the now-started stream when startCapture() completes.
        let engine2 = ScrollingCaptureEngine(pointWidth: 320, scale: 2, maxHeight: 2000)
        let lock = NSLock()
        var stopCallsAfterStart = 0
        var startFinished = false
        let startEntered = AsyncSignal()
        let releaseStart = AsyncSignal()

        let startTask = Task {
            try await engine2.startStreamForTesting(prepare: {
                ScrollStreamBox(
                    startCapture: {
                        startEntered.signal()
                        await releaseStart.wait()
                        lock.withLock { startFinished = true }
                    },
                    stopCapture: {
                        lock.withLock {
                            if startFinished {
                                stopCallsAfterStart += 1
                            }
                        }
                    }
                )
            })
        }

        await startEntered.wait()
        await engine2.cancel()
        releaseStart.signal()
        try await startTask.value

        XCTAssertEqual(lock.withLock { stopCallsAfterStart }, 1, "stream cancelled mid-startCapture must be stopped once startCapture completes")
        XCTAssertFalse(engine2.hasLiveStreamForTesting, "cancelled stream must not remain retained")

        // 3. Starting a fresh session on the engine resets the cancelled flag and works cleanly.
        var freshStarts = 0
        var freshStops = 0
        try await engine2.startStreamForTesting(prepare: {
            ScrollStreamBox(
                startCapture: { freshStarts += 1 },
                stopCapture: { freshStops += 1 }
            )
        })
        XCTAssertEqual(freshStarts, 1)
        XCTAssertTrue(engine2.hasLiveStreamForTesting)
        await engine2.cancel()
        XCTAssertEqual(freshStops, 1)
        XCTAssertFalse(engine2.hasLiveStreamForTesting)
    }

    @MainActor func testR3H003_AutoScrollerLocalMonitorIgnoresControlPanelAndPausesOnOwnWindow() throws {
        guard let screen = NSScreen.screens.first else { throw XCTSkip("no display") }
        _ = NSApplication.shared
        let rect = CGRect(x: 0, y: 0, width: 320, height: 240)
        let display = FrozenDisplay(
            screen: screen, displayID: 1, bounds: rect, scale: 2,
            image: solidImage(width: 640, height: 480)
        )
        let outURL = FileManager.default.temporaryDirectory.appendingPathComponent("r3h003-local-\(UUID().uuidString).png")

        let scroller = AutoScroller(areaQuartz: rect, accessibilityCheck: { true }, postWheel: { _, _ in true })
        let session = ScreenshotScrollSession(display: display, localRect: rect, output: outURL, scroller: scroller) { _ in }
        defer { session.finish(.cancelled) }

        XCTAssertTrue(scroller.start(monitorUserTakeover: true))
        XCTAssertTrue(scroller.hasGlobalEventMonitor)
        XCTAssertTrue(scroller.hasLocalEventMonitor)

        // 1. Local click on ScrollControlPanel must be ignored so clicking Speed/Pause HUD never fights takeover.
        let controlPanel = ScrollControlPanel.makeControlBar(frame: NSRect(x: 20, y: 20, width: 360, height: 48))
        let panelClick = try XCTUnwrap(NSEvent.mouseEvent(
            with: .leftMouseDown,
            location: NSPoint(x: 40, y: 20),
            modifierFlags: [],
            timestamp: 0,
            windowNumber: controlPanel.windowNumber,
            context: nil,
            eventNumber: 1,
            clickCount: 1,
            pressure: 1
        ))
        XCTAssertTrue(panelClick.window === controlPanel)
        XCTAssertNil(scroller.handleMonitoredEvent(panelClick, isLocal: true))
        XCTAssertTrue(scroller.isRunning, "clicking ScrollControlPanel must not pause auto-scroll via takeover monitor")

        // 2. Synthetic wheel event (tagged with syntheticEventTag) arriving locally must be ignored.
        let synthCG = try XCTUnwrap(CGEvent(scrollWheelEvent2Source: nil, units: .pixel, wheelCount: 1, wheel1: -42, wheel2: 0, wheel3: 0))
        synthCG.setIntegerValueField(.eventSourceUserData, value: AutoScroller.syntheticEventTag)
        let synthEvent = try XCTUnwrap(NSEvent(cgEvent: synthCG))
        XCTAssertNil(scroller.handleMonitoredEvent(synthEvent, isLocal: true))
        XCTAssertTrue(scroller.isRunning, "synthetic scroll wheel event must never trigger user takeover")

        // 3. Local click inside another Gtmux window (e.g. Gtmux HQ) must pause auto-scroll with .userClick.
        let hqWindow = NSWindow(
            contentRect: NSRect(x: 100, y: 100, width: 400, height: 300),
            styleMask: [.titled, .closable],
            backing: .buffered,
            defer: false
        )
        hqWindow.isReleasedWhenClosed = false
        let hqClick = try XCTUnwrap(NSEvent.mouseEvent(
            with: .leftMouseDown,
            location: NSPoint(x: 50, y: 50),
            modifierFlags: [],
            timestamp: 0,
            windowNumber: hqWindow.windowNumber,
            context: nil,
            eventNumber: 2,
            clickCount: 1,
            pressure: 1
        ))
        XCTAssertTrue(hqClick.window === hqWindow)
        XCTAssertEqual(scroller.handleMonitoredEvent(hqClick, isLocal: true), .userClick)
        XCTAssertFalse(scroller.isRunning, "clicking Gtmux's own non-control window must pause auto-scroll")
        XCTAssertFalse(scroller.hasGlobalEventMonitor, "stop() must remove global monitor")
        XCTAssertFalse(scroller.hasLocalEventMonitor, "stop() must remove local monitor")

        // 4. Local keyDown and real user scrollWheel in Gtmux's own window pause with .userKey and .userScroll.
        XCTAssertTrue(scroller.start(monitorUserTakeover: true))
        let hqKey = try XCTUnwrap(NSEvent.keyEvent(
            with: .keyDown,
            location: .zero,
            modifierFlags: [],
            timestamp: 0,
            windowNumber: hqWindow.windowNumber,
            context: nil,
            characters: "j",
            charactersIgnoringModifiers: "j",
            isARepeat: false,
            keyCode: 38
        ))
        XCTAssertEqual(scroller.handleMonitoredEvent(hqKey, isLocal: true), .userKey)
        XCTAssertFalse(scroller.isRunning)

        XCTAssertTrue(scroller.start(monitorUserTakeover: true))
        let userWheelCG = try XCTUnwrap(CGEvent(scrollWheelEvent2Source: nil, units: .pixel, wheelCount: 1, wheel1: -20, wheel2: 0, wheel3: 0))
        let userWheelEvent = try XCTUnwrap(NSEvent(cgEvent: userWheelCG))
        XCTAssertEqual(scroller.handleMonitoredEvent(userWheelEvent, isLocal: true), .userScroll)
        XCTAssertFalse(scroller.isRunning)
        XCTAssertFalse(scroller.hasGlobalEventMonitor)
        XCTAssertFalse(scroller.hasLocalEventMonitor)
    }

    // MARK: - SAM-005: Broken-pipe stdin safety, 0o600 temp PNGs, boundary color/loupe, top-HUD loupe clearance, dominant scale, hints width, and bounded send

    @MainActor func testSAM005_ScreenshotEdgeColorTopHudLoupeHintsWidthAndBoundedSend() throws {
        // 1. GtmuxCLI.writeStdinSafely tolerates a closed broken pipe (EPIPE) without SIGPIPE or ObjC NSFileHandleOperationException.
        let closedPipe = Pipe()
        try closedPipe.fileHandleForReading.close()
        let bigPayload = Data(repeating: 0x41, count: 256 * 1024)
        GtmuxCLI.writeStdinSafely(bigPayload, to: closedPipe.fileHandleForWriting)

        // 2. Temporary screenshot PNGs in TMPDIR are written with strict 0o600 permissions.
        let tempPNG = ScreenshotCapture.temporaryURL()
        defer { try? FileManager.default.removeItem(at: tempPNG) }
        try ScreenshotCapture.writeTemporaryPNG(Data([0x89, 0x50, 0x4E, 0x47]), to: tempPNG)
        let perms = try XCTUnwrap(FileManager.default.attributesOfItem(atPath: tempPNG.path)[.posixPermissions] as? NSNumber).intValue
        XCTAssertEqual(perms & 0o777, 0o600, "Temporary screenshot PNG files in TMPDIR must enforce 0o600 permissions")

        // 3. SelectionGeometry.sampleColor and loupeSample clamp right/bottom display boundary points (bounds.width / bounds.height).
        let ctx = try XCTUnwrap(CGContext(
            data: nil, width: 400, height: 200, bitsPerComponent: 8, bytesPerRow: 0,
            space: CGColorSpace(name: CGColorSpace.sRGB)!,
            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
        ))
        ctx.setFillColor(CGColor(srgbRed: 1, green: 0, blue: 0, alpha: 1)); ctx.fill(CGRect(x: 0, y: 100, width: 200, height: 100))
        ctx.setFillColor(CGColor(srgbRed: 0, green: 0, blue: 1, alpha: 1)); ctx.fill(CGRect(x: 200, y: 100, width: 200, height: 100))
        ctx.setFillColor(CGColor(srgbRed: 0, green: 1, blue: 0, alpha: 1)); ctx.fill(CGRect(x: 0, y: 0, width: 200, height: 100))
        ctx.setFillColor(CGColor(srgbRed: 1, green: 1, blue: 0, alpha: 1)); ctx.fill(CGRect(x: 200, y: 0, width: 200, height: 100))
        let quadImg = try XCTUnwrap(ctx.makeImage())

        // Exact right/bottom boundary in 2x point space: bounds = 200 x 100.
        XCTAssertEqual(SelectionGeometry.sampleColor(in: quadImg, at: CGPoint(x: 200, y: 100), scale: 2)?.hex, "#FFFF00")
        XCTAssertEqual(SelectionGeometry.sampleColor(in: quadImg, at: CGPoint(x: 200, y: 10), scale: 2)?.hex, "#0000FF")
        XCTAssertEqual(SelectionGeometry.sampleColor(in: quadImg, at: CGPoint(x: 10, y: 100), scale: 2)?.hex, "#00FF00")
        XCTAssertNil(SelectionGeometry.sampleColor(in: quadImg, at: CGPoint(x: 201, y: 10), scale: 2))

        let edgeLoupeSample = SelectionGeometry.loupeSample(
            at: CGPoint(x: 200, y: 100), scale: 2, cells: 15, imageWidth: 400, imageHeight: 200
        )
        XCTAssertEqual(edgeLoupeSample, CGRect(x: 399 - 7, y: 199 - 7, width: 15, height: 15))

        // 4. SelectionGeometry.loupeFrame avoids overlapping the top HUD mode pill below the camera notch,
        //    and SelectionView.nudge warps hardware cursor ONLY when the overlay window is key.
        let screenSize = CGSize(width: 1728, height: 1117)
        let hud = SelectionGeometry.topHudFrame(contentWidth: 420, pillHeight: 28, bounds: screenSize, topSafeInset: 33)
        let loupeNearHud = SelectionGeometry.loupeFrame(
            pointer: CGPoint(x: 840, y: 42),
            size: CGSize(width: 135, height: 135),
            in: screenSize,
            topSafeInset: 33,
            avoidingTopHud: hud
        )
        XCTAssertFalse(loupeNearHud.intersects(hud), "Loupe must clear the top HUD mode pill below the camera notch")
        XCTAssertGreaterThanOrEqual(loupeNearHud.minY, hud.maxY + 8)

        if let screen = NSScreen.screens.first {
            let display = FrozenDisplay(
                screen: screen, displayID: 1, bounds: CGRect(x: 100, y: 50, width: 200, height: 100),
                scale: 2, image: quadImg
            )
            let selView = SelectionView(display: display, windows: [], delegate: nil)
            selView.frame = NSRect(x: 0, y: 0, width: 200, height: 100)
            selView.topSafeInsetOverride = 33
            var warpedPoints: [CGPoint] = []
            selView.warpCursor = { warpedPoints.append($0) }
            let win = NSWindow(contentRect: selView.frame, styleMask: .borderless, backing: .buffered, defer: true)
            win.contentView = selView
            let moveEvt = try XCTUnwrap(NSEvent.mouseEvent(
                with: .mouseMoved, location: NSPoint(x: 199, y: 1), modifierFlags: [], timestamp: 0,
                windowNumber: win.windowNumber, context: nil, eventNumber: 0, clickCount: 1, pressure: 1
            ))
            selView.mouseMoved(with: moveEvt)

            // Non-key window does not warp hardware cursor.
            selView.isKeyWindowOverrideForTesting = false
            selView.nudge(dx: 5, dy: 5)
            XCTAssertTrue(warpedPoints.isEmpty)
            // Clamped onto exact bottom-right boundary (200, 100) -> color swatch still shows #FFFF00!
            XCTAssertEqual(selView.pointer, CGPoint(x: 200, y: 100))
            XCTAssertEqual(selView.readoutColorHex, "#FFFF00")

            // Key window warps hardware cursor to global Quartz coordinates.
            selView.isKeyWindowOverrideForTesting = true
            selView.nudge(dx: -10, dy: -5)
            XCTAssertEqual(warpedPoints, [CGPoint(x: 100 + 190, y: 50 + 95)])
        }

        // 5. Dominant intersection backingScaleFactor & tall scrolling capture hints bar stage width.
        let displays: [(bounds: CGRect, scale: CGFloat)] = [
            (bounds: CGRect(x: 0, y: 0, width: 1920, height: 1080), scale: 1.0),
            (bounds: CGRect(x: 1920, y: 0, width: 1728, height: 1117), scale: 2.0),
        ]
        let straddlingMostlyRetina = CGRect(x: 1850, y: 100, width: 700, height: 500)
        XCTAssertEqual(ScreenshotSelector.dominantBackingScaleFactor(for: straddlingMostlyRetina, displays: displays, fallback: 1.0), 2.0)

        let tallDisplay = ScreenshotLayout.displaySize(
            image: CGSize(width: 400, height: 4000),
            within: CGSize(width: 616, height: 600)
        )
        XCTAssertLessThan(tallDisplay.width, 100)
        XCTAssertEqual(ScreenshotLayout.hintsBarWidth(stageWidth: 616, displayWidth: tallDisplay.width), 616)

        // 6. Bounded CLI timeout in ScreenshotSender / GtmuxCLI.runBounded never hangs forever.
        let sleepProc = Process()
        sleepProc.executableURL = URL(fileURLWithPath: "/bin/sleep")
        sleepProc.arguments = ["30"]
        let boundedOut = GtmuxCLI.runBounded(sleepProc, timeout: 0.2, terminateDescendants: true)
        XCTAssertEqual(boundedOut.status, -2)
        XCTAssertEqual(boundedOut.stderr, "timeout")

        let sendDone = expectation(description: "bounded screenshot send completed")
        var sendOutcome: ScreenshotSendResult?
        ScreenshotSender.sendBounded(
            pane: "%1",
            session: "gtmux",
            note: "check timeout",
            png: tempPNG,
            readAgents: { _ in Data(#"[{"pane_id":"%1","session":"gtmux","agent":"Codex","status":"idle"}]"#.utf8) },
            runDispatch: { _, _ in (-2, "", "timeout") }
        ) { res in
            sendOutcome = res
            sendDone.fulfill()
        }
        wait(for: [sendDone], timeout: 2.0)
        XCTAssertEqual(sendOutcome, .failed("timeout"))
    }
}
