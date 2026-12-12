import AppKit
import CoreGraphics
import ImageIO
import UniformTypeIdentifiers
import UserNotifications
import XCTest
@testable import GtmuxBar

final class C2MacOSHardeningTests: XCTestCase {

    // MARK: - C2MW-001: RemoteServersStore validation, gtmuxBin escaping & osascript argv

    func testC2MW001_RemoteServersValidationEscapingAndOsascriptArgv() throws {
        // Strict paneID validation (^%[0-9]+$).
        XCTAssertTrue(RemoteServersStore.isValidPaneID("%0"))
        XCTAssertTrue(RemoteServersStore.isValidPaneID("%42"))
        for badPane in ["", "%", "42", "%4a", "%4;id", "%4\nid", "%4\rid", "%4'$(id)'", " %4", "%4 "] {
            XCTAssertFalse(RemoteServersStore.isValidPaneID(badPane), "must reject paneID: \(badPane)")
            XCTAssertNil(
                RemoteServersStore.attachCommand(remoteURL: "https://tunnel.example.test/p1", paneID: badPane),
                "attachCommand must return nil for invalid paneID: \(badPane)"
            )
        }

        // Strict remote URL validation (http/https only, no ASCII control chars).
        XCTAssertTrue(RemoteServersStore.isValidRemoteURL("https://tunnel.example.test/p35047"))
        XCTAssertTrue(RemoteServersStore.isValidRemoteURL("http://127.0.0.1:8765"))
        for badURL in [
            "",
            "javascript:alert(1)",
            "file:///etc/passwd",
            "ssh://example.com/p1",
            "https://tunnel.example.test/p1\nid",
            "https://tunnel.example.test/p1\rid",
            "https://tunnel.example.test/p1\u{0000}id",
            "https://tunnel.example.test/p1\u{001B}[31m",
            "https://",
            "not-a-url",
        ] {
            XCTAssertFalse(RemoteServersStore.isValidRemoteURL(badURL), "must reject remote URL: \(badURL)")
            XCTAssertNil(
                RemoteServersStore.attachCommand(remoteURL: badURL, paneID: "%4"),
                "attachCommand must return nil for invalid URL: \(badURL)"
            )
        }

        // Default copy command uses bare `gtmux`, while resolved gtmuxBin is single-quote escaped.
        XCTAssertEqual(
            RemoteServersStore.attachCommand(remoteURL: "https://tunnel.example.test/p1", paneID: "%4"),
            "gtmux attach 'https://tunnel.example.test/p1' '%4'"
        )
        XCTAssertEqual(
            RemoteServersStore.attachCommand(
                remoteURL: "https://tunnel.example.test/p1?a=b'c",
                paneID: "%9",
                gtmuxBin: "/Users/o'reilly/my bin/gtmux"
            ),
            "'/Users/o'\\''reilly/my bin/gtmux' attach 'https://tunnel.example.test/p1?a=b'\\''c' '%9'"
        )
        XCTAssertNil(
            RemoteServersStore.attachCommand(
                remoteURL: "https://tunnel.example.test/p1",
                paneID: "%4",
                gtmuxBin: "/usr/local/bin/gtmux\nid"
            )
        )

        // osascript passes command via `on run argv` after `--` without interpolating command into AppleScript source.
        let trickyCmd = "'/opt/homebrew/bin/gtmux' attach 'https://example.test/\"quoted\"' '%4'"
        for useITerm in [true, false] {
            let args = RemoteServersStore.osascriptArguments(command: trickyCmd, useITerm: useITerm)
            XCTAssertEqual(args.count, 4)
            XCTAssertEqual(args[0], "-e")
            XCTAssertEqual(args[2], "--")
            XCTAssertEqual(args[3], trickyCmd)
            XCTAssertTrue(args[1].contains("on run argv"), "script must use on run argv")
            XCTAssertTrue(args[1].contains("set cmd to item 1 of argv"), "script must read argv")
            XCTAssertFalse(args[1].contains(trickyCmd), "command must never be interpolated into AppleScript source")
            XCTAssertTrue(args[1].contains(useITerm ? "iTerm" : "Terminal"))
        }
    }

    // MARK: - C2MW-002: RemoteServersStore async options & generation ordering

