import AppKit
import Combine
import SwiftUI
import XCTest

@testable import GtmuxBar

@MainActor final class HQChatPresentationTests: XCTestCase {
    private var calendar: Calendar {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = TimeZone(secondsFromGMT: 0)!
        return c
    }
    private func at(_ iso: String) -> Int64 { HQChatTimeline.timestamp(iso)! }

    func testSeparatorsUseSuccessiveValidSourceTimesAndFifteenMinuteBoundary() {
        let first = at("2026-10-15T09:00:00Z")
        let values: [Int64?] = [nil, first, first + 14 * 60, nil, 0, first + 28 * 60, first + 43 * 60]
        let result = HQChatTimeline.separators(values, calendar: calendar)
        XCTAssertEqual(result.map { $0 != nil }, [false, true, false, false, false, false, true])
        XCTAssertEqual(result.last!!, Date(timeIntervalSince1970: TimeInterval(first + 43 * 60)))
        XCTAssertEqual(HQChatTimeline.separators([], calendar: calendar).count, 0)
        XCTAssertNil(HQChatTimeline.timestamp("not-a-clock"))
        XCTAssertNil(HQChatTimeline.timestamp(nil))
        XCTAssertEqual(HQChatTimeline.timestamp("2026-10-15T09:00:00.123Z"), first)
    }
    func testMidnightCreatesSeparatorWithoutInventingClocksForUnknownRows() {
        let before = at("2026-10-14T23:59:00Z")
        let after = at("2026-10-15T00:01:00Z")
        let dates = HQChatTimeline.separators([before, nil, after], calendar: calendar)
        XCTAssertEqual(dates.map { $0 != nil }, [true, false, true])
        let now = Date(timeIntervalSince1970: TimeInterval(after + 3600))
        XCTAssertEqual(HQChatTimeline.label(dates[0]!, zh: false, now: now, calendar: calendar), "Yesterday 23:59")
        XCTAssertEqual(HQChatTimeline.label(dates[2]!, zh: true, now: now, calendar: calendar), "今天 00:01")
        let old = Date(timeIntervalSince1970: TimeInterval(at("2025-01-03T12:04:00Z")))
        XCTAssertEqual(HQChatTimeline.label(old, zh: false, now: now, calendar: calendar), "Jan 3 2025, 12:04")
    }
    func testCopyPreservesFullMarkdownAndFeedbackResetsAndReportsFailure() async throws {
        var copied: String?
        let feedback = HQChatCopyFeedback(
            delay: 10_000_000,
            write: {
                copied = $0
                return true
            })
        let body = "## Result\n\n**Bold** and `code`\n\n" + String(repeating: "Full reply.\n", count: 300)
        // Observe the reset itself: a fixed 25ms sleep raced the scheduled MainActor
        // task on a busy CI runner, even with a 10ms feedback delay.
        let reset = expectation(description: "copy feedback resets")
        let subscription = feedback.$state.dropFirst().filter { $0 == .ready }.prefix(1).sink { _ in reset.fulfill() }
        defer { subscription.cancel() }
        feedback.copy(body)
        XCTAssertEqual(copied, body)
        XCTAssertEqual(feedback.state, .copied)
        await fulfillment(of: [reset], timeout: 2)
        XCTAssertEqual(feedback.state, .ready)
        let failed = HQChatCopyFeedback(write: { _ in false })
        failed.copy("unavailable clipboard")
        XCTAssertEqual(failed.state, .failed)
        failed.clear()
        XCTAssertEqual(failed.state, .ready)
    }
    // Projection coverage, not live accessibility acceptance. The isolated UI preview
    // separately checks that the seam and public text are both actually rendered.
    func testSeamTurnRetainsPublicTextAndSourceClockInTimeline() throws {
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        let detail = try decoder.decode(
            HQWorkspaceDetail.self,
            from: Data(
                #"{"schema":1,"messages":[],"turns":[{"prompt":"Prompt after rotation","response":"Reply after rotation","time":"2026-10-15T09:00:00Z","session_break":{"kind":"new","at":100}}],"earlier_available":false,"changes":[],"events":[],"warnings":[]}"#
                    .utf8))
        let row = try XCTUnwrap(HQConversationRow.rows(detail).first)
        XCTAssertEqual(row.turn?.prompt, "Prompt after rotation")
        XCTAssertEqual(row.turn?.response, "Reply after rotation")
        XCTAssertEqual(row.turn?.sessionBreak?.kind, "new")
        XCTAssertEqual(row.at, at("2026-10-15T09:00:00Z"))
    }

    func testR3H002SystemWakePromptParityWithCoordinationEnvelopesAndQuotes() {
        let systemCases = [
            "[gtmux HQ inbox notice req-1; HQ coordination]\n[gtmux HQ coordination] Read inbox",
            "[gtmux HQ coordination] New replies available.\nSecond line",
            "[gtmux HQ reply to agent request req-2; source %5]\nProceed with verification",
            "[gtmux agent note] HQ is available for async reports.\nDetails",
            "[gtmux goal-step s1; action a1; ref r1]\nExecute step",
            "[gtmux relay req-3]\nPayload line",
            "<system-reminder>hook note</system-reminder>\n» · gtmux·tick │ 1 pending\n[gtmux session binding] 0123456789abcdef0123456789abcdef",
            "<task-notification><task-id>t1</task-id></task-notification>\n» ◆ gtmux·waiting %14 │ goal:\"line 1\n» · gtmux·tick\" · #112233",
        ]
        for s in systemCases {
            XCTAssertTrue(isSystemWakePrompt(s), "Expected system wake for: \(s)")
        }

        let humanCases = [
            "[gtmux workspace message msg-1; matter fleet]\nPlease review PR #2142",
            "<system-reminder>ctx</system-reminder>\n[gtmux workspace message msg-2; matter auth]\nFix auth bug",
            "» ◆ gtmux·waiting %14 │ goal:\"check why\n» · gtmux·tick\" · #112233\nUser typed follow-up instruction",
            "Explain why [gtmux goal-step 1] fired",
        ]
        for s in humanCases {
            XCTAssertFalse(isSystemWakePrompt(s), "Expected human prompt for: \(s)")
        }
    }
}
