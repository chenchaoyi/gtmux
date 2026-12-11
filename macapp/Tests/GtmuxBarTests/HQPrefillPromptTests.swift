import AppKit
import SwiftUI
import XCTest

@testable import GtmuxBar

// HPX-001: Structured HQ prefill prompts (quoted context + blank line + prompt cue)
// and MultilineMessageField cursor-to-end + scroll-to-bottom behavior on prefill.
@MainActor final class HQPrefillPromptTests: XCTestCase {
    private func assertStructuredBlockquote(
        _ prompt: String,
        expectedCueSuffix: String,
        file: StaticString = #filePath,
        line: UInt = #line
    ) {
        let parts = prompt.components(separatedBy: "\n\n")
        XCTAssertEqual(
            parts.count,
            2,
            "Prompt must separate quoted context and user cue with a single blank line: \(prompt)",
            file: file,
            line: line
        )
        guard parts.count == 2 else { return }
        let contextLines = parts[0].components(separatedBy: "\n")
        XCTAssertFalse(contextLines.isEmpty, "Quoted context must not be empty", file: file, line: line)
        for ctxLine in contextLines {
            XCTAssertTrue(
                ctxLine.hasPrefix("> "),
                "Every context line must start with '> ': \(ctxLine)",
                file: file,
                line: line
            )
        }
        XCTAssertEqual(parts[1], expectedCueSuffix, file: file, line: line)
    }

