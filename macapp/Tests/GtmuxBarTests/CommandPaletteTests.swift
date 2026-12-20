import AppKit
import SwiftUI
import XCTest
@testable import GtmuxBar

// MCP-001, MCP-002, MCP-003, MCP-004: Mac Command Palette keyboard routing, layout anchoring,
// full session + command discovery, relevance ranking, and UI status fidelity.
@MainActor final class CommandPaletteTests: XCTestCase {
    private func decodeAgent(_ json: String) throws -> Agent {
        try JSONDecoder().decode(Agent.self, from: Data(json.utf8))
    }

    // MCP-001
    func testKeyRouterIMEGuardEscapeCtrlNavCmdShortcutsAndVerifiedReplies() {
        // Active IME composition passes every key through untouched.
        for code: UInt16 in [36, 76, 53, 125, 126] {
            let imeInput = CommandPaletteKeyRouter.KeyInput(
                keyCode: code,
                charactersIgnoringModifiers: nil,
                modifiers: [],
                hasMarkedText: true,
                searchSelectionLength: 0,
                query: "gt",
                entryCount: 3,
                selectedWaitingPane: true,
                loadedReplyNumbers: [1, 2])
            XCTAssertEqual(CommandPaletteKeyRouter.route(imeInput), .passThrough)
        }

        // Escape clears non-empty query first, hides only when query is already empty.
        let escWithQuery = CommandPaletteKeyRouter.KeyInput(
            keyCode: 53, charactersIgnoringModifiers: nil, modifiers: [],
            hasMarkedText: false, searchSelectionLength: 0, query: "api",
            entryCount: 1, selectedWaitingPane: false, loadedReplyNumbers: [])
        XCTAssertEqual(CommandPaletteKeyRouter.route(escWithQuery), .clearQuery)

        let escEmpty = CommandPaletteKeyRouter.KeyInput(
            keyCode: 53, charactersIgnoringModifiers: nil, modifiers: [],
            hasMarkedText: false, searchSelectionLength: 0, query: "",
            entryCount: 1, selectedWaitingPane: false, loadedReplyNumbers: [])
        XCTAssertEqual(CommandPaletteKeyRouter.route(escEmpty), .hide)

        // Ctrl+N and Ctrl+P move selection.
        let ctrlN = CommandPaletteKeyRouter.KeyInput(
            keyCode: 45, charactersIgnoringModifiers: "n", modifiers: [.control],
            hasMarkedText: false, searchSelectionLength: 0, query: "",
            entryCount: 3, selectedWaitingPane: false, loadedReplyNumbers: [])
        XCTAssertEqual(CommandPaletteKeyRouter.route(ctrlN), .move(1))

        let ctrlP = CommandPaletteKeyRouter.KeyInput(
            keyCode: 35, charactersIgnoringModifiers: "p", modifiers: [.control],
            hasMarkedText: false, searchSelectionLength: 0, query: "",
            entryCount: 3, selectedWaitingPane: false, loadedReplyNumbers: [])
        XCTAssertEqual(CommandPaletteKeyRouter.route(ctrlP), .move(-1))

        // Return activates primary; Cmd+Return activates secondary.
        let ret = CommandPaletteKeyRouter.KeyInput(
            keyCode: 36, charactersIgnoringModifiers: "\r", modifiers: [],
            hasMarkedText: false, searchSelectionLength: 0, query: "",
            entryCount: 2, selectedWaitingPane: false, loadedReplyNumbers: [])
        XCTAssertEqual(CommandPaletteKeyRouter.route(ret), .activatePrimary)

        let cmdRet = CommandPaletteKeyRouter.KeyInput(
            keyCode: 36, charactersIgnoringModifiers: "\r", modifiers: [.command],
            hasMarkedText: false, searchSelectionLength: 0, query: "",
            entryCount: 2, selectedWaitingPane: false, loadedReplyNumbers: [])
        XCTAssertEqual(CommandPaletteKeyRouter.route(cmdRet), .activateSecondary)

        // Strict Cmd+1..9 requires command-only (Cmd+Shift+1 must pass through).
        let cmd2 = CommandPaletteKeyRouter.KeyInput(
            keyCode: 19, charactersIgnoringModifiers: "2", modifiers: [.command],
            hasMarkedText: false, searchSelectionLength: 0, query: "",
            entryCount: 3, selectedWaitingPane: false, loadedReplyNumbers: [])
        XCTAssertEqual(CommandPaletteKeyRouter.route(cmd2), .directActivate(1))

        let cmdShift2 = CommandPaletteKeyRouter.KeyInput(
            keyCode: 19, charactersIgnoringModifiers: "2", modifiers: [.command, .shift],
            hasMarkedText: false, searchSelectionLength: 0, query: "",
            entryCount: 3, selectedWaitingPane: false, loadedReplyNumbers: [])
        XCTAssertEqual(CommandPaletteKeyRouter.route(cmdShift2), .passThrough)

        // Cmd+C copies selected pane ID ONLY when search text has no selection.
        let cmdCNoSel = CommandPaletteKeyRouter.KeyInput(
            keyCode: 8, charactersIgnoringModifiers: "c", modifiers: [.command],
            hasMarkedText: false, searchSelectionLength: 0, query: "api",
            entryCount: 2, selectedWaitingPane: false, loadedReplyNumbers: [])
        XCTAssertEqual(CommandPaletteKeyRouter.route(cmdCNoSel), .copySelected)

        let cmdCWithSel = CommandPaletteKeyRouter.KeyInput(
            keyCode: 8, charactersIgnoringModifiers: "c", modifiers: [.command],
            hasMarkedText: false, searchSelectionLength: 3, query: "api",
            entryCount: 2, selectedWaitingPane: false, loadedReplyNumbers: [])
        XCTAssertEqual(CommandPaletteKeyRouter.route(cmdCWithSel), .passThrough)

        // Unmodified digits 1..9 always pass through to search; Option+1..9 sends loaded waiting replies.
        let bareDigitOnWaiting = CommandPaletteKeyRouter.KeyInput(
            keyCode: 18, charactersIgnoringModifiers: "1", modifiers: [],
            hasMarkedText: false, searchSelectionLength: 0, query: "",
            entryCount: 2, selectedWaitingPane: true, loadedReplyNumbers: [1, 2])
        XCTAssertEqual(CommandPaletteKeyRouter.route(bareDigitOnWaiting), .passThrough)

        let replyLoaded = CommandPaletteKeyRouter.KeyInput(
            keyCode: 18, charactersIgnoringModifiers: "1", characters: "¡", modifiers: [.option],
            hasMarkedText: false, searchSelectionLength: 0, query: "",
            entryCount: 2, selectedWaitingPane: true, loadedReplyNumbers: [1, 2])
        XCTAssertEqual(CommandPaletteKeyRouter.route(replyLoaded), .sendReply(1))

        let replyNotLoaded = CommandPaletteKeyRouter.KeyInput(
            keyCode: 20, charactersIgnoringModifiers: "3", modifiers: [.option],
            hasMarkedText: false, searchSelectionLength: 0, query: "",
            entryCount: 2, selectedWaitingPane: true, loadedReplyNumbers: [1, 2])
        XCTAssertEqual(CommandPaletteKeyRouter.route(replyNotLoaded), .passThrough)

        let replyEmptyLoaded = CommandPaletteKeyRouter.KeyInput(
            keyCode: 18, charactersIgnoringModifiers: "1", modifiers: [.option],
            hasMarkedText: false, searchSelectionLength: 0, query: "",
            entryCount: 2, selectedWaitingPane: true, loadedReplyNumbers: [])
        XCTAssertEqual(CommandPaletteKeyRouter.route(replyEmptyLoaded), .passThrough)
    }

