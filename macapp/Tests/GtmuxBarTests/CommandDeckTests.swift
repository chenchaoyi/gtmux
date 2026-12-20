import AppKit
import SwiftUI
import XCTest
@testable import GtmuxBar

// MCD-001..MCD-006: Responsive Dual-Pane Mac Command Deck layout, menubar-aligned ordering,
// HQ Attention (Blocking + Proposals), Needs review parity, smart initial focus, scope slicing,
// section jump, full keyboard routing, Chinese Pinyin search, digest decoding, and MRU switch.
@MainActor final class CommandDeckTests: XCTestCase {
    private func decodeAgent(_ json: String) throws -> Agent {
        try JSONDecoder().decode(Agent.self, from: Data(json.utf8))
    }

    private func makeHQSnapshotJSON() -> String {
        #"""
        {
          "schema": 1,
          "revision": 7,
          "matters": [
            {
              "id": "m-block-1",
              "title": "确认发布签名策略",
              "state": "needs-input",
              "assessment": "Android keystore rotation requires confirmation.",
              "created_at": 1700000100,
              "updated_at": 1700000500,
              "revision": 2,
              "user_input": {
                "id": "hi-1",
                "kind": "decision",
                "prompt": "Use restored official keystore for v1.0.260?",
                "why": "Avoid breaking upgrade installs on Android.",
                "impact": "All Android release APKs.",
                "choices": ["Use official keystore", "Defer Android build"],
                "at": 1700000500
              },
              "participants": [
                {
                  "id": "p-1",
                  "role": "execution",
                  "from": 1700000100,
                  "conversation": {
                    "agent": "Codex",
                    "session_id": "s-worker-1",
                    "name": "release-runner",
                    "pane": "%16"
                  }
                }
              ]
            },
            {
              "id": "m-open-2",
              "title": "Track CI queue",
              "state": "open",
              "created_at": 1700000000,
              "updated_at": 1700000300,
              "revision": 1,
              "participants": [
                {
                  "id": "p-2",
                  "role": "execution",
                  "from": 1700000000,
                  "conversation": {
                    "agent": "Claude Code",
                    "session_id": "s-worker-2",
                    "name": "ci-watch",
                    "pane": "%20"
                  }
                }
              ]
            }
          ],
          "conversations": [
            {
              "agent": "Codex",
              "session_id": "s-worker-1",
              "name": "release-runner",
              "pane": "%16",
              "status": "waiting",
              "since": 1700000400
            }
          ],
          "overview": {
            "generated_at": 1700000600,
            "since": 1699914200,
            "human_input": [
              {
                "matter_id": "m-block-1",
                "preview": {
                  "kind": "question",
                  "body": "Use restored official keystore?",
                  "at": 1700000500
                }
              }
            ],
            "proposals": [
              {
                "id": "prop-1",
                "category": "momentum",
                "project": "gtmux",
                "matter_id": "m-block-1",
                "summary": "日常更新结束后自动归档临时目录",
                "why_now": "Two old release worktrees remain under /tmp.",
                "proposed_action": "Remove merged /tmp/gtmux-release-* worktrees.",
                "autonomy_level": "L2",
                "reversibility": "reversible",
                "status": "pending",
                "created_at": 1700000550
              }
            ],
            "decisions": {
              "blocking_count": 1,
              "suggestions_count": 1,
              "total_count": 2
            },
            "needs_input": [],
            "following": [],
            "recent": [],
            "recent_total": 0
          }
        }
        """#
    }

    // MCD-001
    func testScreenRelativeLayoutDualPaneAutoCollapseChromeBudgetAndAnchoredResize() {
        let narrow = CGRect(x: 0, y: 0, width: 900, height: 700)
        let laptop14 = CGRect(x: 0, y: 36, width: 1512, height: 940)
        let laptop16 = CGRect(x: 0, y: 40, width: 1728, height: 1080)
        let ultrawide = CGRect(x: 0, y: 40, width: 2560, height: 1380)

        // Narrow displays automatically collapse to single-pane even when dual-pane is preferred.
        XCTAssertFalse(PaletteLayout.canShowDualPane(visibleFrameWidth: narrow.width))
        XCTAssertFalse(PaletteLayout.isDualPane(visibleFrameWidth: narrow.width, preferred: true))
        let narrowW = PaletteLayout.panelWidth(visibleFrameWidth: narrow.width, dualPanePreferred: true)
        XCTAssertGreaterThanOrEqual(narrowW, PaletteLayout.minSingleWidth)
        XCTAssertLessThanOrEqual(narrowW, narrow.width - PaletteLayout.screenMargin * 2)

        // Wide displays scale proportionally and clamp cleanly to [820, 1120].
        XCTAssertTrue(PaletteLayout.isDualPane(visibleFrameWidth: laptop14.width, preferred: true))
        let w14 = PaletteLayout.panelWidth(visibleFrameWidth: laptop14.width, dualPanePreferred: true)
        let w16 = PaletteLayout.panelWidth(visibleFrameWidth: laptop16.width, dualPanePreferred: true)
        let wUltra = PaletteLayout.panelWidth(visibleFrameWidth: ultrawide.width, dualPanePreferred: true)
        XCTAssertEqual(w14, round(1512 * 0.62))
        XCTAssertEqual(w16, round(1728 * 0.62))
        XCTAssertEqual(wUltra, PaletteLayout.maxDualWidth)
        XCTAssertLessThan(w14, w16)
        XCTAssertLessThan(w16, wUltra)

        // User toggling off dual-pane shrinks cleanly to single-pane width.
        let singleW16 = PaletteLayout.panelWidth(visibleFrameWidth: laptop16.width, dualPanePreferred: false)
        XCTAssertLessThanOrEqual(singleW16, PaletteLayout.maxSingleWidth)
        XCTAssertGreaterThanOrEqual(singleW16, PaletteLayout.minSingleWidth)

        // Left column scales sensibly inside dual-pane width.
        let left16 = PaletteLayout.listColumnWidth(panelWidth: w16)
        XCTAssertGreaterThanOrEqual(left16, PaletteLayout.minListColumnWidth)
        XCTAssertLessThanOrEqual(left16, PaletteLayout.maxListColumnWidth)

        // Body height respects measured chrome and gives dual-pane a comfortable preview floor.
        let dualSmallContent = PaletteLayout.bodyHeight(
            content: 100, chrome: 132, visibleScreenHeight: laptop14.height, dualPane: true, hasEntries: true)
        let singleSmallContent = PaletteLayout.bodyHeight(
            content: 100, chrome: 132, visibleScreenHeight: laptop14.height, dualPane: false, hasEntries: true)
        XCTAssertGreaterThanOrEqual(dualSmallContent, 360)
        XCTAssertEqual(singleSmallContent, 100)

        let cap14 = PaletteLayout.bodyCap(visibleScreenHeight: laptop14.height, chrome: 132)
        let cap16 = PaletteLayout.bodyCap(visibleScreenHeight: laptop16.height, chrome: 132)
        XCTAssertGreaterThan(cap16, cap14)
        XCTAssertLessThanOrEqual(cap14 + 132, laptop14.height - PaletteLayout.bottomMargin)

        // Anchored resize pins top edge (maxY) and re-centers horizontally when toggling dual/single width.
        let initial = PaletteLayout.initialFrame(size: CGSize(width: w16, height: 600), visibleFrame: laptop16)
        let toggled = PaletteLayout.anchoredFrame(current: initial, newSize: CGSize(width: singleW16, height: 420), visibleFrame: laptop16)
        XCTAssertEqual(toggled.maxY, initial.maxY, accuracy: 1.0)
        XCTAssertEqual(toggled.midX, initial.midX, accuracy: 1.0)
        XCTAssertGreaterThanOrEqual(toggled.minY, laptop16.minY + PaletteLayout.screenMargin)
        XCTAssertLessThanOrEqual(toggled.maxY, laptop16.maxY - PaletteLayout.screenMargin)
    }

    // MCD-002
    func testMenubarAlignedSectionOrderHQAttentionNeedsReviewAndIdleTailCollapse() throws {
        let hq = try decodeAgent(#"{"pane_id":"%0","session":"hq","agent":"Codex","role":"supervisor","status":"idle","task":"HQ"}"#)
        let waiting = try decodeAgent(#"{"pane_id":"%1","session":"api","agent":"Claude Code","status":"waiting","task":"Approve PR"}"#)
        let errored = try decodeAgent(#"{"pane_id":"%2","session":"db","agent":"Codex","status":"idle","error":true,"error_text":"timeout"}"#)
        let reviewAuto = try decodeAgent(#"{"pane_id":"%3","session":"docs","agent":"Antigravity","status":"idle","needs_review":true,"review_source":"auto","review_at":1700000400}"#)
        let reviewManual = try decodeAgent(#"{"pane_id":"%4","session":"infra","agent":"Codex","status":"idle","needs_review":true,"review_source":"manual","review_at":1700000500}"#)
        let working = try decodeAgent(#"{"pane_id":"%5","session":"web","agent":"Claude Code","status":"working","task":"Build UI"}"#)
        var idles: [Agent] = []
        for idx in 0..<6 {
            idles.append(try decodeAgent(#"{"pane_id":"%1\#(idx)","session":"idle-\#(idx)","agent":"Codex","status":"idle","since":\#(1700000000 + idx)}"#))
        }
        let watched = try decodeAgent(#"{"pane_id":"%30","session":"srv","loc":"srv:0.0","watched":true,"status":"running","task":"vite"}"#)
        let elsewhere = try decodeAgent(#"{"source":"native","terminal":"Ghostty","tab":"cli-local","project":"tools","agent":"Codex","status":"idle","task":"Local CLI"}"#)
        let external = try decodeAgent(#"{"source":"native","current_client":"unconfirmed","session_id":"ext-1","can_read_conversation":true,"terminal":"Antigravity","project":"site","agent":"Antigravity","status":"idle","task":"Desktop thread"}"#)

        let store = AgentStore(readPoll: { _ in nil })
        store.setAgentsForTesting([hq, waiting, errored, reviewAuto, reviewManual, working] + idles + [watched, elsewhere, external])

        let ctx = PaletteContextStore()
        let snap = try XCTUnwrap(PaletteContextStore.decodeHQSnapshotJSON(Data(makeHQSnapshotJSON().utf8)))
        ctx.setHQSnapshotForTesting(snap)

        let model = PaletteModel(store: store, context: ctx)
        let view = CommandPaletteView(model: model, context: ctx, l10n: .shared, onJump: { _ in })
        let ids = view.items.map(\.id)

        // All SwiftUI IDs must be unique (Needs review does not collide with Errored or Idle).
        XCTAssertEqual(Set(ids).count, ids.count)

        // Exact menu-bar order without a separate Needs review section:
        // HQ -> HQ Attention -> Waiting -> Errored -> Working -> Idle -> Watched -> Elsewhere -> External
        XCTAssertFalse(ids.contains("hreview"), "Command Deck must not render a separate Needs review section")
        let headerOrder = ["hhq", "hhq-attention", "hwaiting-false", "hidle-true", "hworking-false", "hidle-false", "hwatched", "hnative", "hexternal"]
        let positions = try headerOrder.map { key in try XCTUnwrap(ids.firstIndex(of: key), "Missing header \(key)") }
        XCTAssertEqual(positions, positions.sorted(), "Sections must follow exact menubar order")

        // HQ Attention contains Blocking matter before Proposal.
        let matterIdx = try XCTUnwrap(model.entries.firstIndex { $0.hqMatter?.id == "m-block-1" })
        let proposalIdx = try XCTUnwrap(model.entries.firstIndex { $0.hqProposal?.id == "prop-1" })
        XCTAssertLessThan(matterIdx, proposalIdx)

        // Large fleet (>10 agents) collapses Idle tail while keeping unread rows first and visible.
        // Here 2 unread + 6 read = 8 idle total -> top 3 shown (%4 manual, %3 auto, newest read idle), 5 hidden.
        let idleSec = try XCTUnwrap(model.sections.first { $0.status == .idle && !$0.errored })
        XCTAssertEqual(idleSec.agents.count, 3)
        XCTAssertEqual(idleSec.hiddenIdleCount, 5)
        XCTAssertEqual(Array(idleSec.agents.prefix(2)).map(\.paneID), ["%4", "%3"])

        // Expanding idle reveals all 8 idle agents (2 unread + 6 read).
        model.idleExpanded = true
        let idleExpandedSec = try XCTUnwrap(model.sections.first { $0.status == .idle && !$0.errored })
        XCTAssertEqual(idleExpandedSec.agents.count, 8)
        XCTAssertEqual(idleExpandedSec.hiddenIdleCount, 0)

        // Searching automatically expands idle without requiring manual expand.
        model.idleExpanded = false
        model.query = "idle-"
        model.onQueryChanged()
        let idleSearchSec = try XCTUnwrap(model.sections.first { $0.status == .idle && !$0.errored })
        XCTAssertEqual(idleSearchSec.agents.count, 6)

        // Clearing HQ snapshot hides HQ Attention section completely (zero noise).
        model.query = ""
        ctx.setHQSnapshotForTesting(nil)
        let viewNoHQ = CommandPaletteView(model: model, context: ctx, l10n: .shared, onJump: { _ in })
        XCTAssertFalse(viewNoHQ.items.map(\.id).contains("hhq-attention"))
    }

    // MCD-003
    func testSmartInitialFocusPriorityScopeSlicingPrefixesAndSectionJump() throws {
        let hq = try decodeAgent(#"{"pane_id":"%0","session":"hq","agent":"Codex","role":"supervisor","status":"idle","task":"HQ"}"#)
        let waiting = try decodeAgent(#"{"pane_id":"%1","session":"api","agent":"Claude Code","status":"waiting","task":"Approve PR"}"#)
        let errored = try decodeAgent(#"{"pane_id":"%2","session":"db","agent":"Codex","status":"idle","error":true,"error_text":"boom"}"#)
        let review = try decodeAgent(#"{"pane_id":"%3","session":"docs","agent":"Antigravity","status":"idle","needs_review":true,"review_source":"auto"}"#)
        let working = try decodeAgent(#"{"pane_id":"%4","session":"web","agent":"Claude Code","status":"working","task":"Run tests"}"#)

        let store = AgentStore(readPoll: { _ in nil })
        let ctx = PaletteContextStore()
        let snap = try XCTUnwrap(PaletteContextStore.decodeHQSnapshotJSON(Data(makeHQSnapshotJSON().utf8)))

        // 1. Waiting beats HQ Blocking, Errored, Needs review, Working, and HQ.
        store.setAgentsForTesting([hq, waiting, errored, review, working])
        ctx.setHQSnapshotForTesting(snap)
        let model = PaletteModel(store: store, context: ctx)
        model.reset()
        XCTAssertEqual(model.selectedEntry?.agent?.paneID, "%1")

        // 2. Without Waiting, HQ Blocking matter wins.
        store.setAgentsForTesting([hq, errored, review, working])
        model.reset()
        XCTAssertEqual(model.selectedEntry?.hqMatter?.id, "m-block-1")

        // 3. Without Waiting or HQ Blocking, Errored beats Needs review and Working.
        ctx.setHQSnapshotForTesting(nil)
        model.reset()
        XCTAssertEqual(model.selectedEntry?.agent?.paneID, "%2")

        // 4. Without Waiting/HQ Blocking/Errored, Needs review beats Working.
        store.setAgentsForTesting([hq, review, working])
        model.reset()
        XCTAssertEqual(model.selectedEntry?.agent?.paneID, "%3")

        // 5. Tab cycling & prefix filters (! attention, ? HQ, > commands).
        store.setAgentsForTesting([hq, waiting, errored, review, working])
        ctx.setHQSnapshotForTesting(snap)
        model.reset()
        model.cycleScope(1)
        XCTAssertEqual(model.scope, .attention)
        XCTAssertFalse(model.entries.contains { $0.agent?.paneID == "%4" }) // working excluded
        XCTAssertTrue(model.entries.contains { $0.agent?.paneID == "%1" })
        XCTAssertTrue(model.entries.contains { $0.hqMatter?.id == "m-block-1" })

        model.cycleScope(1)
        XCTAssertEqual(model.scope, .working)
        XCTAssertEqual(model.entries.compactMap { $0.agent?.paneID }, ["%4"])

        model.cycleScope(1)
        XCTAssertEqual(model.scope, .hq)
        XCTAssertTrue(model.entries.contains { $0.agent?.paneID == "%0" })
        XCTAssertTrue(model.entries.contains { $0.hqMatter?.id == "m-block-1" })
        XCTAssertTrue(model.entries.contains { $0.command?.id == .hqWorkspace })

        model.cycleScope(-1)
        XCTAssertEqual(model.scope, .working)

        // Prefix `!` overrides scope to Attention regardless of selected tab.
        model.query = "!api"
        model.onQueryChanged()
        XCTAssertEqual(model.effectiveScope, .attention)
        XCTAssertEqual(model.entries.compactMap { $0.agent?.paneID }, ["%1"])

        // Prefix `?` overrides scope to HQ.
        model.query = "?签名"
        model.onQueryChanged()
        XCTAssertEqual(model.effectiveScope, .hq)
        XCTAssertEqual(model.entries.first?.hqMatter?.id, "m-block-1")

        // Option+Down / Option+Up jumps cleanly between section starts with wrap-around.
        model.reset()
        let starts = model.sectionStartIndices
        XCTAssertGreaterThanOrEqual(starts.count, 5)
        model.select(starts[0], followScroll: false)
        model.moveSection(1)
        XCTAssertEqual(model.selected, starts[1])
        model.moveSection(-1)
        XCTAssertEqual(model.selected, starts[0])
        model.moveSection(-1) // wraps to last section
        XCTAssertEqual(model.selected, starts.last)
    }

    // MCD-004
    func testKeyRouterFullCommandDeckShortcutsAndQuickReplyIsolation() {
        // Tab / Shift+Tab cycle scope.
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 48, charactersIgnoringModifiers: "\t", modifiers: [],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 4, selectedWaitingPane: false, loadedReplyNumbers: [])),
            .cycleScope(1))
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 48, charactersIgnoringModifiers: "\t", modifiers: [.shift],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 4, selectedWaitingPane: false, loadedReplyNumbers: [])),
            .cycleScope(-1))

        // Option+Up / Option+Down jump sections.
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 125, charactersIgnoringModifiers: nil, modifiers: [.option],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 4, selectedWaitingPane: false, loadedReplyNumbers: [])),
            .moveSection(1))
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 126, charactersIgnoringModifiers: nil, modifiers: [.option],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 4, selectedWaitingPane: false, loadedReplyNumbers: [])),
            .moveSection(-1))

        // Escape layering: query -> scope -> hide.
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 53, charactersIgnoringModifiers: nil, modifiers: [],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 2, selectedWaitingPane: false, loadedReplyNumbers: [],
                scope: .attention)),
            .resetScope)

        // Cmd+\ toggles preview pane.
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 42, charactersIgnoringModifiers: "\\", modifiers: [.command],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 2, selectedWaitingPane: false, loadedReplyNumbers: [])),
            .togglePreview)

        // Cmd+U / Cmd+Shift+U manage Needs review flags.
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 32, charactersIgnoringModifiers: "u", modifiers: [.command],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 2, selectedWaitingPane: false, loadedReplyNumbers: [],
                selectedTmuxPane: true)),
            .toggleReviewFlag)
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 32, charactersIgnoringModifiers: "U", modifiers: [.command, .shift],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 2, selectedWaitingPane: false, loadedReplyNumbers: [],
                hasReviewFlags: true)),
            .clearAllReviewFlags)

        // Cmd+Y / Cmd+D act on proposals ONLY when a proposal is selected.
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 16, charactersIgnoringModifiers: "y", modifiers: [.command],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 2, selectedWaitingPane: false, loadedReplyNumbers: [],
                selectedProposal: true)),
            .acceptProposal)
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 2, charactersIgnoringModifiers: "d", modifiers: [.command],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 2, selectedWaitingPane: false, loadedReplyNumbers: [],
                selectedProposal: false)),
            .passThrough)

        // Cmd+R toggles quick reply; Cmd+L jumps last session when MRU target exists.
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 15, charactersIgnoringModifiers: "r", modifiers: [.command],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 2, selectedWaitingPane: false, loadedReplyNumbers: [],
                selectedCanQuickReply: true)),
            .toggleQuickReply)
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 37, charactersIgnoringModifiers: "l", modifiers: [.command],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 2, selectedWaitingPane: false, loadedReplyNumbers: [],
                hasMRUTarget: true)),
            .jumpLastSession)

        // Inside inline quick-reply mode: Esc exits quick reply, Return submits, digits/Tab pass through.
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 53, charactersIgnoringModifiers: nil, modifiers: [],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 2, selectedWaitingPane: true, loadedReplyNumbers: [1, 2],
                quickReplyActive: true)),
            .exitQuickReply)
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 36, charactersIgnoringModifiers: "\r", modifiers: [],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 2, selectedWaitingPane: true, loadedReplyNumbers: [1, 2],
                quickReplyActive: true)),
            .submitQuickReply)
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 18, charactersIgnoringModifiers: "1", modifiers: [],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 2, selectedWaitingPane: true, loadedReplyNumbers: [1, 2],
                quickReplyActive: true)),
            .passThrough)
        // Active IME composition in quick reply still passes Return/Esc through.
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 36, charactersIgnoringModifiers: "\r", modifiers: [],
                hasMarkedText: true, searchSelectionLength: 0, query: "",
                entryCount: 2, selectedWaitingPane: false, loadedReplyNumbers: [],
                quickReplyActive: true)),
            .passThrough)
    }

    // MCD-005
    func testChinesePinyinInitialsAndFullPinyinMatching() throws {
        let keys = PalettePinyinSearch.keys(for: "日常更新")
        XCTAssertEqual(keys.initials, "rcgx")
        XCTAssertEqual(keys.full, "richanggengxin")

        // Pure ASCII returns empty Pinyin keys (zero transform overhead).
        XCTAssertFalse(PalettePinyinSearch.containsCJK("gtmux-core"))
        XCTAssertEqual(PalettePinyinSearch.keys(for: "gtmux-core"), .init(full: "", initials: ""))

        let zhSession = try decodeAgent(#"{"pane_id":"%22","session":"日常更新","agent":"Antigravity","status":"working","task":"日常更新"}"#)
        let enSession = try decodeAgent(#"{"pane_id":"%23","session":"gtmux","agent":"Codex","status":"working","task":"gtmux"}"#)
        let store = AgentStore(readPoll: { _ in nil })
        store.setAgentsForTesting([zhSession, enSession])

        let ctx = PaletteContextStore()
        let snap = try XCTUnwrap(PaletteContextStore.decodeHQSnapshotJSON(Data(makeHQSnapshotJSON().utf8)))
        ctx.setHQSnapshotForTesting(snap)

        let model = PaletteModel(store: store, context: ctx)

        // Pinyin initials "rc" match Chinese session "日常更新" and Chinese proposal "日常更新结束后...".
        model.query = "rc"
        model.onQueryChanged()
        XCTAssertTrue(model.results.contains { $0.paneID == "%22" })
        XCTAssertFalse(model.results.contains { $0.paneID == "%23" })
        XCTAssertTrue(model.proposalMatches.contains { $0.id == "prop-1" })

        // Full pinyin "richang" also matches cleanly.
        model.query = "richang"
        model.onQueryChanged()
        XCTAssertEqual(model.results.map(\.paneID), ["%22"])

        // Pinyin initials "qrfb" match HQ blocking matter "确认发布签名策略".
        model.query = "qrfb"
        model.onQueryChanged()
        XCTAssertEqual(model.blockingMatterMatches.map(\.id), ["m-block-1"])

        // Unrelated query does not false-match.
        model.query = "zzzz"
        model.onQueryChanged()
        XCTAssertTrue(model.results.isEmpty)
        XCTAssertTrue(model.blockingMatterMatches.isEmpty)
    }

    // MCD-006
    func testDigestDecodingLinkedPaneResolutionMRUHistoryAndPreviewRendering() throws {
        let digestJSON = #"""
        [
          {
            "pane_id": "%16",
            "agent": "Antigravity",
            "session_id": "sess-16",
            "source": "tmux",
            "status": "waiting",
            "kind": "permission",
            "project": "gtmux",
            "branch": "feat/mac-command-deck",
            "goal": "Upgrade macOS Command Palette to dual-pane Command Deck",
            "last": "Ready to run swift test",
            "ask": "Allow running swift test?",
            "ctx": 0.42,
            "rss_mb": 312,
            "cpu": 14.5,
            "in_mode": true
          }
        ]
        """#
        let rows = try XCTUnwrap(PaletteContextStore.decodeDigestJSON(Data(digestJSON.utf8)))
        XCTAssertEqual(rows.count, 1)

        let ctx = PaletteContextStore()
        ctx.setDigestsForTesting(rows)
        let snap = try XCTUnwrap(PaletteContextStore.decodeHQSnapshotJSON(Data(makeHQSnapshotJSON().utf8)))
        ctx.setHQSnapshotForTesting(snap)

        let a16 = try decodeAgent(#"{"pane_id":"%16","session":"gtmux","agent":"Antigravity","status":"waiting","task":"Command Deck"}"#)
        let a20 = try decodeAgent(#"{"pane_id":"%20","session":"ci","agent":"Claude Code","status":"working","task":"Watch CI"}"#)

        let resolved = try XCTUnwrap(ctx.digest(for: a16))
        XCTAssertEqual(resolved.branch, "feat/mac-command-deck")
        XCTAssertEqual(resolved.ask, "Allow running swift test?")
        XCTAssertTrue(resolved.inMode)

        // HQ blocking matter resolves linked execution pane "%16" for Cmd+Return secondary jump.
        let blocking = try XCTUnwrap(ctx.blockingMatters.first)
        XCTAssertEqual(blocking.primaryLinkedPane, "%16")
        XCTAssertTrue(PaletteEntry.hqMatter(blocking).supportsSecondary)
        XCTAssertEqual(ctx.linkedMatters(forPane: "%16").map(\.id), ["m-block-1"])

        // MRU history ring skips current selection and dead panes.
        var mru = PaletteMRUHistory()
        mru.record(a16.id)
        mru.record(a20.id)
        XCTAssertEqual(mru.target(excluding: a20.id, among: [a16, a20])?.id, a16.id)
        // If a16 died, target excluding a20 is nil.
        XCTAssertNil(mru.target(excluding: a20.id, among: [a20]))

        // Render dual-pane CommandPaletteView across light & dark themes without crashing.
        let store = AgentStore(readPoll: { _ in nil })
        store.setAgentsForTesting([a16, a20])
        let model = PaletteModel(store: store, context: ctx)
        model.dualPanePreferred = true

        for scheme in [ColorScheme.light, ColorScheme.dark] {
            let root = CommandPaletteView(
                model: model,
                context: ctx,
                l10n: .shared,
                visibility: SurfaceVisibility(visible: true),
                visibleScreenFrame: { CGRect(x: 0, y: 40, width: 1728, height: 1080) },
                onJump: { _ in }
            ).environment(\.colorScheme, scheme)
            let host = NSHostingView(rootView: root)
            host.frame = NSRect(x: 0, y: 0, width: 1071, height: 680)
            host.layoutSubtreeIfNeeded()
            XCTAssertGreaterThan(host.fittingSize.height, 200)
        }
    }

    // SAM-003
    func testSAM003_CommandDeckFocusScopeHoverWatchedPreviewLayoutAndPinyinHardening() async throws {
        let originalLang = L10n.shared.mode
        defer { L10n.shared.mode = originalLang }

        // 1. Tab / Shift+Tab scope cycling strips leading ! / ? / > prefix while preserving search words.
        let hq = try decodeAgent(#"{"pane_id":"%0","session":"hq","agent":"Codex","role":"supervisor","status":"waiting","task":"HQ"}"#)
        let waitingA = try decodeAgent(#"{"pane_id":"%1","session":"api","agent":"Claude Code","status":"waiting","task":"api-gate"}"#)
        let workingB = try decodeAgent(#"{"pane_id":"%2","session":"api-worker","agent":"Codex","status":"working","task":"api-build"}"#)
        let watchedC = try decodeAgent(#"{"pane_id":"%3","session":"dev","loc":"dev:0.1","watched":true,"status":"running","task":"vite dev"}"#)
        let zhMixed = try decodeAgent(#"{"pane_id":"%4","session":"日常更新 api","agent":"Antigravity","status":"idle","task":"日常更新 api"}"#)

        let store = AgentStore(readPoll: { _ in nil })
        store.setAgentsForTesting([hq, waitingA, workingB, watchedC, zhMixed])

        let model = PaletteModel(store: store)
        model.query = "!api"
        model.onQueryChanged()
        XCTAssertEqual(model.effectiveScope, .attention)
        model.cycleScope(1) // All -> Attention, stripping '!' while keeping 'api'
        XCTAssertEqual(model.query, "api")
        XCTAssertNil(model.activePrefixScope)
        model.cycleScope(1) // Attention -> Working with query 'api'
        XCTAssertEqual(model.scope, .working)
        XCTAssertEqual(model.entries.compactMap { $0.agent?.paneID }, ["%2"])

        model.query = ">new"
        model.onQueryChanged()
        XCTAssertTrue(model.isCommandMode)
        model.setScope(.all)
        XCTAssertEqual(model.query, "new")
        XCTAssertFalse(model.isCommandMode)

        // 2. Stationary mouse .onHover(true) suppression + incrementing scrollNonce even when selected stays 0.
        var simulatedMouse = CGPoint(x: 300, y: 400)
        model.mouseLocationProvider = { simulatedMouse }
        model.reset()
        XCTAssertEqual(model.selectedEntry?.agent?.paneID, "%1")
        let nonce0 = model.scrollNonce
        model.move(1)
        let afterMoveIndex = model.selected
        XCTAssertEqual(model.scrollNonce, nonce0 + 1)

        // Stationary mouse (< 1pt movement) hover callback is ignored.
        simulatedMouse = CGPoint(x: 300.4, y: 400.3)
        model.selectByHover(0)
        XCTAssertEqual(model.selected, afterMoveIndex, "Stationary pointer hover must not hijack keyboard selection")

        // Actual mouse movement (>= 1pt) re-enables hover selection without bumping scrollNonce.
        simulatedMouse = CGPoint(x: 304, y: 402)
        let nonceBeforeHover = model.scrollNonce
        model.selectByHover(0)
        XCTAssertEqual(model.selected, 0)
        XCTAssertEqual(model.scrollNonce, nonceBeforeHover)

        // Resetting scope / query while selected is ALREADY 0 still increments scrollNonce so ScrollViewReader scrolls to top.
        model.setScope(.working)
        XCTAssertEqual(model.selected, 0)
        let nonceAtZero = model.scrollNonce
        model.setScope(.attention)
        XCTAssertEqual(model.selected, 0)
        XCTAssertEqual(model.scrollNonce, nonceAtZero + 1)

        // 3. Reviewable tmux gate excludes watched shells and HQ supervisor.
        XCTAssertTrue(PaletteModel.isReviewableTmuxAgent(waitingA))
        XCTAssertFalse(PaletteModel.isReviewableTmuxAgent(watchedC))
        XCTAssertFalse(PaletteModel.isReviewableTmuxAgent(hq))
        XCTAssertEqual(
            CommandPaletteKeyRouter.route(.init(
                keyCode: 32, charactersIgnoringModifiers: "u", modifiers: [.command],
                hasMarkedText: false, searchSelectionLength: 0, query: "",
                entryCount: 4, selectedWaitingPane: false, loadedReplyNumbers: [],
                selectedTmuxPane: true, selectedReviewableTmuxPane: false)),
            .passThrough
        )

        // 4. Waiting (kind) Chinese localization & empty-state Cmd+\ bodyHeight = 120.
        L10n.shared.mode = .zh
        XCTAssertEqual(PalettePreviewView.waitingStatusLabel(kind: "permission", l10n: .shared), "等待回复 (权限确认)")
        XCTAssertEqual(PalettePreviewView.waitingStatusLabel(kind: "plan", l10n: .shared), "等待回复 (方案确认)")
        XCTAssertEqual(PalettePreviewView.waitingStatusLabel(kind: "question", l10n: .shared), "等待回复 (提问)")
        L10n.shared.mode = .en
        XCTAssertEqual(PalettePreviewView.waitingStatusLabel(kind: "permission", l10n: .shared), "Waiting (permission)")

        XCTAssertEqual(
            PaletteLayout.bodyHeight(content: 640, chrome: 132, visibleScreenHeight: 1080, dualPane: true, hasEntries: false),
            120,
            "Empty search state must never stay at 640pt list height when toggling dual-pane"
        )
        XCTAssertEqual(
            PaletteLayout.bodyHeight(content: 640, chrome: 132, visibleScreenHeight: 1080, dualPane: false, hasEntries: false),
            120
        )

        // 5. Watched pane preview & HQ supervisor digest (workerWaiting excludes HQ's own waiting state).
        XCTAssertEqual(store.waiting, 2, "Total waiting includes HQ + worker %1")
        XCTAssertEqual(store.workerWaiting, 1, "workerWaiting excludes HQ supervisor")

        let ctx = PaletteContextStore()
        ctx.setDigestsForTesting([
            PaletteDigestRow(paneID: "%0", status: "waiting", role: "supervisor", last: "Fleet healthy", ask: "Approve L2 rotation?")
        ])
        let previewModel = PaletteModel(store: store, context: ctx)
        let watchedIdx = try XCTUnwrap(previewModel.entries.firstIndex { $0.agent?.paneID == "%3" })
        previewModel.select(watchedIdx, followScroll: false)
        var unwatchedPane: String?
        NativeUIProbe.prepareAccessibility()
        let watchedPreviewHost = NSHostingView(
            rootView: PalettePreviewView(
                model: previewModel, context: ctx, l10n: .shared,
                onJump: { _ in }, onSecondary: { _ in }, onSendReplyOption: { _, _ in },
                onSendQuickReply: { _, _ in }, onToggleReview: { _ in },
                onUnwatch: { unwatchedPane = $0.paneID },
                onOpenHQMatter: { _ in }, onOpenHQWorkspace: {}, onJumpPaneID: { _ in },
                onActProposal: { _, _ in }, onCommand: { _ in }
            ).frame(width: 480, height: 420)
        )
        let previewWin = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 480, height: 420), styleMask: [.borderless], backing: .buffered, defer: false)
        previewWin.isReleasedWhenClosed = false
        previewWin.contentView = watchedPreviewHost
        previewWin.orderBack(nil)
        defer { previewWin.close() }
        watchedPreviewHost.layoutSubtreeIfNeeded()
        RunLoop.main.run(until: Date().addingTimeInterval(0.05))
        let watchedLabels = NativeUIProbe.elements(watchedPreviewHost).compactMap { el -> String? in
            (el.accessibilityValue() as? String) ?? el.accessibilityLabel()
        }
        XCTAssertTrue(watchedLabels.contains { $0.contains("Watched pane") })
        XCTAssertTrue(watchedLabels.contains { $0.contains("Stop watching") })
        XCTAssertFalse(watchedLabels.contains { $0.contains("⌘U") }, "Watched shell preview must not offer Review ⌘U")
        _ = unwatchedPane

        let hqIdx = try XCTUnwrap(previewModel.entries.firstIndex { $0.agent?.paneID == "%0" })
        previewModel.select(hqIdx, followScroll: false)
        watchedPreviewHost.layoutSubtreeIfNeeded()
        RunLoop.main.run(until: Date().addingTimeInterval(0.05))
        let hqLabels = NativeUIProbe.elements(watchedPreviewHost).compactMap { el -> String? in
            (el.accessibilityValue() as? String) ?? el.accessibilityLabel()
        }
        XCTAssertTrue(hqLabels.contains { $0.contains("Approve L2 rotation?") }, "HQ preview must surface digest.ask when HQ is waiting")

        // 6. Hidden PaletteModel marks dirty without recomputing/publishing every 1.5s, flushing immediately on open.
        let hiddenVis = SurfaceVisibility(visible: false)
        let gatedModel = PaletteModel(store: store, context: ctx, visibility: hiddenVis)
        var hiddenPublishes = 0
        let cancellable = gatedModel.objectWillChange.sink { hiddenPublishes += 1 }
        store.setAgentsForTesting([waitingA])
        try await Task.sleep(nanoseconds: 40_000_000)
        XCTAssertTrue(gatedModel.isDirtyWhileHidden)
        XCTAssertEqual(hiddenPublishes, 0, "Hidden Command Deck must not publish SwiftUI updates on background radar polls")
        hiddenVis.setVisible(true)
        try await Task.sleep(nanoseconds: 30_000_000)
        XCTAssertFalse(gatedModel.isDirtyWhileHidden)
        XCTAssertGreaterThanOrEqual(hiddenPublishes, 1)
        cancellable.cancel()

        // 7. PaletteContextStore 3s polling lifecycle, generation guard on cancel(), and WaitingReplyView pane race guard.
        let fetchStarted = expectation(description: "digest fetch started")
        let allowFinish = DispatchSemaphore(value: 0)
        let raceCtx = PaletteContextStore(
            fetchDigests: {
                fetchStarted.fulfill()
                _ = allowFinish.wait(timeout: .now() + 2)
                return [PaletteDigestRow(paneID: "%99", goal: "stale")]
            },
            fetchSnapshot: { nil }
        )
        raceCtx.startVisiblePolling(interval: 3.0)
        XCTAssertTrue(raceCtx.isPollingActive)
        await fulfillment(of: [fetchStarted], timeout: 2.0)
        let genBeforeCancel = raceCtx.generation
        raceCtx.cancel()
        XCTAssertFalse(raceCtx.isPollingActive)
        XCTAssertEqual(raceCtx.generation, genBeforeCancel + 1)
        allowFinish.signal()
        try await Task.sleep(nanoseconds: 60_000_000)
        XCTAssertNil(raceCtx.digestsByPane["%99"], "Cancelled generation must discard stale in-flight digest results")

        XCTAssertFalse(WaitingReplyView.shouldApplyLoadedOptions(
            requestedPane: "%1", currentPane: "%2", requestedRemote: nil, currentRemote: nil, isCancelled: false
        ))
        XCTAssertTrue(WaitingReplyView.shouldApplyLoadedOptions(
            requestedPane: "%2", currentPane: "%2", requestedRemote: nil, currentRemote: nil, isCancelled: false
        ))

        // 8. Cmd+L MRU with selectionMovedByUser, multi-token Pinyin ("rc api" / "ri chang"), and linkedMatters until check.
        var mru = PaletteMRUHistory()
        mru.record(zhMixed.id)  // previous session A (%4)
        mru.record(workingB.id) // current session B (%2)
        // Smart focus selected waitingA (%1) while user hasn't moved selection -> excludes B (%2) and jumps to A (%4)!
        XCTAssertEqual(
            mru.targetForPalette(selectedAgentID: waitingA.id, selectionMovedByUser: false, among: [waitingA, workingB, zhMixed])?.id,
            zhMixed.id
        )
        // Once user manually moves selection onto A (%4), Cmd+L excludes A (%4) and jumps back to B (%2).
        XCTAssertEqual(
            mru.targetForPalette(selectedAgentID: zhMixed.id, selectionMovedByUser: true, among: [waitingA, workingB, zhMixed])?.id,
            workingB.id
        )

        XCTAssertGreaterThanOrEqual(PalettePinyinSearch.matchScore(fields: ["日常更新 api"], query: "rc api"), 50)
        XCTAssertGreaterThanOrEqual(PalettePinyinSearch.matchScore(fields: ["日常更新 api"], query: "rc-api"), 50)
        XCTAssertGreaterThanOrEqual(PalettePinyinSearch.matchScore(fields: ["日常更新 api"], query: "rc_api"), 50)
        XCTAssertGreaterThanOrEqual(PalettePinyinSearch.matchScore(fields: ["日常更新 api"], query: "ri chang"), 50)
        XCTAssertEqual(PalettePinyinSearch.matchScore(fields: ["日常更新 api"], query: "rc zzzz"), 0)
        XCTAssertTrue(store.matches(zhMixed, "rc api"))
        XCTAssertTrue(store.matches(zhMixed, "ri chang"))

        let endedMatterJSON = #"""
        {
          "schema": 1,
          "revision": 2,
          "matters": [
            {
              "id": "m-active",
              "title": "Active link",
              "state": "open",
              "created_at": 1700000000,
              "updated_at": 1700000100,
              "revision": 1,
              "participants": [
                {"id": "p1", "role": "execution", "from": 1700000000, "conversation": {"agent": "Codex", "session_id": "s1", "name": "w1", "pane": "%2"}}
              ]
            },
            {
              "id": "m-ended",
              "title": "Ended link",
              "state": "open",
              "created_at": 1700000000,
              "updated_at": 1700000100,
              "revision": 1,
              "participants": [
                {"id": "p2", "role": "execution", "from": 1700000000, "until": 1700000050, "conversation": {"agent": "Codex", "session_id": "s2", "name": "w2", "pane": "%2"}}
              ]
            }
          ],
          "conversations": []
        }
        """#
        let snapWithEnded = try XCTUnwrap(PaletteContextStore.decodeHQSnapshotJSON(Data(endedMatterJSON.utf8)))
        ctx.setHQSnapshotForTesting(snapWithEnded)
        XCTAssertEqual(ctx.linkedMatters(forPane: "%2").map(\.id), ["m-active"])
    }
}
