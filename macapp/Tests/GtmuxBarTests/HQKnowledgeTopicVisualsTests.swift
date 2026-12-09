import AppKit
import SwiftUI
import XCTest
@testable import GtmuxBar

final class HQKnowledgeTopicVisualsTests: XCTestCase {
    func testKBTV001CustomTopicSlugHumanizationAndBuiltinTranslations() {
        let mode = L10n.shared.mode
        defer { L10n.shared.mode = mode }

        L10n.shared.mode = .en
        XCTAssertEqual(knowledgeTopic("corrections", L10n.shared), "Corrections")
        XCTAssertEqual(knowledgeTopic("pitfalls", L10n.shared), "Common pitfalls")
        XCTAssertEqual(knowledgeTopic("workflows", L10n.shared), "Workflows")
        XCTAssertEqual(knowledgeTopic("best-practices", L10n.shared), "Working principles")
        XCTAssertEqual(knowledgeTopic("environment", L10n.shared), "Computer environment")
        XCTAssertEqual(knowledgeTopic("accounts", L10n.shared), "Accounts and services")
        XCTAssertEqual(knowledgeTopic("agent-reliability", L10n.shared), "Agent reliability")
        XCTAssertEqual(knowledgeTopic("my__custom_topic", L10n.shared), "My custom topic")
        XCTAssertEqual(knowledgeTopic("---", L10n.shared), "---")

        L10n.shared.mode = .zh
        XCTAssertEqual(knowledgeTopic("corrections", L10n.shared), "纠正记录")
        XCTAssertEqual(knowledgeTopic("pitfalls", L10n.shared), "避坑提醒")
        XCTAssertEqual(knowledgeTopic("workflows", L10n.shared), "操作流程")
        XCTAssertEqual(knowledgeTopic("best-practices", L10n.shared), "做事原则")
        XCTAssertEqual(knowledgeTopic("environment", L10n.shared), "本机环境")
        XCTAssertEqual(knowledgeTopic("accounts", L10n.shared), "账号与服务")
        XCTAssertEqual(knowledgeTopic("agent-reliability", L10n.shared), "Agent reliability")
    }

    func testKBTV001TopicVisualSymbolsAndNonCollidingPalette() {
        let expectedSymbols: [(String, String)] = [
            ("corrections", "arrow.uturn.backward.circle"),
            ("pitfalls", "exclamationmark.triangle"),
            ("workflows", "list.bullet.rectangle"),
            ("best-practices", "checkmark.seal"),
            ("environment", "desktopcomputer"),
            ("accounts", "key"),
            ("agent-reliability", "tag"),
        ]
        // DESIGN §9 reserved agent status / modifier hexes must never be reused by topic tints.
        let statusHexes: Set<UInt32> = [0xEF4444, 0x06B6D4, 0x22C55E, 0xF59E0B]
        for (topic, symbol) in expectedSymbols {
            let v = knowledgeTopicVisual(topic)
            XCTAssertEqual(v.symbolName, symbol, "unexpected symbol for \(topic)")
            XCTAssertFalse(statusHexes.contains(v.lightInkHex), "\(topic) light tint collides with status color")
            XCTAssertFalse(statusHexes.contains(v.darkInkHex), "\(topic) dark tint collides with status color")
        }
    }

    func testKBTV001StandingRulesExplanationCopyInENAndZH() {
        let mode = L10n.shared.mode
        defer { L10n.shared.mode = mode }

        L10n.shared.mode = .en
        XCTAssertEqual(
            standingRulesExplanation(L10n.shared),
            "Promoted into HQ or local agent instruction files and loaded automatically in every new session. All other knowledge stays in the library for HQ to look up on demand."
        )

        L10n.shared.mode = .zh
        XCTAssertEqual(
            standingRulesExplanation(L10n.shared),
            "已提升并写入 HQ 或本机 Agent 指令文件，每次新会话自动生效；其余知识保留在库中，由 HQ 按需检索参考。"
        )
    }

    @MainActor func testKBTV001TopicBadgeAndStandingRulesBannerRenderCleanly() throws {
        let mode = L10n.shared.mode
        defer { L10n.shared.mode = mode }

        for lang in [LangMode.en, .zh] {
            L10n.shared.mode = lang
            for scheme in [ColorScheme.light, .dark] {
                let p = Theme.Palette.of(scheme)
                let badge = KBTopicBadge(topic: "agent-reliability", l10n: L10n.shared, scheme: scheme)
                    .padding(4)
                    .environment(\.colorScheme, scheme)
                let badgeRenderer = ImageRenderer(content: badge)
                badgeRenderer.scale = 1
                let badgeImage = try XCTUnwrap(badgeRenderer.nsImage)
                XCTAssertGreaterThan(badgeImage.size.width, 40)
                XCTAssertGreaterThan(badgeImage.size.height, 14)

                let banner = HQStandingRulesBanner(l10n: L10n.shared, p: p)
                    .frame(width: 276)
                    .environment(\.colorScheme, scheme)
                let bannerRenderer = ImageRenderer(content: banner)
                bannerRenderer.scale = 1
                let bannerImage = try XCTUnwrap(bannerRenderer.nsImage)
                XCTAssertEqual(bannerImage.size.width, 276, accuracy: 1)
                XCTAssertGreaterThan(bannerImage.size.height, 30)
            }
        }
    }
}
