import SwiftUI
import XCTest
@testable import GtmuxBar

final class HQKnowledgeHumanFriendlyTests: XCTestCase {
    private func makeEntry(
        id: String,
        topic: String = "pitfalls",
        title: String = "Entry title",
        body: String? = nil,
        sensitive: Bool? = nil,
        audience: String? = nil,
        promotedAt: Int64? = nil,
        landedAt: Int64? = nil
    ) -> KBEntry {
        KBEntry(
            id: id,
            topic: topic,
            title: title,
            at: 1_700_000_000,
            promotedAt: promotedAt,
            landedAt: landedAt,
            promoteWhy: nil,
            promoteTarget: nil,
            landedRef: nil,
            body: body,
            audience: audience,
            sensitive: sensitive
        )
    }

    func testKBHF001ReadingSplitExtractsTakeawaysAndFoldsEvidenceWithoutLosingCharacters() {
        let incident = "2026-09-28 在 PR #1215 排查了多次超时问题，原因是后台任务在切换泳道时没有刷新缓存，导致旧版本配置在重试窗口内反复命中并触发告警。为了避免后续排障被长日志干扰，这里保留当时的背景上下文。"
        let rule1 = "通用判据：凡涉及跨泳道配置切换，必须先清空旧上下文缓存再发起探测。"
        let rule2 = "新增通用判据：跨端 UI 变更必须同步核对 EN/ZH 文案与暗色主题对比度。"
        let addendum = "2026-10-10 新增：v1.0.56 在另一台机器再次复现类似问题。"
        let provenance = "出处：events seq 1234 / PR #1215"
        let source = [incident, rule1, rule2, addendum, provenance].joined(separator: "\n\n")

        let sections = KBReadingSections.split(source)
        XCTAssertEqual(sections.takeaways, [rule1, rule2])
        XCTAssertTrue(sections.body.contains("PR #1215"))
        XCTAssertFalse(sections.body.contains("通用判据："))
        XCTAssertTrue(sections.history.contains("2026-10-10 新增"))
        XCTAssertTrue(sections.history.contains("出处：events seq 1234"))
        XCTAssertEqual(sections.historyCount, 2)

        // Zero character loss: every non-whitespace token survives verbatim across the 3 slices.
        let combined = sections.takeaways.joined(separator: " ") + " " + sections.body + " " + sections.history
        for needle in [incident, rule1, rule2, addendum, provenance] {
            XCTAssertTrue(combined.contains(needle), "missing exact source slice: \(needle)")
        }
    }

    func testKBHF001ReadingSplitSupportsExplicitHeadingsAndProtectsFencesLinksAndComments() {
        // Explicit ## Evidence & history heading + ## Core rules heading
        let structured = """
        ## Core rules
        - Always pass `--body-file` for multiline PR descriptions.
        - Never run destructive commands through interactive aliases.

        Background narrative explaining why the shell alias broke automated cleanup in CI runners and local non-interactive agent sessions across macOS.

        ## Evidence & history
        - 2026-09-28: PR #1215 fixed alias handling.
        - 2026-10-10: Verified on macOS 15.
        """
        let s1 = KBReadingSections.split(structured)
        XCTAssertEqual(s1.takeaways.count, 1)
        XCTAssertTrue(s1.takeaways[0].contains("Always pass `--body-file`"))
        XCTAssertTrue(s1.body.contains("Background narrative"))
        XCTAssertTrue(s1.history.hasPrefix("## Evidence & history"))
        XCTAssertGreaterThanOrEqual(s1.historyCount, 1)

        // Fenced code blocks must never trigger history or takeaway splitting.
        let fenced = """
        Keep scripts idempotent.

        ```md
        ## Evidence & history
        Rule: example inside code fence
        ```

        ## 证据与历史
        2026-10-11 实际证据。
        """
        let s2 = KBReadingSections.split(fenced)
        XCTAssertTrue(s2.takeaways.isEmpty)
        XCTAssertTrue(s2.body.contains("Rule: example inside code fence"))
        XCTAssertTrue(s2.history.hasPrefix("## 证据与历史"))

        // Reference-style links and HTML comments keep single Markdown scope untouched.
        let withRef = "Read [the doc][r].\n\n## History\nOld.\n\n[r]: https://example.invalid"
        let sRef = KBReadingSections.split(withRef)
        XCTAssertEqual(sRef, KBReadingSections(takeaways: [], body: withRef, history: "", historyCount: 0))

        let withComment = "Advice.\n\n<!-- hidden\n## History\n-->\n\n## 历史记录\nOld."
        let sComment = KBReadingSections.split(withComment)
        XCTAssertEqual(sComment, KBReadingSections(takeaways: [], body: withComment, history: "", historyCount: 0))

        // Peer heading after History keeps whole body visible.
        let peerAfterHistory = "Intro.\n\n## History\nOld.\n\n## Current rules\nMust stay visible."
        let sPeer = KBReadingSections.split(peerAfterHistory)
        XCTAssertEqual(sPeer, KBReadingSections(takeaways: [], body: peerAfterHistory, history: "", historyCount: 0))
    }

