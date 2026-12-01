import SwiftUI
import XCTest

@testable import GtmuxBar

final class HQMatterBriefingTests: XCTestCase {
    private var savedMode: LangMode = .system

    override func setUp() {
        super.setUp()
        savedMode = L10n.shared.mode
    }

    override func tearDown() {
        L10n.shared.mode = savedMode
        super.tearDown()
    }

    private func makeL10n(_ lang: String) -> L10n {
        let l = L10n.shared
        l.mode = lang == "zh" ? .zh : .en
        return l
    }

    func testStaleAndActiveBriefingPresentationInBothLanguages() {
        let now: Int64 = 2_000_000
        let staleMatter: HQMatter = choiceDecode(
            #"{"id":"stale-1","title":"Fix 12 findings","state":"open","assessment":"Ten code fixes merged; D11 waiting on review.","created_at":1000,"updated_at":1395200,"revision":4,"participants":[]}"#
        )
        let staleBriefing: HQMatterBriefing = choiceDecode(
            #"{"health":"stale","stale":true,"last_activity_at":1395200,"idle_seconds":604800,"active_session_count":0,"working_session_count":0,"waiting_session_count":0,"live_sessions_known":true,"human_action_needed":true,"summary":"Ten code fixes merged; D11 waiting on review.","summary_kind":"assessment","next_step":"Check D11 review state"}"#
        )

        let zh = makeL10n("zh")
        let zhStale = HQMatterBriefingPresentation.summarize(
            matter: staleMatter, briefing: staleBriefing, liveWorkers: [], sourcesKnown: true, now: now, l10n: zh)
        XCTAssertTrue(zhStale.isStale)
        XCTAssertTrue(zhStale.humanActionNeeded)
        XCTAssertTrue(zhStale.statusLine.contains("7 天无更新"), zhStale.statusLine)
        XCTAssertTrue(zhStale.statusLine.contains("无活跃会话"), zhStale.statusLine)
        XCTAssertEqual(zhStale.summaryText, "Ten code fixes merged; D11 waiting on review.")
        XCTAssertEqual(zhStale.nextStep, "Check D11 review state")

        let en = makeL10n("en")
        let enStale = HQMatterBriefingPresentation.summarize(
            matter: staleMatter, briefing: staleBriefing, liveWorkers: [], sourcesKnown: true, now: now, l10n: en)
        XCTAssertTrue(enStale.statusLine.contains("No updates for 7d"), enStale.statusLine)
        XCTAssertTrue(enStale.statusLine.contains("No active sessions"), enStale.statusLine)

        let activeBriefing: HQMatterBriefing = choiceDecode(
            #"{"health":"active","stale":false,"last_activity_at":1999880,"idle_seconds":120,"active_session_count":1,"working_session_count":1,"waiting_session_count":0,"live_sessions_known":true,"human_action_needed":false,"summary":"Worker is running integration tests.","summary_kind":"assessment"}"#
        )
        let zhActive = HQMatterBriefingPresentation.summarize(
            matter: staleMatter, briefing: activeBriefing, liveWorkers: [], sourcesKnown: true, now: now, l10n: makeL10n("zh"))
        XCTAssertFalse(zhActive.isStale)
        XCTAssertTrue(zhActive.isActive)
        XCTAssertFalse(zhActive.humanActionNeeded)
        XCTAssertTrue(zhActive.statusLine.contains("1 个会话工作中"), zhActive.statusLine)
        XCTAssertTrue(zhActive.statusLine.contains("2 分钟前更新"), zhActive.statusLine)
    }

    func testDecisionStatusResolutionUsesCoreAnnotationAndFallback() {
        let matter: HQMatter = choiceDecode(
            #"{"id":"m1","title":"Goal","state":"open","created_at":100,"updated_at":400,"revision":3,"participants":[]}"#
        )
        let explicitWithdrawn: HQWorkspaceMessage = choiceDecode(
            #"{"id":"dec-1","matter_id":"m1","speaker":"hq","kind":"decision","body":"Run extra CI?","at":200,"seq":2,"decision_status":"withdrawn","resolved_by":"hq-clear-1","resolved_at":300}"#
        )
        let fallbackAnswered: HQWorkspaceMessage = choiceDecode(
            #"{"id":"dec-2","matter_id":"m1","speaker":"hq","kind":"decision","body":"Use canary?","at":250,"seq":3}"#
        )
        let userReply: HQWorkspaceMessage = choiceDecode(
            #"{"id":"u-2","matter_id":"m1","speaker":"user","kind":"instruction","body":"Canary","at":260,"seq":4,"reply_to":"dec-2","delivery":"delivered"}"#
        )
        let ordinary: HQWorkspaceMessage = choiceDecode(
            #"{"id":"p-1","matter_id":"m1","speaker":"hq","kind":"progress","body":"Working","at":350,"seq":5}"#
        )

        XCTAssertEqual(
            HQMatterBriefingPresentation.resolveDecisionStatus(explicitWithdrawn, matter: matter, messages: [explicitWithdrawn]),
            "withdrawn")
        XCTAssertEqual(
            HQMatterBriefingPresentation.resolveDecisionStatus(fallbackAnswered, matter: matter, messages: [fallbackAnswered, userReply]),
            "answered")
        XCTAssertNil(
            HQMatterBriefingPresentation.resolveDecisionStatus(ordinary, matter: matter, messages: [ordinary]))

        let zh = makeL10n("zh")
        XCTAssertEqual(HQMatterBriefingPresentation.decisionBadge("withdrawn", l10n: zh), "已撤回")
        XCTAssertEqual(HQMatterBriefingPresentation.decisionBadge("answered", l10n: zh), "已答复")
        XCTAssertEqual(HQMatterBriefingPresentation.decisionBadge("superseded", l10n: zh), "已处理")
        XCTAssertNil(HQMatterBriefingPresentation.decisionBadge("active", l10n: zh))
    }