    // SAM-001
    func testSAM001_BareDigitsTypeIntoSearchWhileOptionDigitsDispatchWaitingReply() throws {
        let original = L10n.shared.mode
        defer { L10n.shared.mode = original }

        let waiting = try decodeAgent(#"{"pane_id":"%1","session":"api-1","agent":"Claude Code","status":"waiting","task":"Approve deploy"}"#)
        let session2 = try decodeAgent(#"{"pane_id":"%2","session":"worker-2","agent":"Codex","status":"working","task":"worker-2"}"#)
        let store = AgentStore(readPoll: { _ in nil })
        store.setAgentsForTesting([waiting, session2])

        let model = PaletteModel(store: store)
        model.reset()
        // Smart focus lands on the waiting pane and preview loads options 1..3.
        XCTAssertEqual(model.selectedEntry?.agent?.paneID, "%1")
        model.recordOptions(
            [ReplyOption(n: 1, label: "Yes"), ReplyOption(n: 2, label: "No"), ReplyOption(n: 3, label: "Ask")],
            for: "%1"
        )
        XCTAssertEqual(model.activeWaitingReplyNumbers, [1, 2, 3])

        // 1. Every bare digit 1..9 MUST pass through to the focused search TextField (never sending a reply).
        for digit in 1...9 {
            let bare = CommandPaletteKeyRouter.KeyInput(
                keyCode: UInt16(17 + digit),
                charactersIgnoringModifiers: "\(digit)",
                characters: "\(digit)",
                modifiers: [],
                hasMarkedText: false,
                searchSelectionLength: 0,
                query: model.query,
                entryCount: model.entries.count,
                selectedWaitingPane: model.isSelectedWaitingTmuxAgent,
                loadedReplyNumbers: model.activeWaitingReplyNumbers
            )
            XCTAssertEqual(CommandPaletteKeyRouter.route(bare), .passThrough, "Bare digit \(digit) must type into search")
        }

        // 2. Option+1..9 dispatches .sendReply(n), reading charactersIgnoringModifiers ("2" vs US-layout "™")
        //    and falling back to characters when charactersIgnoringModifiers is nil in synthetic tests.
        let opt2MacUS = CommandPaletteKeyRouter.KeyInput(
            keyCode: 19,
            charactersIgnoringModifiers: "2",
            characters: "™",
            modifiers: [.option],
            hasMarkedText: false,
            searchSelectionLength: 0,
            query: "",
            entryCount: model.entries.count,
            selectedWaitingPane: model.isSelectedWaitingTmuxAgent,
            loadedReplyNumbers: model.activeWaitingReplyNumbers
        )
        XCTAssertEqual(CommandPaletteKeyRouter.route(opt2MacUS), .sendReply(2))

        let opt3Fallback = CommandPaletteKeyRouter.KeyInput(
            keyCode: 20,
            charactersIgnoringModifiers: nil,
            characters: "3",
            modifiers: [.option],
            hasMarkedText: false,
            searchSelectionLength: 0,
            query: "api",
            entryCount: model.entries.count,
            selectedWaitingPane: model.isSelectedWaitingTmuxAgent,
            loadedReplyNumbers: model.activeWaitingReplyNumbers
        )
        XCTAssertEqual(CommandPaletteKeyRouter.route(opt3Fallback), .sendReply(3))

        // 3. Unloaded option numbers, extra modifiers (Cmd+Option+2, Shift+Option+2), non-waiting rows, and quick-reply mode pass through.
        let opt4Unloaded = CommandPaletteKeyRouter.KeyInput(
            keyCode: 21, charactersIgnoringModifiers: "4", characters: "¢", modifiers: [.option],
            hasMarkedText: false, searchSelectionLength: 0, query: "",
            entryCount: 2, selectedWaitingPane: true, loadedReplyNumbers: [1, 2, 3]
        )
        XCTAssertEqual(CommandPaletteKeyRouter.route(opt4Unloaded), .passThrough)

        let cmdOpt2 = CommandPaletteKeyRouter.KeyInput(
            keyCode: 19, charactersIgnoringModifiers: "2", characters: "™", modifiers: [.command, .option],
            hasMarkedText: false, searchSelectionLength: 0, query: "",
            entryCount: 2, selectedWaitingPane: true, loadedReplyNumbers: [1, 2, 3]
        )
        XCTAssertEqual(CommandPaletteKeyRouter.route(cmdOpt2), .passThrough)

        let opt2InQuickReply = CommandPaletteKeyRouter.KeyInput(
            keyCode: 19, charactersIgnoringModifiers: "2", characters: "™", modifiers: [.option],
            hasMarkedText: false, searchSelectionLength: 0, query: "",
            entryCount: 2, selectedWaitingPane: true, loadedReplyNumbers: [1, 2, 3],
            quickReplyActive: true
        )
        XCTAssertEqual(CommandPaletteKeyRouter.route(opt2InQuickReply), .passThrough)

        // 4. WaitingReplyView Command Deck hint advertises ⌥1–9 in both languages.
        L10n.shared.mode = .en
        XCTAssertTrue(WaitingReplyView.hintText(l10n: .shared, showCollapseHint: false).contains("⌥1–9"))
        L10n.shared.mode = .zh
        XCTAssertTrue(WaitingReplyView.hintText(l10n: .shared, showCollapseHint: false).contains("⌥1–9"))
    }

    // MCP-002
    func testLayoutTargetsPointerScreenAnchorsTopEdgeAndResetIncrementsFocusNonce() {
        let primary = PaletteLayout.ScreenBox(
            frame: CGRect(x: 0, y: 0, width: 1728, height: 1117),
            visibleFrame: CGRect(x: 0, y: 40, width: 1728, height: 1040))
        let secondary = PaletteLayout.ScreenBox(
            frame: CGRect(x: 1728, y: 0, width: 2560, height: 1440),
            visibleFrame: CGRect(x: 1728, y: 40, width: 2560, height: 1375))

        // Pointer on secondary display selects secondary even when mainIndex is 0.
        let picked = PaletteLayout.targetScreenIndex(
            mouseLocation: CGPoint(x: 2400, y: 700),
            screens: [primary, secondary],
            mainIndex: 0)
        XCTAssertEqual(picked, 1)

        // List height caps dynamically to the screen-relative display budget (MCD-001).
        XCTAssertEqual(PaletteLayout.listHeight(content: 900, visibleScreenHeight: 1375), 708)
        XCTAssertEqual(PaletteLayout.listHeight(content: 180, visibleScreenHeight: 1040), 180)
        XCTAssertEqual(PaletteLayout.listHeight(content: 12, visibleScreenHeight: 1040), 44)

        // Resizing panel pins top edge (maxY) so the search field does not jump.
        let initial = PaletteLayout.initialFrame(
            size: CGSize(width: 640, height: 420),
            visibleFrame: primary.visibleFrame)
        let shrunk = PaletteLayout.anchoredFrame(
            current: initial,
            newSize: CGSize(width: 640, height: 220),
            visibleFrame: primary.visibleFrame)
        XCTAssertEqual(shrunk.maxY, initial.maxY, accuracy: 1.0)
        XCTAssertEqual(shrunk.origin.x, initial.origin.x, accuracy: 1.0)
        XCTAssertGreaterThanOrEqual(shrunk.minY, primary.visibleFrame.minY)
        XCTAssertLessThanOrEqual(shrunk.maxY, primary.visibleFrame.maxY)

        // Reset bumps focusNonce every time so repeat openings re-focus the search box.
        let model = PaletteModel(store: AgentStore(readPoll: { _ in nil }))
        let n0 = model.focusNonce
        model.query = "abc"
        model.reset()
        XCTAssertEqual(model.query, "")
        XCTAssertEqual(model.focusNonce, n0 + 1)
        model.reset()
        XCTAssertEqual(model.focusNonce, n0 + 2)
    }

    // MCP-003
    func testModelSurfacesHQWatchedExternalCommandsRanksRelevanceAndStabilizesSelection() throws {
        let hq = try decodeAgent(#"{"pane_id":"%0","session":"hq","agent":"Codex","role":"supervisor","status":"idle","task":"HQ oversight"}"#)
        let fuzzyHit = try decodeAgent(#"{"pane_id":"%1","session":"a-g-t-m-u-x-lab","agent":"Claude Code","status":"working","task":"a-g-t-m-u-x-lab"}"#)
        let exactHit = try decodeAgent(#"{"pane_id":"%2","session":"gtmux","agent":"Claude Code","status":"working","task":"gtmux"}"#)
        let watched = try decodeAgent(#"{"pane_id":"%3","session":"dev","loc":"dev:0.0","watched":true,"status":"running","task":"vite server"}"#)
        let external = try decodeAgent(#"{"source":"native","current_client":"unconfirmed","session_id":"ext-1","can_read_conversation":true,"terminal":"Antigravity","project":"docs-hub","agent":"Antigravity","status":"idle","task":"Review website"}"#)
        let native = try decodeAgent(#"{"source":"native","terminal":"Ghostty","tab":"cli-work","project":"scratch","agent":"Codex","status":"idle","task":"Local run"}"#)

        let store = AgentStore(readPoll: { _ in nil })
        store.setAgentsForTesting([hq, fuzzyHit, exactHit, watched, external, native])
        let model = PaletteModel(store: store)

        // Empty query includes HQ, working agents, watched, external, and native sessions (no command clutter).
        XCTAssertEqual(model.hqMatch?.paneID, "%0")
        XCTAssertEqual(model.watchedMatches.map(\.paneID), ["%3"])
        XCTAssertEqual(model.externalMatches.map(\.sessionID), ["ext-1"])
        XCTAssertEqual(model.nativeMatches.map(\.tab), ["cli-work"])
        XCTAssertTrue(model.commands.isEmpty)
        XCTAssertEqual(model.entries.count, 6)

        // Searching "hq" surfaces both the HQ session and HQ quick commands.
        model.query = "hq"
        model.onQueryChanged()
        XCTAssertEqual(model.hqMatch?.paneID, "%0")
        XCTAssertTrue(model.commands.contains { $0.id == .hqWorkspace })

        // Relevance ranking places exact "gtmux" ahead of scattered fuzzy "a-g-t-m-u-x-lab".
        model.query = "gtmux"
        model.onQueryChanged()
        let working = model.sections.first?.agents ?? []
        XCTAssertEqual(working.map(\.paneID), ["%2", "%1"])

        // Command mode ">" shows only commands matching the command query.
        model.query = ">new"
        model.onQueryChanged()
        XCTAssertTrue(model.results.isEmpty)
        XCTAssertEqual(model.commands.first?.id, .newSession)

        // Stable selection across refresh: keep selection pinned to the same entry ID when list reorders.
        model.query = ""
        model.onQueryChanged()
        let exactIdx = try XCTUnwrap(model.entries.firstIndex { $0.agent?.paneID == "%2" })
        model.select(exactIdx, followScroll: false)
        XCTAssertEqual(model.selectedEntry?.agent?.paneID, "%2")
        // Remove fuzzyHit (%1) and syncSelection -> selection follows exactHit (%2).
        store.setAgentsForTesting([hq, exactHit, watched])
        model.syncSelection()
        XCTAssertEqual(model.selectedEntry?.agent?.paneID, "%2")
        // Remove exactHit (%2) -> clamps safely within bounds.
        store.setAgentsForTesting([hq])
        model.syncSelection()
        XCTAssertEqual(model.selected, 0)
        XCTAssertEqual(model.selectedEntry?.agent?.paneID, "%0")

        // Empty fleet exposes actionable default quick commands (New session first).
        store.setAgentsForTesting([])
        model.syncSelection()
        XCTAssertEqual(model.commands.first?.id, .newSession)
        XCTAssertFalse(model.entries.isEmpty)
    }

    // MCP-004
    func testViewItemIdentityLightDarkBorderAndWaitingHintFidelity() throws {
        let original = L10n.shared.mode
        defer { L10n.shared.mode = original }

        let hq = try decodeAgent(#"{"pane_id":"%0","session":"hq","agent":"Codex","role":"supervisor","status":"idle","task":"HQ"}"#)
        let waiting = try decodeAgent(#"{"pane_id":"%1","session":"api","agent":"Claude Code","status":"waiting","task":"Approve PR"}"#)
        let errored = try decodeAgent(#"{"pane_id":"%2","session":"db","agent":"Codex","status":"idle","error":true,"error_text":"connection refused"}"#)
        let idleBg = try decodeAgent(#"{"pane_id":"%3","session":"web","agent":"Antigravity","status":"idle","bg":true,"bg_count":2,"bg_text":"running tests","detached":true}"#)
        let watched = try decodeAgent(#"{"pane_id":"%4","session":"srv","loc":"srv:0.0","watched":true,"status":"running","task":"dev server"}"#)
        let external = try decodeAgent(#"{"source":"native","current_client":"unconfirmed","session_id":"ext-2","can_read_conversation":true,"terminal":"Antigravity","project":"gtmux","agent":"Antigravity","status":"idle","task":"External review"}"#)

        let store = AgentStore(readPoll: { _ in nil })
        store.setAgentsForTesting([hq, waiting, errored, idleBg, watched, external])

        let model = PaletteModel(store: store)
        let visibility = SurfaceVisibility(visible: true)
        let view = CommandPaletteView(model: model, l10n: .shared, visibility: visibility, onJump: { _ in })

        let ids = view.items.map(\.id)
        XCTAssertEqual(Set(ids).count, ids.count, "All CommandPalette items must have unique SwiftUI IDs")
        XCTAssertTrue(ids.contains("hhq"))
        XCTAssertTrue(ids.contains("hidle-true"))
        XCTAssertTrue(ids.contains("hidle-false"))
        XCTAssertTrue(ids.contains("hwatched"))
        XCTAssertTrue(ids.contains("hexternal"))

        // Light mode border must be a dark hairline (not invisible white), distinct from dark mode.
        let lightBorder = NSColor(PaletteLayout.borderColor(for: .light)).usingColorSpace(.sRGB)
        let darkBorder = NSColor(PaletteLayout.borderColor(for: .dark)).usingColorSpace(.sRGB)
        XCTAssertLessThan(lightBorder?.redComponent ?? 1.0, 0.2, "Light mode border must be dark, not white")
        XCTAssertGreaterThan(darkBorder?.redComponent ?? 0.0, 0.8, "Dark mode border must be light")

        // Palette omits the non-functional "← close" hint in WaitingReplyView.
        L10n.shared.mode = .en
        XCTAssertFalse(WaitingReplyView.hintText(l10n: .shared, showCollapseHint: false).contains("←"))
        XCTAssertTrue(WaitingReplyView.hintText(l10n: .shared, showCollapseHint: true).contains("←"))

        L10n.shared.mode = .zh
        XCTAssertFalse(WaitingReplyView.hintText(l10n: .shared, showCollapseHint: false).contains("←"))
        XCTAssertTrue(WaitingReplyView.hintText(l10n: .shared, showCollapseHint: true).contains("←"))
    }
}
