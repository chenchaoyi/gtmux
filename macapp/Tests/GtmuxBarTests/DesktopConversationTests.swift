import XCTest
import AppKit
import SwiftUI
@testable import GtmuxBar

final class DesktopConversationTests: XCTestCase {
    private let agent = Agent(agent: "Codex", task: "Desktop work", source: "native", client: "chatgpt_desktop", sessionID: "desk")
    private let snapshot = #"{"turns":[{"prompt":"User request","response":"Intermediate reply","segments":[{"text":"Intermediate reply","steps":[{"title":"exec","detail":"ls"}]}]}],"dropped":2,"etag":"one"}"#
    @MainActor private func wait(_ predicate: () -> Bool) async throws {
        for _ in 0..<100 {
            if predicate() { return }
            try await Task.sleep(nanoseconds: 10_000_000)
        }
        XCTFail("Timed out waiting for read completion")
    }
    func testCLIOnlyReadsTheExactIdentity() {
        XCTAssertEqual(DesktopConversationModel.arguments(id: "desk", etag: "one"), ["transcript", "desk", "--json", "--etag", "one"])
    }
    @MainActor func testUpdatesUnchangedAndErrorsPreserveHistory() async throws {
        var calls = 0
        let content = snapshot
        let model = DesktopConversationModel(agent: agent, capture: { args in
            calls += 1
            if calls == 1 { return (0, content, "") }
            XCTAssertEqual(Array(args.suffix(2)), ["--etag", "one"])
            if calls == 2 { return (0, #"{"turns":null,"dropped":0,"unchanged":true,"etag":"one"}"#, "") }
            return (1, "", "offline")
        })
        defer { model.stop() }
        model.start(); try await wait { !model.loading }
        XCTAssertEqual(model.turns.first?.response, "Intermediate reply")
        XCTAssertEqual(model.dropped, 2)
        model.refresh(); try await Task.sleep(nanoseconds: 50_000_000)
        XCTAssertFalse(model.failed)
        XCTAssertEqual(model.dropped, 2)
        model.refresh(); try await wait { model.failed }
        XCTAssertEqual(model.turns.first?.response, "Intermediate reply")
    }
    @MainActor func testSerialReadsAndStopIgnoreLateResult() async throws {
        let began = expectation(description: "read began")
        let release = DispatchSemaphore(value: 0)
        let lock = NSLock()
        var calls = 0
        let content = snapshot
        let model = DesktopConversationModel(agent: agent, capture: { _ in
            lock.lock(); calls += 1; let n = calls; lock.unlock()
            if n == 1 { began.fulfill(); _ = release.wait(timeout: .now() + 3) }
            return (0, content, "")
        })
        defer { model.stop() }
        model.start(); await fulfillment(of: [began], timeout: 1)
        model.refresh(); model.refresh()
        XCTAssertEqual(lock.withLock { calls }, 1)
        model.stop(); release.signal()
        try await Task.sleep(nanoseconds: 50_000_000)
        XCTAssertTrue(model.turns.isEmpty)
        model.start(); try await wait { !model.turns.isEmpty }
        XCTAssertEqual(lock.withLock { calls }, 2)
    }
    @MainActor func testInactiveReaderAndBilingualLayout() throws {
        let model = DesktopConversationModel(agent: agent, active: { false }, capture: { _ in XCTFail("Inactive read"); return (1, "", "") })
        model.start(); model.refresh(); model.stop()
        let old = L10n.shared.mode; defer { L10n.shared.mode = old }
        model.loading = false
        model.turns = try JSONDecoder().decode(DesktopChatSnapshot.self, from: Data(snapshot.utf8)).turns ?? []
        for mode in [LangMode.en, .zh] {
            L10n.shared.mode = mode
            for dark in [false, true] {
                let host = NSHostingView(rootView: DesktopConversationView(model: model, l10n: .shared).environment(\.colorScheme, dark ? .dark : .light))
                let window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 760, height: 640), styleMask: [.titled], backing: .buffered, defer: false)
                window.isReleasedWhenClosed = false; window.contentView = host
                host.layoutSubtreeIfNeeded()
                XCTAssertEqual(host.bounds.width, 760, accuracy: 1)
                XCTAssertEqual(host.bounds.height, 640, accuracy: 1)
                if let dir = ProcessInfo.processInfo.environment["GTMUX_DESKTOP_SNAPSHOT_DIR"], let rep = host.bitmapImageRepForCachingDisplay(in: host.bounds) {
                    host.cacheDisplay(in: host.bounds, to: rep)
                    try rep.representation(using: .png, properties: [:])?.write(to: URL(fileURLWithPath: dir).appendingPathComponent("desktop-\(mode == .zh ? "zh" : "en")-\(dark ? "dark" : "light").png"))
                }
                window.close()
            }
        }
    }

