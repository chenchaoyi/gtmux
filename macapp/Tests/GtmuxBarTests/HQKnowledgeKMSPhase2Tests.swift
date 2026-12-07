import XCTest
@testable import GtmuxBar

final class HQKnowledgeKMSPhase2Tests: XCTestCase {
    private func makeEntry(
        id: String,
        status: String? = nil,
        sensitive: Bool = false,
        promotedAt: Int64? = nil,
        landedAt: Int64? = nil,
        audience: String? = nil
    ) -> KBEntry {
        KBEntry(
            id: id,
            topic: "pitfalls",
            title: "Entry \(id)",
            at: 1_700_000_000,
            promotedAt: promotedAt,
            landedAt: landedAt,
            promoteWhy: nil,
            promoteTarget: nil,
            landedRef: nil,
            body: "Body",
            audience: audience,
            status: status,
            sensitive: sensitive
        )
    }

    func testKBP2004CLIVerbsForCaptureConfirmSyncAndPromoteSequence() {
        XCTAssertEqual(
            KnowledgeAct.capture(topic: "pitfalls", lesson: "Always pass -- before text").argv(reason: ""),
            ["capture", "--", "Always pass -- before text", "@pitfalls"]
        )
        XCTAssertEqual(
            KnowledgeAct.confirm(id: "pitfalls/check-env").argv(reason: ""),
            ["knowledge", "confirm", "pitfalls/check-env"]
        )
        XCTAssertEqual(
            KnowledgeAct.sync.argv(reason: ""),
            ["knowledge", "sync"]
        )
        XCTAssertEqual(
            KnowledgeAct.dismiss(key: "pitfalls/lead-1").argv(reason: "duplicate"),
            ["knowledge", "dismiss", "--capture", "pitfalls/lead-1", "--why", "duplicate"]
        )

        // 1-step promote + carry emits promote followed by land (carry).
        let carrySeq = knowledgePromoteArgvs(
            id: "pitfalls/check-env",
            audience: "machine",
            reason: "keeps recurring",
            carryNow: true
        )
        XCTAssertEqual(carrySeq, [
            ["knowledge", "promote", "pitfalls/check-env", "--why", "keeps recurring", "--for", "machine"],
            ["knowledge", "land", "pitfalls/check-env"],
        ])

        // Product feedback (everyone) never auto-carries.
        let feedbackSeq = knowledgePromoteArgvs(
            id: "pitfalls/check-env",
            audience: "everyone",
            reason: "upstream issue",
            carryNow: true
        )
        XCTAssertEqual(feedbackSeq, [
            ["knowledge", "promote", "pitfalls/check-env", "--why", "upstream issue", "--for", "everyone"],
        ])

        // Deferred promote omits carry step.
        let deferredSeq = knowledgePromoteArgvs(
            id: "pitfalls/check-env",
            audience: "hq",
            reason: "review later",
            carryNow: false
        )
        XCTAssertEqual(deferredSeq, [
            ["knowledge", "promote", "pitfalls/check-env", "--why", "review later", "--for", "hq"],
        ])
    }

    func testKBP2004HypothesisOffersConfirmAndSensitiveRestrictsAudienceToHQ() {
        let hypo = makeEntry(id: "pitfalls/unverified", status: "hypothesis")
        let acts = knowledgeActs(for: hypo)
        XCTAssertEqual(acts.first, .confirm(id: "pitfalls/unverified"))
        XCTAssertFalse(KnowledgeAct.confirm(id: "pitfalls/unverified").needsReason)
        XCTAssertFalse(KnowledgeAct.confirm(id: "pitfalls/unverified").removes)
        XCTAssertFalse(KnowledgeAct.sync.needsReason)
        XCTAssertFalse(KnowledgeAct.capture(topic: "pitfalls", lesson: "x").needsReason)

        let sensitive = makeEntry(id: "accounts/token", sensitive: true)
        XCTAssertEqual(allowedKnowledgeAudiences(for: sensitive), [.hq])

        let normal = makeEntry(id: "pitfalls/normal", sensitive: false)
        XCTAssertEqual(allowedKnowledgeAudiences(for: normal), KnowledgeAudience.allCases)

        // Bilingual copy present for new Phase 2 acts.
        let l10n = L10n.shared
        for act in [KnowledgeAct.confirm(id: "a"), .sync, .capture(topic: "pitfalls", lesson: "x")] {
            let c = act.copy(l10n)
            XCTAssertFalse(c.button.isEmpty)
            XCTAssertFalse(c.title.isEmpty)
            XCTAssertFalse(c.hint.isEmpty)
            XCTAssertTrue(c.field.isEmpty)
        }
    }
}