    @MainActor func testStatusCheckAndGuidancePreserveUnsentDraft() async throws {
        let fake = ChoiceFixture()
        fake.replace { snapshot in
            snapshot.matters = [
                choiceDecode(
                    #"{"id":"open-matter","title":"Audit findings","state":"open","assessment":"Waiting on verification.","created_at":100,"updated_at":100,"revision":2,"participants":[]}"#
                )
            ]
        }
        let store = HQWorkspaceStore(client: fake, resources: HQResourceStore(read: { _ in nil }))
        store.refresh()
        try await HQChoiceTestSupport.waitUntil { !store.loading }
        store.select(.matter("open-matter"))
        try await HQChoiceTestSupport.waitUntil { !store.loading }

        store.draft = "My unrelated draft text"
        let focusBefore = store.composerFocusSerial
        store.focusComposerForGuidance()
        XCTAssertEqual(store.composerFocusSerial, focusBefore + 1)
        XCTAssertEqual(store.draft, "My unrelated draft text")

        let matter = try XCTUnwrap(store.currentMatter)
        store.requestStatusCheck(for: matter, zh: false)
        try await HQChoiceTestSupport.waitUntil { !store.acting && !fake.actions.isEmpty }
        XCTAssertEqual(store.draft, "My unrelated draft text", "status check must preserve unsent user draft")
        let sent = try XCTUnwrap(fake.actions.last)
        XCTAssertEqual(sent.op, "send")
        XCTAssertEqual(sent.matter, "open-matter")
        XCTAssertTrue(sent.body?.contains("Audit findings") == true)
    }

    @MainActor func testBriefingCardAndActionBarRenderForActiveAndClosedMatters() {
        let en = makeL10n("en")
        let openMatter: HQMatter = choiceDecode(
            #"{"id":"m-open","title":"Open goal","state":"open","assessment":"Progress recorded.","created_at":100,"updated_at":100,"revision":1,"participants":[]}"#
        )
        let closedMatter: HQMatter = choiceDecode(
            #"{"id":"m-closed","title":"Closed goal","state":"closed","assessment":"Done.","created_at":100,"updated_at":100,"revision":2,"participants":[]}"#
        )
        let openSummary = HQMatterBriefingPresentation.summarize(
            matter: openMatter, briefing: nil, liveWorkers: [], sourcesKnown: true, now: 100 + 72 * 3600, l10n: en)
        let openCard = ImageRenderer(
            content: VStack(alignment: .leading, spacing: 8) {
                HQMatterBriefingCard(l10n: en, matter: openMatter, summary: openSummary)
                HQMatterActionBar(
                    l10n: en, matter: openMatter, acting: false,
                    onCheckStatus: {}, onAddGuidance: {}, onRequestComplete: {}, onRequestClose: {}, onReopen: {})
            }.frame(width: 520))
        XCTAssertNotNil(openCard.nsImage)

        let closedSummary = HQMatterBriefingPresentation.summarize(
            matter: closedMatter, briefing: nil, liveWorkers: [], sourcesKnown: true, now: 100 + 72 * 3600, l10n: en)
        XCTAssertEqual(closedSummary.health, "terminal")
        XCTAssertFalse(closedSummary.isStale)
        let closedBar = ImageRenderer(
            content: HQMatterActionBar(
                l10n: en, matter: closedMatter, acting: false,
                onCheckStatus: {}, onAddGuidance: {}, onRequestComplete: {}, onRequestClose: {}, onReopen: {}
            ).frame(width: 520))
        XCTAssertNotNil(closedBar.nsImage)
    }
}