    @MainActor func testMWU001_PollingStateCadenceNotificationsAndObserverCleanup() async throws {
        // Pure polling-state evaluation across visibility/occlusion/app-active states.
        XCTAssertEqual(DesktopConversationPollingState.evaluate(isVisible: true, isMiniaturized: false, isOccluded: false, appIsActive: true), .active)
        XCTAssertEqual(DesktopConversationPollingState.evaluate(isVisible: true, isMiniaturized: false, isOccluded: false, appIsActive: false), .visibleInactive)
        XCTAssertEqual(DesktopConversationPollingState.evaluate(isVisible: false, isMiniaturized: false, isOccluded: false, appIsActive: true), .paused)
        XCTAssertEqual(DesktopConversationPollingState.evaluate(isVisible: true, isMiniaturized: true, isOccluded: false, appIsActive: true), .paused)
        XCTAssertEqual(DesktopConversationPollingState.evaluate(isVisible: true, isMiniaturized: false, isOccluded: true, appIsActive: true), .paused)
        XCTAssertEqual(DesktopConversationPollingState.from(window: nil, appIsActive: true), .paused)
        XCTAssertEqual(DesktopConversationPollingState.active.interval, 2)
        XCTAssertEqual(DesktopConversationPollingState.visibleInactive.interval, 6)
        XCTAssertNil(DesktopConversationPollingState.paused.interval)

        let center = NotificationCenter()
        let window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 400, height: 300),
                              styleMask: [.titled], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        defer { window.close() }

        var state: DesktopConversationPollingState = .active
        var scheduled: [(interval: TimeInterval, item: DispatchWorkItem)] = []
        let lock = NSLock()
        var calls = 0
        let content = snapshot

        let model = DesktopConversationModel(
            agent: agent,
            pollingState: { state },
            notificationCenter: center,
            scheduleWork: { interval, item in
                scheduled.append((interval, item))
            },
            capture: { _ in
                lock.withLock { calls += 1 }
                return (0, content, "")
            }
        )
        model.attachWindow(window)
        defer { model.stop() }

        // Active window starts at 2s cadence and registers all 5 visibility observers.
        model.start()
        try await wait { lock.withLock { calls } == 1 && scheduled.count == 1 }
        XCTAssertEqual(model.activeObserverCountForTesting, 5)
        XCTAssertEqual(model.scheduledInterval, 2)
        XCTAssertEqual(scheduled.last?.interval, 2)
        XCTAssertFalse(model.pollingPaused)

        // Switching to another app while window stays visible slows cadence to 6s without an extra immediate fetch.
        let firstWork = scheduled[0].item
        state = .visibleInactive
        center.post(name: NSApplication.didResignActiveNotification, object: nil)
        XCTAssertTrue(firstWork.isCancelled)
        XCTAssertEqual(lock.withLock { calls }, 1)
        XCTAssertEqual(model.scheduledInterval, 6)
        XCTAssertEqual(scheduled.count, 2)
        XCTAssertEqual(scheduled.last?.interval, 6)

        // Firing the 6s timer fetches an update and re-arms at 6s.
        scheduled.last?.item.perform()
        try await wait { lock.withLock { calls } == 2 && scheduled.count == 3 }
        XCTAssertEqual(model.scheduledInterval, 6)
        XCTAssertEqual(scheduled.last?.interval, 6)

        // Occluding the window cancels pending timers and pauses polling completely.
        let inactiveWork = scheduled[2].item
        state = .paused
        center.post(name: NSWindow.didChangeOcclusionStateNotification, object: window)
        XCTAssertTrue(inactiveWork.isCancelled)
        XCTAssertTrue(model.pollingPaused)
        XCTAssertNil(model.scheduledInterval)
        model.refresh()
        try await Task.sleep(nanoseconds: 30_000_000)
        XCTAssertEqual(lock.withLock { calls }, 2)

        // Un-occluding in split-screen resumes promptly at 6s cadence.
        state = .visibleInactive
        center.post(name: NSWindow.didChangeOcclusionStateNotification, object: window)
        try await wait { lock.withLock { calls } == 3 && scheduled.count == 4 }
        XCTAssertFalse(model.pollingPaused)
        XCTAssertEqual(model.scheduledInterval, 6)

        // Returning app focus fetches promptly and restores 2s cadence.
        state = .active
        center.post(name: NSApplication.didBecomeActiveNotification, object: nil)
        try await wait { lock.withLock { calls } == 4 && scheduled.count == 5 }
        XCTAssertEqual(model.scheduledInterval, 2)

        // Miniaturizing pauses polling; deminiaturizing resumes immediately.
        state = .paused
        center.post(name: NSWindow.didMiniaturizeNotification, object: window)
        XCTAssertTrue(model.pollingPaused)
        XCTAssertNil(model.scheduledInterval)
        state = .active
        center.post(name: NSWindow.didDeminiaturizeNotification, object: window)
        try await wait { lock.withLock { calls } == 5 && scheduled.count == 6 }
        XCTAssertEqual(model.scheduledInterval, 2)

        // stop() unregisters every observer so subsequent notifications are ignored.
        model.stop()
        XCTAssertEqual(model.activeObserverCountForTesting, 0)
        center.post(name: NSApplication.didBecomeActiveNotification, object: nil)
        center.post(name: NSWindow.didChangeOcclusionStateNotification, object: window)
        try await Task.sleep(nanoseconds: 30_000_000)
        XCTAssertEqual(lock.withLock { calls }, 5)

        // Verify zero retain cycles when a running model is released without calling stop().
        weak var weakModel: DesktopConversationModel?
        do {
            let ephemeral = DesktopConversationModel(
                agent: agent,
                pollingState: { .paused },
                notificationCenter: center,
                scheduleWork: { _, _ in },
                capture: { _ in (0, content, "") }
            )
            ephemeral.attachWindow(window)
            ephemeral.start()
            XCTAssertEqual(ephemeral.activeObserverCountForTesting, 5)
            weakModel = ephemeral
        }
        XCTAssertNil(weakModel, "DesktopConversationModel must deallocate cleanly without retain cycles")
        center.post(name: NSWindow.didChangeOcclusionStateNotification, object: window)
    }
}
