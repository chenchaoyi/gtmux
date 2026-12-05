import AppKit
import SwiftUI
import XCTest
@testable import GtmuxBar

// UCP-003: macOS menu-bar copy localization, CommandPalette errored section identity,
// share link error/scope polish, Pro paywall gate, and agent-to-agent icon lookup.
@MainActor final class UICopyPolishTests: XCTestCase {
    private func decodeAgent(_ json: String) throws -> Agent {
        try JSONDecoder().decode(Agent.self, from: Data(json.utf8))
    }

    // UCP-003
    func testCommandPaletteSeparatesErroredAndNormalIdleHeaders() throws {
        let original = L10n.shared.mode
        defer { L10n.shared.mode = original }

        let erroredIdle = try decodeAgent(#"{"pane_id":"%1","session":"api","agent":"Codex","status":"idle","error":true,"error_text":"rate limit"}"#)
        let normalIdle = try decodeAgent(#"{"pane_id":"%2","session":"web","agent":"Claude","status":"idle","error":false}"#)

        let store = AgentStore(readPoll: { _ in nil })
        store.setAgentsForTesting([erroredIdle, normalIdle])

        let model = PaletteModel(store: store)
        let view = CommandPaletteView(model: model, l10n: .shared, onJump: { _ in })
        let ids = view.items.map(\.id)

        XCTAssertTrue(ids.contains("hidle-true"))
        XCTAssertTrue(ids.contains("hidle-false"))
        XCTAssertEqual(Set(ids).count, ids.count, "Coexisting errored and normal idle sections must not collide on SwiftUI identity")

        L10n.shared.mode = .en
        XCTAssertEqual(view.sectionTitle(.idle, errored: true), "errored")
        XCTAssertEqual(view.sectionTitle(.idle, errored: false), "Idle")

        L10n.shared.mode = .zh
        XCTAssertEqual(view.sectionTitle(.idle, errored: true), "出错")
        XCTAssertEqual(view.sectionTitle(.idle, errored: false), "空闲")
    }

    // UCP-003
    func testShareLinkScopeAndPaywallGateAndSheetErrorReset() throws {
        let original = L10n.shared.mode
        defer { L10n.shared.mode = original }

        let guest = GuestLink(
            id: "g1",
            label: "Alice",
            enrolledAt: 1_000,
            viewPanes: ["%1", "%2"],
            inputPanes: ["%1"],
            expiresAt: 0)

        L10n.shared.mode = .en
        XCTAssertEqual(PreferencesView.linkScopeSummary(guest, l10n: .shared, now: 2_000), "2 View · 1 Type")

        L10n.shared.mode = .zh
        XCTAssertEqual(PreferencesView.linkScopeSummary(guest, l10n: .shared, now: 2_000), "2 可查看 · 1 可输入")

        XCTAssertFalse(PairDeviceSheet.shouldShowPaywall(preLan: true, isPro: false))
        XCTAssertTrue(PairDeviceSheet.shouldShowPaywall(preLan: false, isPro: false))
        XCTAssertFalse(PairDeviceSheet.shouldShowPaywall(preLan: false, isPro: true))

        let share = ShareStore()
        share.lastError = "stale failure from previous attempt"
        let store = AgentStore(readPoll: { _ in nil })
        let host = NSHostingView(rootView: NewShareSheet(l10n: .shared, share: share, store: store, onClose: {}))
        let window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 560, height: 360),
                              styleMask: [.borderless], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.contentView = host
        defer { window.close() }
        window.orderFront(nil)
        host.layoutSubtreeIfNeeded()
        RunLoop.main.run(until: Date().addingTimeInterval(0.05))
        XCTAssertNil(share.lastError, "Opening NewShareSheet must clear stale lastError")
    }

    // UCP-003
    func testAgentTurnIconLookupPrefersAgentIdentityOverDisplayLabel() {
        let sender = DesktopChatSender(kind: "agent", label: "Worker #2", agent: "Codex", pane: "%4")
        XCTAssertEqual(DesktopConversationTurnView.senderIconAgent(sender), "Codex")

        let labelOnly = DesktopChatSender(kind: "agent", label: "Claude", agent: "", pane: "%5")
        XCTAssertEqual(DesktopConversationTurnView.senderIconAgent(labelOnly), "Claude")
        XCTAssertEqual(DesktopConversationTurnView.senderIconAgent(nil), "Agent")

        let bubbleWithSpeaker = HQChatBubble(
            l10n: .shared,
            user: false,
            label: "Backend Worker",
            bodyText: "Finished check",
            speakerAgent: "Claude")
        XCTAssertEqual(bubbleWithSpeaker.resolvedIconAgent, "Claude")

        let bubbleFallback = HQChatBubble(
            l10n: .shared,
            user: false,
            label: "Codex",
            bodyText: "Finished check",
            speakerAgent: nil)
        XCTAssertEqual(bubbleFallback.resolvedIconAgent, "Codex")
    }

    // UCP-003
    func testLocalizedDeviceNamesKnowledgeTitlesAndWindowReopenTitles() throws {
        let original = L10n.shared.mode
        defer { L10n.shared.mode = original }

        let browser = PairedDevice(id: "b1", name: "gtmux • browser", enrolledAt: 0, lastSeen: 0, platform: "", lastIP: "")
        let terminal = PairedDevice(id: "t1", name: "terminal", enrolledAt: 0, lastSeen: 0, platform: "", lastIP: "")

        L10n.shared.mode = .en
        XCTAssertEqual(browser.displayName, "Browser")
        XCTAssertEqual(terminal.displayName, "Terminal")
        XCTAssertEqual(KnowledgeAct.retire(id: "pitfalls/x").copy(.shared).title, "Mark as no longer applicable")
        XCTAssertEqual(KnowledgeAct.feedback(url: "https://example.com").copy(.shared).title, "Feedback to gtmux")

        let suiteName = "gtmux-uicopy-\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
        defer { defaults.removePersistentDomain(forName: suiteName) }

        let whatsNewStore = WhatsNewStore(defaults: defaults, version: "0.50.0", run: { _ in (0, "", "") })
        let whatsNew = WhatsNewController(model: whatsNewStore)
        let w1 = whatsNew.show(l10n: .shared)
        defer { w1.close() }
        XCTAssertEqual(w1.title, "What's new — gtmux")

        let healthModel = EnvironmentHealth(defaults: defaults, version: "", run: { _ in (0, "", "") })
        let health = EnvironmentHealthController(model: healthModel)
        let w2 = health.show(l10n: .shared)
        defer { w2.close() }
        XCTAssertEqual(w2.title, "Environment check")

        L10n.shared.mode = .zh
        XCTAssertEqual(browser.displayName, "浏览器")
        XCTAssertEqual(terminal.displayName, "终端")
        XCTAssertEqual(whatsNew.show(l10n: .shared).title, "更新内容 — gtmux")
        XCTAssertEqual(health.show(l10n: .shared).title, "运行环境检查")
    }

    // SET-UX-003
    func testSettingsTabsUnifiedCopyAndShareMintedLinkReset() {
        let original = L10n.shared.mode
        defer { L10n.shared.mode = original }

        XCTAssertEqual(PreferencesTab.allCases, [.general, .remote, .notifications, .diagnostics])

        L10n.shared.mode = .en
        XCTAssertEqual(PreferencesTab.general.title(.shared), "General")
        XCTAssertEqual(PreferencesTab.remote.title(.shared), "Remote & Sharing")
        XCTAssertEqual(PreferencesTab.notifications.title(.shared), "Notifications")
        XCTAssertEqual(PreferencesTab.diagnostics.title(.shared), "Diagnostics")

        L10n.shared.mode = .zh
        XCTAssertEqual(PreferencesTab.general.title(.shared), "通用")
        XCTAssertEqual(PreferencesTab.remote.title(.shared), "远程与分享")
        XCTAssertEqual(PreferencesTab.notifications.title(.shared), "通知")
        XCTAssertEqual(PreferencesTab.diagnostics.title(.shared), "诊断")

        let share = ShareStore()
        share.lastMintedLink = "https://example.test/#code=ABCD-EFGH"
        share.clearLastMintedLink()
        XCTAssertNil(share.lastMintedLink)
    }
}
