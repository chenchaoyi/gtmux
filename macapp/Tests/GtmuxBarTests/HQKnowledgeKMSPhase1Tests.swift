import XCTest
@testable import GtmuxBar

final class HQKnowledgeKMSPhase1Tests: XCTestCase {
    private func decodeEntry(_ json: String) throws -> KBEntry {
        try JSONDecoder().decode(KBEntry.self, from: Data(json.utf8))
    }

    func testKBP1005MarkdownInlineParsesLinksItalicsAndWikilinks() {
        let spans = Markdown.parseInline("See *carefully* [docs](https://example.com) and [[alias-guard]] plus **bold**.")
        XCTAssertTrue(spans.contains(.italic("carefully")))
        XCTAssertTrue(spans.contains(.hyperlink(label: "docs", url: "https://example.com")))
        XCTAssertTrue(spans.contains(.link("alias-guard")))
        XCTAssertTrue(spans.contains(.bold("bold")))
        XCTAssertEqual(mdPlain(spans), "See carefully docs and alias-guard plus bold.")
    }

    func testKBP1005FilterViewsSortAndWikilinkResolution() throws {
        let e1 = try decodeEntry(#"{"id":"pitfalls/alias-guard","topic":"pitfalls","title":"Alias guard","at":100,"hits":6,"audience":"machine","landedAt":110}"#)
        let e2 = try decodeEntry(#"{"id":"accounts/prod-key","topic":"accounts","title":"Prod key","at":200,"hits":1,"sensitive":true}"#)
        let e3 = try decodeEntry(#"{"id":"workflows/retry","topic":"workflows","title":"Retry workflow","at":150,"hits":3}"#)
        let e4 = try decodeEntry(#"{"id":"pitfalls/retry","topic":"pitfalls","title":"Retry pitfall","at":160,"hits":2,"promotedAt":170,"audience":"hq"}"#)
        let all = [e1, e2, e3, e4]

        XCTAssertEqual(HQKnowledgeFilter.filterAndSort(all, view: .rules, topic: nil, query: "", sort: .hits).map(\.id), ["pitfalls/alias-guard", "pitfalls/retry"])
        XCTAssertEqual(HQKnowledgeFilter.filterAndSort(all, view: .vault, topic: nil, query: "", sort: .recent).map(\.id), ["accounts/prod-key"])
        XCTAssertEqual(HQKnowledgeFilter.filterAndSort(all, view: .inbox, topic: nil, query: "", sort: .recent).map(\.id), ["pitfalls/retry"])
        XCTAssertEqual(HQKnowledgeFilter.resolveWikilink("alias-guard", in: all), "pitfalls/alias-guard")
        XCTAssertEqual(HQKnowledgeFilter.resolveWikilink("workflows/retry", in: all), "workflows/retry")
        XCTAssertNil(HQKnowledgeFilter.resolveWikilink("retry", in: all))
    }

    func testKBP1005SensitiveEntryStaysMaskedUntilExplicitReveal() throws {
        var calls: [[String]] = []
        let store = HQResourceStore { args in
            calls.append(args)
            return Data(#"{"id":"accounts/prod-key","topic":"accounts","title":"Prod key","sensitive":true,"body":"decrypted-body"}"#.utf8)
        }
        let sensitive = try decodeEntry(#"{"id":"accounts/prod-key","topic":"accounts","title":"Prod key","sensitive":true}"#)

        // Default selection load MUST NOT auto-call --reveal.
        store.loadEntryDetail(sensitive)
        XCTAssertTrue(calls.isEmpty, "sensitive entry must remain masked until explicit reveal")

        // Explicit reveal triggers `knowledge show <id> --json --reveal`.
        let exp = expectation(description: "revealed")
        store.loadEntryDetail(sensitive, reveal: true)
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.15) {
            exp.fulfill()
        }
        wait(for: [exp], timeout: 2.0)
        XCTAssertEqual(calls.count, 1)
        XCTAssertTrue(calls[0].contains("--reveal"))
        XCTAssertTrue(store.revealedEntryIDs.contains("accounts/prod-key"))
    }

    func testKBP1005ConversationGroupsConsecutiveSignalTurns() throws {
        let decodeTurn: (String, Bool) throws -> HQChatTurn = { prompt, isSignal in
            let data = Data(#"{"prompt":"\#(prompt)","response":"ok","signal":\#(isSignal ? "true" : "false")}"#.utf8)
            return try JSONDecoder().decode(HQChatTurn.self, from: data)
        }
        let rows = [
            HQConversationRow(id: "s1", at: 100, turn: try decodeTurn("» gtmux·tick 1", true)),
            HQConversationRow(id: "s2", at: 101, turn: try decodeTurn("» gtmux·tick 2", true)),
            HQConversationRow(id: "s3", at: 102, turn: try decodeTurn("» gtmux·tick 3", true)),
            HQConversationRow(id: "s4", at: 103, turn: try decodeTurn("» gtmux·tick 4", true)),
            HQConversationRow(id: "u1", at: 104, turn: try decodeTurn("Real user question", false)),
        ]
        let groups = HQConversationRowGroup.group(rows, separators: [nil, nil, nil, nil, nil])
        XCTAssertEqual(groups.count, 2)
        if case .signalGroup(_, let turns, _) = groups[0] {
            XCTAssertEqual(turns.count, 4)
        } else {
            XCTFail("expected first group to collapse 4 consecutive signal turns")
        }
        if case .single(let row, _) = groups[1] {
            XCTAssertEqual(row.id, "u1")
        } else {
            XCTFail("expected normal user turn to remain standalone")
        }
    }
}
