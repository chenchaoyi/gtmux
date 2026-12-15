import XCTest
@testable import GtmuxBar

final class ReviewFlagTests: XCTestCase {
    func testAgentDecodingReviewFlagFieldsAndBackwardCompatibility() throws {
        let json = """
        [
          {
            "pane_id": "%1",
            "session": "api",
            "agent": "Claude Code",
            "status": "idle",
            "task": "finish review",
            "needs_review": true,
            "review_source": "manual",
            "review_at": 1700001234
          },
          {
            "pane_id": "%2",
            "session": "web",
            "agent": "Codex",
            "status": "idle",
            "task": "legacy payload"
          }
        ]
        """
        let decoded = try JSONDecoder().decode([Agent].self, from: Data(json.utf8))
        XCTAssertEqual(decoded.count, 2)
        XCTAssertTrue(decoded[0].needsReview)
        XCTAssertEqual(decoded[0].reviewSource, "manual")
        XCTAssertEqual(decoded[0].reviewAt, 1700001234)
        XCTAssertFalse(decoded[1].needsReview)
        XCTAssertNil(decoded[1].reviewSource)
        XCTAssertNil(decoded[1].reviewAt)
    }

    func testRadarSectionsPlaceNeedsReviewBetweenWaitingAndWorkingWithoutDuplicates() {
        var wait = Agent(paneID: "%1", session: "wait", agent: "Claude Code", status: "waiting", task: "approve")
        wait.needsReview = true
        wait.reviewSource = "manual"
        wait.reviewAt = 500

        var work = Agent(paneID: "%2", session: "work", agent: "Codex", status: "working", task: "building")
        work.needsReview = true
        work.reviewSource = "manual"
        work.reviewAt = 400

        var revOld = Agent(paneID: "%3", session: "old", agent: "Claude Code", status: "idle", task: "older review")
        revOld.needsReview = true
        revOld.reviewSource = "auto"
        revOld.reviewAt = 100

        var revNew = Agent(paneID: "%4", session: "new", agent: "Codex", status: "idle", task: "newer review")
        revNew.needsReview = true
        revNew.reviewSource = "manual"
        revNew.reviewAt = 300

        let plainIdle = Agent(paneID: "%5", session: "plain", agent: "Gemini", status: "idle", task: "already read")

        // Pure execution-state sections: Waiting -> Working -> Idle (no separate Needs review section).
        let secs = AgentStore.groupRadarSections([wait, work, revOld, revNew, plainIdle])
        XCTAssertEqual(secs.count, 3)

        XCTAssertEqual(secs[0].status, .waiting)
        XCTAssertFalse(secs[0].needsReview)
        XCTAssertEqual(secs[0].agents.map(\.paneID), ["%1"])

        XCTAssertEqual(secs[1].status, .working)
        XCTAssertFalse(secs[1].needsReview)
        XCTAssertEqual(secs[1].agents.map(\.paneID), ["%2"])

        // Unread idle panes float to the top of Idle sorted by reviewAt desc, followed by read idle panes.
        XCTAssertEqual(secs[2].status, .idle)
        XCTAssertFalse(secs[2].needsReview)
        XCTAssertTrue(secs[2].hasUnread)
        XCTAssertEqual(secs[2].agents.map(\.paneID), ["%4", "%3", "%5"])

        // Total panes across sections equals unique input panes (no duplicates).
        let allIDs = secs.flatMap { $0.agents.map(\.paneID) }
        XCTAssertEqual(Set(allIDs).count, allIDs.count)
    }

    func testNeedsReviewSectionDisappearsWhenEmpty() {
        let idle = Agent(paneID: "%5", session: "plain", agent: "Gemini", status: "idle", task: "done")
        let secs = AgentStore.groupRadarSections([idle])
        XCTAssertEqual(secs.count, 1)
        XCTAssertFalse(secs[0].needsReview)
        XCTAssertFalse(secs[0].hasUnread)
        XCTAssertEqual(secs[0].status, .idle)
    }

    func testReviewFlagRequestConstructionLocalAndRemote() throws {
        let ep = (baseURL: URL(string: "http://127.0.0.1:7777")!, token: "tok123")

        let localReq = try XCTUnwrap(ReviewFlagClient.request(pane: "%9", action: .autoClear, endpoint: ep))
        XCTAssertEqual(localReq.httpMethod, "POST")
        XCTAssertEqual(localReq.url?.path, "/api/review-flag")
        XCTAssertEqual(localReq.value(forHTTPHeaderField: "Authorization"), "Bearer tok123")
        let localBody = try XCTUnwrap(JSONSerialization.jsonObject(with: XCTUnwrap(localReq.httpBody)) as? [String: String])
        XCTAssertEqual(localBody["pane"], "%9")
        XCTAssertEqual(localBody["action"], "auto_clear")

        let remoteReq = try XCTUnwrap(ReviewFlagClient.request(pane: nil, action: .clearAll, remoteID: "srv-1", endpoint: ep))
        XCTAssertEqual(remoteReq.url?.path, "/api/remote/srv-1/api/review-flag")
        let remoteBody = try XCTUnwrap(JSONSerialization.jsonObject(with: XCTUnwrap(remoteReq.httpBody)) as? [String: String])
        XCTAssertNil(remoteBody["pane"])
        XCTAssertEqual(remoteBody["action"], "clear_all")
    }
}
