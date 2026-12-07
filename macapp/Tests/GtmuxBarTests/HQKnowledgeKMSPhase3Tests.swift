import XCTest
@testable import GtmuxBar

final class HQKnowledgeKMSPhase3Tests: XCTestCase {
    private func makeEntry(id: String, sensitive: Bool = false) -> KBEntry {
        KBEntry(
            id: id,
            topic: "pitfalls",
            title: "Entry \(id)",
            at: 1_700_000_000,
            promotedAt: nil,
            landedAt: nil,
            promoteWhy: nil,
            promoteTarget: nil,
            landedRef: nil,
            body: sensitive ? "" : "Body text",
            sensitive: sensitive,
            revision: "rev-abc123"
        )
    }

    func testKBP3004ReviseAndHistoryCLIBuildersAndHistoryJSONDecode() throws {
        XCTAssertEqual(
            knowledgeReviseArgv(
                id: "pitfalls/cas-mac",
                baseRevision: "rev-abc123",
                title: "Updated title",
                bodyFile: "/tmp/body.md",
                why: "fix typo"
            ),
            [
                "knowledge", "revise", "pitfalls/cas-mac",
                "--revision", "rev-abc123",
                "--title", "Updated title",
                "--body-file", "/tmp/body.md",
                "--why", "fix typo",
                "--json",
            ]
        )

        // Empty why omits --why flag.
        XCTAssertEqual(
            knowledgeReviseArgv(
                id: "pitfalls/cas-mac",
                baseRevision: "rev-abc123",
                title: "Updated title",
                bodyFile: "/tmp/body.md",
                why: "   "
            ),
            [
                "knowledge", "revise", "pitfalls/cas-mac",
                "--revision", "rev-abc123",
                "--title", "Updated title",
                "--body-file", "/tmp/body.md",
                "--json",
            ]
        )

        XCTAssertEqual(
            knowledgeHistoryArgv(id: "pitfalls/cas-mac"),
            ["knowledge", "history", "pitfalls/cas-mac", "--json"]
        )
        XCTAssertEqual(
            knowledgeHistoryArgv(id: "pitfalls/cas-mac", reveal: true),
            ["knowledge", "history", "pitfalls/cas-mac", "--json", "--reveal"]
        )

        let rawJSON = #"""
        {
          "id": "pitfalls/cas-mac",
          "revisions": [
            {"revision": "rev-2", "id": "pitfalls/cas-mac", "at": 2000, "op": "supersede", "title": "Updated", "why": "fix typo", "current": true},
            {"revision": "rev-1", "id": "pitfalls/cas-mac", "at": 1000, "op": "add", "title": "Initial"}
          ]
        }
        """#
        let payload = try JSONDecoder().decode(KBHistoryPayload.self, from: Data(rawJSON.utf8))
        XCTAssertEqual(payload.id, "pitfalls/cas-mac")
        XCTAssertEqual(payload.revisions.count, 2)
        XCTAssertEqual(payload.revisions[0].revision, "rev-2")
        XCTAssertEqual(payload.revisions[0].current, true)
        XCTAssertEqual(payload.revisions[1].op, "add")
    }

    func testKBP3004SensitiveEntryRequiresRevealBeforeEdit() {
        let normal = makeEntry(id: "pitfalls/normal", sensitive: false)
        let sensitive = makeEntry(id: "accounts/vault", sensitive: true)

        XCTAssertTrue(canEditKnowledgeEntry(normal, revealedIDs: []))
        XCTAssertFalse(canEditKnowledgeEntry(sensitive, revealedIDs: []))
        XCTAssertTrue(canEditKnowledgeEntry(sensitive, revealedIDs: ["accounts/vault"]))
    }
}