    // HPX-001
    func testHPX001StructuredPromptFormatAndCaretAtEnd() async throws {
        // 1. Generic quotedContext helper preserves trailing space on prompt cue and skips blank lines.
        let custom = HQPromptBuilder.quotedContext(
            header: "**[Header]**",
            lines: ["Line one\n\nLine two", "   ", "Line three"],
            prompt: "My thoughts / question: "
        )
        assertStructuredBlockquote(custom, expectedCueSuffix: "My thoughts / question: ")
        XCTAssertEqual(
            custom,
            "> **[Header]**\n> Line one\n> Line two\n> Line three\n\nMy thoughts / question: "
        )

        // 2. Insights review (EN & ZH)
        let insightsEN = HQPromptBuilder.insightsReview(
            reviewID: "rev-42",
            daysLabel: "last 30d",
            headline: "Grounded prompts lowered rework.",
            friction: ["Bash retries", "Vague asks"],
            actions: ["Lead with paths"],
            lang: "en"
        )
        assertStructuredBlockquote(insightsEN, expectedCueSuffix: "My thoughts / question: ")
        XCTAssertTrue(insightsEN.hasPrefix("> **[Session Insights · Coaching Review]** (rev-42 · last 30d)\n"))
        XCTAssertTrue(insightsEN.contains("> Key friction: Bash retries; Vague asks"))
        XCTAssertTrue(insightsEN.contains("> Suggested actions: Lead with paths"))

        let insightsZH = HQPromptBuilder.insightsReview(
            reviewID: "rev-42",
            daysLabel: "近 30 天",
            headline: "有据提示降低了返工率。",
            friction: ["Bash 重试"],
            actions: ["先写目标路径"],
            lang: "zh"
        )
        assertStructuredBlockquote(insightsZH, expectedCueSuffix: "我的想法 / 问题：")
        XCTAssertTrue(insightsZH.hasPrefix("> **【会话洞察 · 深度复盘】** (rev-42 · 近 30 天)\n"))
        XCTAssertTrue(insightsZH.contains("> 主要摩擦：Bash 重试"))
        XCTAssertTrue(insightsZH.contains("> 可执行建议：先写目标路径"))

        // 3. Insights recommendation (EN & ZH)
        let recEN = HQPromptBuilder.insightsRecommendation(
            reviewID: "rev-42",
            topic: "workflows",
            title: "Lead with file paths",
            lesson: "Include exact paths in the first prompt.",
            evidence: "8% vs 35% rework",
            lang: "en"
        )
        assertStructuredBlockquote(recEN, expectedCueSuffix: "My thoughts / question: ")
        XCTAssertTrue(recEN.hasPrefix("> **[Session Insights · Recommendation]** Lead with file paths [@workflows · rev-42]\n"))
        XCTAssertTrue(recEN.contains("> Evidence: 8% vs 35% rework"))

        let recZH = HQPromptBuilder.insightsRecommendation(
            reviewID: "rev-42",
            topic: "workflows",
            title: "先给文件路径",
            lesson: "首轮 Prompt 附带精确文件路径。",
            evidence: "返工率 8% 对比 35%",
            lang: "zh"
        )
        assertStructuredBlockquote(recZH, expectedCueSuffix: "我的想法 / 问题：")
        XCTAssertTrue(recZH.hasPrefix("> **【会话洞察 · 建议】** 先给文件路径 [@workflows · rev-42]\n"))
        XCTAssertTrue(recZH.contains("> 依据：返工率 8% 对比 35%"))

        // 4. Board decision reply (EN & ZH)
        let boardEN = HQPromptBuilder.boardDecisionReply(number: 11, headline: "Approve v0.52 mobile build?", lang: "en")
        assertStructuredBlockquote(boardEN, expectedCueSuffix: "My reply: ")
        XCTAssertEqual(boardEN, "> **[Situation Board · Decision #11]** Approve v0.52 mobile build?\n\nMy reply: ")

        let boardZH = HQPromptBuilder.boardDecisionReply(number: 11, headline: "确认发布 v0.52 移动端？", lang: "zh")
        assertStructuredBlockquote(boardZH, expectedCueSuffix: "我的回复：")
        XCTAssertEqual(boardZH, "> **【态势板 · 待定 #11】** 确认发布 v0.52 移动端？\n\n我的回复：")

        // 5. Knowledge refine (EN & ZH)
        let kbEN = HQPromptBuilder.knowledgeRefine(entryID: "pitfalls/alias", title: "Interactive rm alias", lang: "en")
        assertStructuredBlockquote(
            kbEN,
            expectedCueSuffix: "Please refine this entry: keep 2–3 concise core rules at the top and consolidate remaining incident logs and citations under '## Evidence & history' (at most 3 items); if obsolete, recommend retiring it with a brief reason."
        )
        XCTAssertTrue(kbEN.hasPrefix("> **[Knowledge · pitfalls/alias]** Interactive rm alias\n\n"))

        let kbZH = HQPromptBuilder.knowledgeRefine(entryID: "pitfalls/alias", title: "交互式 rm 别名", lang: "zh")
        assertStructuredBlockquote(
            kbZH,
            expectedCueSuffix: "请精炼整理该条目：顶部保留 2–3 条简明核心规则，其余历史排查经过与出处归并到「## 证据与历史」（最多 3 条）；若已过时请直接建议退休并说明原因。"
        )
        XCTAssertTrue(kbZH.hasPrefix("> **【知识库 · pitfalls/alias】** 交互式 rm 别名\n\n"))

        // 6. Human input reply (with choice and empty choice, EN & ZH)
        let humanChoiceEN = HQPromptBuilder.humanInputReply(prompt: "Ship mobile build?", choice: "Yes, ship", lang: "en")
        assertStructuredBlockquote(humanChoiceEN, expectedCueSuffix: "Yes, ship")
        XCTAssertEqual(humanChoiceEN, "> **[Question]** Ship mobile build?\n\nYes, ship")

        let humanEmptyZH = HQPromptBuilder.humanInputReply(prompt: "是否发布移动端？\n请确认范围", choice: "", lang: "zh")
        assertStructuredBlockquote(humanEmptyZH, expectedCueSuffix: "我的回复：")
        XCTAssertEqual(humanEmptyZH, "> **【待确认问题】** 是否发布移动端？\n> 请确认范围\n\n我的回复：")

        // 7. MultilineMessageField moves caret to the very end (never pinned at 0) on prefill.
        final class HostState: ObservableObject {
            @Published var text = ""
            @Published var focusKey = "global/0"
        }
        struct HostView: View {
            @ObservedObject var state: HostState
            var body: some View {
                MultilineMessageField(
                    text: $state.text,
                    label: "HQ",
                    help: "Send",
                    canSend: { !state.text.isEmpty },
                    onSend: {},
                    focusKey: state.focusKey
                )
                .frame(width: 460, height: 84)
            }
        }

        let state = HostState()
        let hosting = NSHostingController(rootView: HostView(state: state))
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 480, height: 120),
            styleMask: [.titled],
            backing: .buffered,
            defer: false
        )
        window.isReleasedWhenClosed = false
        window.contentViewController = hosting
        window.orderFront(nil)
        window.displayIfNeeded()
        defer { window.close() }

        try await Task.sleep(nanoseconds: 80_000_000)
        hosting.view.layoutSubtreeIfNeeded()
        let note = try XCTUnwrap(NativeUIProbe.views(MessageTextView.self, in: hosting.view).first)
        XCTAssertEqual(note.string, "")
        XCTAssertEqual(note.selectedRange().location, 0)

        // Programmatically prefill a multi-line structured prompt from empty.
        let prefill = insightsZH
        state.text = prefill
        state.focusKey = "global/1"
        try await HQChoiceTestSupport.waitUntil {
            note.string == prefill && note.selectedRange().location == (prefill as NSString).length
        }
        XCTAssertEqual(note.string, prefill)
        XCTAssertEqual(note.selectedRange().location, (prefill as NSString).length)
        XCTAssertEqual(note.selectedRange().length, 0)
        XCTAssertGreaterThan(note.selectedRange().location, 0)

        // Replacing an existing prefill with another structured prompt (even shorter) when focusKey bumps
        // must also place the caret at the end of the replacement.
        let replacement = boardEN
        state.text = replacement
        state.focusKey = "global/2"
        try await HQChoiceTestSupport.waitUntil {
            note.string == replacement && note.selectedRange().location == (replacement as NSString).length
        }
        XCTAssertEqual(note.selectedRange().location, (replacement as NSString).length)
        XCTAssertEqual(note.selectedRange().length, 0)
    }

    // SUH-004: Manual cursor placement and editing clear stale moveCaretToEndOnFocus so refocusing keeps user caret.
    func testSUH004_StaleMoveCaretFlagDoesNotYankManualEditsOnRefocus() async throws {
        final class HostState: ObservableObject {
            @Published var text = ""
            @Published var focusKey = "matter-a/0"
        }
        struct HostView: View {
            @ObservedObject var state: HostState
            var body: some View {
                MultilineMessageField(
                    text: $state.text,
                    label: "HQ",
                    help: "Send",
                    canSend: { !state.text.isEmpty },
                    onSend: {},
                    focusKey: state.focusKey
                )
                .frame(width: 460, height: 84)
            }
        }

        let state = HostState()
        let hosting = NSHostingController(rootView: HostView(state: state))
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 480, height: 120),
            styleMask: [.titled],
            backing: .buffered,
            defer: false
        )
        window.isReleasedWhenClosed = false
        window.contentViewController = hosting
        window.orderFront(nil)
        window.displayIfNeeded()
        defer { window.close() }

        try await Task.sleep(nanoseconds: 80_000_000)
        hosting.view.layoutSubtreeIfNeeded()
        let note = try XCTUnwrap(NativeUIProbe.views(MessageTextView.self, in: hosting.view).first)

        // Make the composer first responder before updating text programmatically (simulating live editing/prefill).
        XCTAssertTrue(window.makeFirstResponder(note))
        state.text = "Hello world"
        try await HQChoiceTestSupport.waitUntil { note.string == "Hello world" }
        XCTAssertFalse(
            note.moveCaretToEndOnFocus,
            "An already-focused composer without focusPending must not leave moveCaretToEndOnFocus armed"
        )

        // User moves the caret into the middle of the text and edits; flag must stay cleared.
        note.moveCaretToEndOnFocus = true
        note.setSelectedRange(NSRange(location: 5, length: 0))
        NotificationCenter.default.post(name: NSTextView.didChangeSelectionNotification, object: note)
        XCTAssertFalse(note.moveCaretToEndOnFocus)

        // Bumping focusKey (e.g. clicking Add Guidance) must not yank the caret from offset 5 to the end.
        state.focusKey = "matter-a/1"
        try await Task.sleep(nanoseconds: 100_000_000)
        XCTAssertEqual(note.selectedRange().location, 5)
    }
}