    @MainActor
    func testC2MW002_AsyncRemoteOptionsAndGenerationGuard() async throws {
        let baseURL = try XCTUnwrap(URL(string: "http://127.0.0.1:8765"))

        // 1. Overlapping refreshSelectedRemoteAgents: stale request 1 resolves AFTER request 2.
        let gateLock = NSLock()
        var callCount = 0
        var continuations: [Int: CheckedContinuation<Data?, Never>] = [:]

        let store = RemoteServersStore(
            endpointProvider: { (baseURL: baseURL, token: "test-token") },
            asyncFetcher: { req in
                if req.url?.path.contains("/api/options") == true {
                    return Data(#"{"options":[{"n":1,"label":"Approve"},{"n":2,"label":"Reject"}]}"#.utf8)
                }
                return await withCheckedContinuation { cont in
                    gateLock.lock()
                    callCount += 1
                    let idx = callCount
                    continuations[idx] = cont
                    gateLock.unlock()
                }
            }
        )

        store.selectedID = "bwh"
        store.refreshSelectedRemoteAgents()
        // Wait for generation 1 request to enter asyncFetcher before issuing generation 2.
        for _ in 0..<100 {
            if gateLock.withLock({ continuations.count }) == 1 { break }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        store.refreshSelectedRemoteAgents()

        // Wait until both in-flight requests have started.
        for _ in 0..<100 {
            if gateLock.withLock({ continuations.count }) == 2 { break }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        XCTAssertEqual(gateLock.withLock { continuations.count }, 2)
        XCTAssertTrue(store.remoteLoading)

        // Complete request 1 FIRST with stale agent while request 2 is still in flight.
        let staleJSON = Data(#"[{"pane_id":"%1","status":"idle","agent":"claude"}]"#.utf8)
        let c1 = gateLock.withLock { continuations.removeValue(forKey: 1) }
        c1?.resume(returning: staleJSON)
        try await Task.sleep(nanoseconds: 30_000_000)

        // Stale response must NOT clear remoteLoading or write stale agents.
        XCTAssertTrue(store.remoteLoading, "stale generation 1 must not clear remoteLoading while generation 2 is in flight")
        XCTAssertTrue(store.remoteAgents.isEmpty, "stale generation 1 must not populate remoteAgents")

        // Now complete request 2 with newer agent.
        let freshJSON = Data(#"[{"pane_id":"%9","status":"waiting","agent":"codex"}]"#.utf8)
        let c2 = gateLock.withLock { continuations.removeValue(forKey: 2) }
        c2?.resume(returning: freshJSON)
        for _ in 0..<100 {
            if !store.remoteLoading { break }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        XCTAssertFalse(store.remoteLoading)
        XCTAssertEqual(store.remoteAgents.map(\.paneID), ["%9"])
        XCTAssertNil(store.remoteError)

        // 2. fetchRemoteOptions uses async URLSession path without blocking semaphore.
        let opts = await store.fetchRemoteOptions(remoteID: "bwh", paneID: "%9")
        XCTAssertEqual(opts.map(\.n), [1, 2])
        XCTAssertEqual(opts.map(\.label), ["Approve", "Reject"])

        // Source-level guard: fetchRemoteOptions must not call fetchSync.
        let storeSource = try readSource("macapp/Sources/GtmuxBar/RemoteServersStore.swift")
        let fetchOptsRange = try XCTUnwrap(storeSource.range(of: "func fetchRemoteOptions"))
        let sendOptsRange = try XCTUnwrap(storeSource.range(of: "func sendRemoteOption"))
        let fetchOptsBody = String(storeSource[fetchOptsRange.lowerBound..<sendOptsRange.lowerBound])
        XCTAssertFalse(fetchOptsBody.contains("fetchSync"), "fetchRemoteOptions must not block on fetchSync")
    }

    // MARK: - C2MW-003: NotificationManager CoreGraphics off-main rendering & temp PNG cleanup

    func testC2MW003_NotificationManagerCoreGraphicsRenderingAndTempCleanup() async throws {
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent("gtmux-c2-notify-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: dir) }

        // Create a valid 32x32 synthetic PNG icon using CoreGraphics.
        let iconURL = dir.appendingPathComponent("agent.png")
        let cs = CGColorSpace(name: CGColorSpace.sRGB)!
        let baseCtx = try XCTUnwrap(CGContext(
            data: nil, width: 32, height: 32, bitsPerComponent: 8, bytesPerRow: 0,
            space: cs, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
        ))
        baseCtx.setFillColor(CGColor(colorSpace: cs, components: [0.2, 0.4, 0.8, 1.0])!)
        baseCtx.fill(CGRect(x: 0, y: 0, width: 32, height: 32))
        let baseImg = try XCTUnwrap(baseCtx.makeImage())
        let dest = try XCTUnwrap(CGImageDestinationCreateWithURL(iconURL as CFURL, UTType.png.identifier as CFString, 1, nil))
        CGImageDestinationAddImage(dest, baseImg, nil)
        XCTAssertTrue(CGImageDestinationFinalize(dest))

        // Render all three badge kinds off the main thread.
        for kind in ["input", "attention", "done"] {
            let pngData: Data? = await withCheckedContinuation { cont in
                DispatchQueue.global(qos: .userInitiated).async {
                    XCTAssertFalse(Thread.isMainThread)
                    cont.resume(returning: NotificationManager.renderBadgePNGData(iconPath: iconURL.path, kind: kind))
                }
            }
            let data = try XCTUnwrap(pngData, "expected PNG data for kind=\(kind)")
            let src = try XCTUnwrap(CGImageSourceCreateWithData(data as CFData, nil))
            let rendered = try XCTUnwrap(CGImageSourceCreateImageAtIndex(src, 0, nil))
            XCTAssertEqual(rendered.width, 96)
            XCTAssertEqual(rendered.height, 96)
        }

        // When UNNotificationAttachment construction throws, the temporary PNG file must be cleaned up.
        let tmpSubdir = dir.appendingPathComponent("tmp-attachments")
        try FileManager.default.createDirectory(at: tmpSubdir, withIntermediateDirectories: true)
        var capturedURL: URL?
        enum FakeAttachmentError: Error { case rejected }
        let att = NotificationManager.makeAttachment(
            iconPath: iconURL.path,
            kind: "input",
            tempDir: tmpSubdir,
            builder: { _, url in
                capturedURL = url
                XCTAssertTrue(FileManager.default.fileExists(atPath: url.path), "temp PNG should exist before builder runs")
                throw FakeAttachmentError.rejected
            }
        )
        XCTAssertNil(att)
        let created = try XCTUnwrap(capturedURL)
        XCTAssertFalse(FileManager.default.fileExists(atPath: created.path), "failed attachment must remove temp PNG")

        // Source-level guard: renderBadgePNGData must not use AppKit NSImage/NSBezierPath/NSColor.
        let notifySource = try readSource("macapp/Sources/GtmuxBar/NotificationManager.swift")
        let renderStart = try XCTUnwrap(notifySource.range(of: "static func renderBadgePNGData"))
        let makeStart = try XCTUnwrap(notifySource.range(of: "static func makeAttachment"))
        let renderBody = String(notifySource[renderStart.lowerBound..<makeStart.lowerBound])
        XCTAssertFalse(renderBody.contains("NSImage"))
        XCTAssertFalse(renderBody.contains("NSBezierPath"))
        XCTAssertFalse(renderBody.contains("NSColor"))
    }

    // MARK: - C2MW-004: macOS P2 polish & hardening

    @MainActor
    func testC2MW004_MacOSP2PolishAndHardening() async throws {
        // 1. HQUsageNavigation persists hiddenAgents to injected UserDefaults, not UserDefaults.standard.
        let suiteName = "com.gtmux.test.c2mw004.\(UUID().uuidString)"
        let customDefaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
        defer { customDefaults.removePersistentDomain(forName: suiteName) }

        let beforeStandard = UserDefaults.standard.stringArray(forKey: HQUsageNavigation.hiddenAgentsDefaultsKey)
        let nav = HQUsageNavigation(defaults: customDefaults)
        let choices = [
            HQUsageAgentChoice(key: "claude", name: "Claude", account: "", tokens: true, hasData: true, sessions: 1, weekOut: 100, warned: false),
            HQUsageAgentChoice(key: "codex", name: "Codex", account: "", tokens: true, hasData: true, sessions: 1, weekOut: 100, warned: false),
        ]
        nav.toggleHidden("codex", allChoices: choices)
        XCTAssertEqual(customDefaults.stringArray(forKey: HQUsageNavigation.hiddenAgentsDefaultsKey), ["codex"])
        XCTAssertEqual(UserDefaults.standard.stringArray(forKey: HQUsageNavigation.hiddenAgentsDefaultsKey), beforeStandard)

        // 2. HQResourceStore.saveInsightsRecommendationToKB discards stale failures after filter switch & localizes errors.
        let prevMode = L10n.shared.mode
        defer { L10n.shared.mode = prevMode }
        L10n.shared.mode = .zh

        let kbGate = DispatchSemaphore(value: 0)
        let store = HQResourceStore(
            read: { _ in nil },
            postAPI: { path, _ in
                if path == "/api/insights/kb" {
                    _ = kbGate.wait(timeout: .now() + 2)
                    return .response(500, Data(#"{"error":"stale failure"}"#.utf8))
                }
                return .unavailable
            }
        )
        let emptyRec = InsightsReviewRecommendation(id: "rec-empty", title: "Empty", topic: "", lesson: "", kind: "kb_rule", savedToKB: false)
        var validationError: String?
        store.saveInsightsRecommendationToKB(emptyRec, reviewID: "rev-1") { validationError = $0 }
        XCTAssertEqual(validationError, "主题和经验内容不能为空")

        let validRec = InsightsReviewRecommendation(id: "rec-1", title: "Rule", topic: "workflows", lesson: "Test carefully", kind: "kb_rule", savedToKB: false)
        let review = InsightsReviewReport(
            id: "rev-1", generatedAt: 1, days: 7, engine: "deterministic",
            sampledSessions: 1, redactedHits: 0, headline: "h",
            strengths: [], improvements: [], recommendations: [validRec]
        )
        store.setInsightsForTest(HQInsightsReport(days: 7, summary: HQInsightsSummary(sessions: 1, prompts: 1), latestReview: review))
        var staleCallbackErr: String? = "sentinel"
        store.saveInsightsRecommendationToKB(validRec, reviewID: "rev-1") { staleCallbackErr = $0 }
        // Switch filter (default insightsDays is 30 -> switch to 7) before KB request finishes -> bumps insightsGeneration.
        store.setInsightsFilters(days: 7)
        kbGate.signal()
        for _ in 0..<100 {
            if !store.savingRecommendationIDs.contains("rec-1") { break }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        XCTAssertNil(store.insightsKBError, "stale KB save failure after filter switch must be discarded")
        XCTAssertNil(staleCallbackErr)

        // 3. ScreenshotCanvas clears movingPreview when busyExporting flips true.
        let cs = CGColorSpace(name: CGColorSpace.sRGB)!
        let ctx = try XCTUnwrap(CGContext(
            data: nil, width: 100, height: 100, bitsPerComponent: 8, bytesPerRow: 0,
            space: cs, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
        ))
        let img = try XCTUnwrap(ctx.makeImage())
        let doc = ScreenshotDocument(image: img, pointSize: CGSize(width: 100, height: 100))
        let model = ScreenshotEditorModel(doc: doc, captureFile: URL(fileURLWithPath: "/tmp/c2-test.png"), target: "%1")
        let canvas = AnnotationCanvasView(model: model, displaySize: CGSize(width: 100, height: 100))
        canvas.marks.movingPreview = Annotation(.rect(CGRect(x: 10, y: 10, width: 20, height: 20)), color: .ink, width: .medium)
        XCTAssertNotNil(canvas.marks.movingPreview)
        model.busyExporting = true
        XCTAssertNil(canvas.marks.movingPreview, "busyExporting must clear movingPreview")

        // 4. PaneBrowser preserves prior watched set when poll returns nil, and updates on empty/non-empty data.
        let pbStore = PaneBrowserStore()
        pbStore.applyWatched(PaneBrowserStore.parseWatched(Data("%1\n%2\n".utf8)))
        XCTAssertEqual(pbStore.watched, ["%1", "%2"])
        pbStore.applyWatched(PaneBrowserStore.parseWatched(nil))
        XCTAssertEqual(pbStore.watched, ["%1", "%2"], "nil poll must preserve prior watched set")
        pbStore.applyWatched(PaneBrowserStore.parseWatched(Data()))
        XCTAssertEqual(pbStore.watched, [], "empty data explicitly clears watched set")

        // 5. ScreenshotAgentService readImage/writeImage round-trip cleanly and contain EINTR retry guards.
        let ioDir = FileManager.default.temporaryDirectory.appendingPathComponent("gtmux-c2-io-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: ioDir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: ioDir) }
        let ioFile = ioDir.appendingPathComponent("img.bin")
        FileManager.default.createFile(atPath: ioFile.path, contents: nil)
        let fd = open(ioFile.path, O_RDWR)
        XCTAssertGreaterThanOrEqual(fd, 0)
        defer { close(fd) }
        let sample = Data("gtmux-eintr-safe-payload".utf8)
        let budget = ScreenshotAgentBudget(end: ProcessInfo.processInfo.systemUptime + 5)
        try ScreenshotAgentService.writeImage(sample, to: fd, budget: budget)
        let roundTrip = try ScreenshotAgentService.readImage(fd, budget: budget)
        XCTAssertEqual(roundTrip, sample)

        // 6. Source-level conformance for deprecated .onChange, UI-CRAFT, sleep/wake, LocalWorkspace, EINTR, and scanSecrets.
        let pickerSrc = try readSource("macapp/Sources/GtmuxBar/ScreenshotTargetPicker.swift")
        XCTAssertFalse(pickerSrc.contains("{ _ in"), "ScreenshotTargetPicker must not use deprecated single-param onChange")

        let diagSrc = try readSource("macapp/Sources/GtmuxBar/DiagnosticsWindow.swift")
        XCTAssertTrue(diagSrc.contains(".onChange(of: problemsOnly) { _, v in"))
        XCTAssertTrue(diagSrc.contains(".padding(.horizontal, 16).padding(.vertical, 12)"))
        XCTAssertTrue(diagSrc.contains("Divider()"))

        let usageSrc = try readSource("macapp/Sources/GtmuxBar/HQUsageView.swift")
        XCTAssertTrue(usageSrc.contains(".frame(maxWidth: 960"))

        let machineSrc = try readSource("macapp/Sources/GtmuxBar/HQMachineView.swift")
        XCTAssertTrue(machineSrc.contains(".frame(maxWidth: 960"))

        let canvasSrc = try readSource("macapp/Sources/GtmuxBar/ScreenshotCanvas.swift")
        XCTAssertTrue(canvasSrc.contains("model.$busyExporting"))
        XCTAssertTrue(canvasSrc.contains("super.keyDown(with: event)"))

        let editorModelSrc = try readSource("macapp/Sources/GtmuxBar/ScreenshotEditorModel.swift")
        XCTAssertTrue(editorModelSrc.contains("Task { [weak self] in"))
        XCTAssertTrue(editorModelSrc.contains("guard !self.editingBlocked else { return }"))

        let agentSvcSrc = try readSource("macapp/Sources/GtmuxBar/ScreenshotAgentService.swift")
        XCTAssertTrue(agentSvcSrc.contains("errno == EINTR"))

        let appDelegateSrc = try readSource("macapp/Sources/GtmuxBar/AppDelegate.swift")
        XCTAssertTrue(appDelegateSrc.contains("self.usageWidgetPublisher.stop()"))
        XCTAssertTrue(appDelegateSrc.contains("self.usageWidgetPublisher.start()"))

        let localWsSrc = try readSource("macapp/Sources/GtmuxBar/LocalWorkspace.swift")
        XCTAssertTrue(localWsSrc.contains("NSApp.activate(ignoringOtherApps: true)"))
    }

    private func readSource(_ relativePath: String) throws -> String {
        let repoRoot = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent() // GtmuxBarTests
            .deletingLastPathComponent() // Tests
            .deletingLastPathComponent() // macapp
            .deletingLastPathComponent() // repo root
        let url = repoRoot.appendingPathComponent(relativePath)
        return try String(contentsOf: url, encoding: .utf8)
    }
}