    func testKBHF001StandingRuleScopesExcludeEveryoneAndOptionalNotesSupplyDefaultReasons() {
        let normal = makeEntry(id: "pitfalls/x", sensitive: false)
        let sensitive = makeEntry(id: "accounts/secret", sensitive: true)

        XCTAssertEqual(standingRuleAudiences(for: normal), [.hq, .machine, .repo])
        XCTAssertFalse(standingRuleAudiences(for: normal).contains(.everyone))
        XCTAssertEqual(standingRuleAudiences(for: sensitive), [.hq])

        // Optional-note acts never block confirmation; only .land requires explicit --ref.
        XCTAssertFalse(KnowledgeAct.promote(id: "a", audience: "hq").requiresExplicitReason)
        XCTAssertFalse(KnowledgeAct.promote(id: "a", audience: "everyone").requiresExplicitReason)
        XCTAssertFalse(KnowledgeAct.retire(id: "a").requiresExplicitReason)
        XCTAssertFalse(KnowledgeAct.withdraw(id: "a").requiresExplicitReason)
        XCTAssertFalse(KnowledgeAct.dismiss(key: "a").requiresExplicitReason)
        XCTAssertTrue(KnowledgeAct.land(id: "a").requiresExplicitReason)

        // Blank notes resolve to clean non-empty audit reasons; explicit notes win verbatim.
        XCTAssertEqual(KnowledgeAct.promote(id: "a", audience: "hq").effectiveReason(from: "   "), "Applied as standing rule")
        XCTAssertEqual(KnowledgeAct.promote(id: "a", audience: "everyone").effectiveReason(from: ""), "Prepared gtmux product feedback")
        XCTAssertEqual(KnowledgeAct.retire(id: "a").effectiveReason(from: ""), "Retired as no longer applicable")
        XCTAssertEqual(KnowledgeAct.withdraw(id: "a").effectiveReason(from: ""), "Withdrawn pending rule")
        XCTAssertEqual(KnowledgeAct.dismiss(key: "a").effectiveReason(from: ""), "Dismissed captured note")
        XCTAssertEqual(KnowledgeAct.retire(id: "a").effectiveReason(from: "fixed in v1.0.248"), "fixed in v1.0.248")

        // Separated product feedback copy stays distinct from standing-rule copy.
        let l10n = L10n.shared
        let prev = l10n.mode
        defer { l10n.mode = prev }
        for mode in [LangMode.en, LangMode.zh] {
            l10n.mode = mode
            let ruleCopy = KnowledgeAct.promote(id: "a", audience: "").copy(l10n)
            let fbCopy = KnowledgeAct.promote(id: "a", audience: "everyone").copy(l10n)
            XCTAssertNotEqual(ruleCopy.title, fbCopy.title)
            XCTAssertNotEqual(ruleCopy.button, fbCopy.button)
            for scope in KnowledgeAudience.standingScopes {
                XCTAssertFalse(scope.cardTitle(l10n).isEmpty)
                XCTAssertFalse(scope.cardSubtitle(l10n).isEmpty)
            }
        }
    }

    func testKBHF001PreviewSnippetMasksSensitiveEntriesAndPrefersTakeaway() {
        let l10n = L10n.shared
        let prev = l10n.mode
        defer { l10n.mode = prev }

        let secret = makeEntry(id: "accounts/token", title: "Prod token", body: "TOP_SECRET_VALUE_999", sensitive: true)
        l10n.mode = .zh
        XCTAssertEqual(secret.previewSnippet(lang: "zh", l10n: l10n), "本机加密条目")
        XCTAssertFalse(secret.previewSnippet(lang: "zh", l10n: l10n).contains("TOP_SECRET"))
        l10n.mode = .en
        XCTAssertEqual(secret.previewSnippet(lang: "en", l10n: l10n), "Encrypted on this Mac")
        XCTAssertFalse(secret.previewSnippet(lang: "en", l10n: l10n).contains("TOP_SECRET"))

        let longBody = "2026-09-28 background incident log that is long enough to bury the reusable rule in the middle of the entry.\n\n通用判据：始终使用 `/bin/rm` 避开交互式别名。\n\n出处：PR #1215"
        let normal = makeEntry(id: "pitfalls/alias", title: "Alias pitfall", body: longBody, sensitive: false)
        let snip = normal.previewSnippet(lang: "zh", l10n: l10n)
        XCTAssertTrue(snip.contains("通用判据：始终使用 /bin/rm"))

        // Refine prompt mentions entry ID and 2-part structure in both languages.
        l10n.mode = .zh
        let zhPrompt = knowledgeRefinePrompt(entryID: "pitfalls/alias", title: "Alias pitfall", l10n: l10n)
        XCTAssertTrue(zhPrompt.contains("pitfalls/alias"))
        XCTAssertTrue(zhPrompt.contains("## 证据与历史"))
        l10n.mode = .en
        let enPrompt = knowledgeRefinePrompt(entryID: "pitfalls/alias", title: "Alias pitfall", l10n: l10n)
        XCTAssertTrue(enPrompt.contains("pitfalls/alias"))
        XCTAssertTrue(enPrompt.contains("## Evidence & history"))
    }
}
