import XCTest
@testable import GtmuxBar

/// The board is written in markdown and the Mac was showing its source. These pin the
/// shapes the real board actually contains — measured on it: 1 `#`, 2 `##`, 72 `###`, one
/// 6-column table, 50 bullets, 254 lines carrying inline code, 45 with bold.
final class MarkdownTests: XCTestCase {
    func testInlineCodeAndBold() {
        XCTAssertEqual(Markdown.parseInline("旧 `%12` → 新 `%6`"),
                       [.text("旧 "), .code("%12"), .text(" → 新 "), .code("%6")])
        XCTAssertEqual(Markdown.parseInline("**船数 17**(现取)"),
                       [.bold("船数 17"), .text("(现取)")])
    }

    func testWikiLinksAreEdgesNotText() {
        // The knowledge base cross-references its own entries. Printed as literal brackets
        // they are noise AND they hide the structure the reader could follow.
        XCTAssertEqual(Markdown.parseInline("见 [[topic-split-is-not-duplication]] 一条"),
                       [.text("见 "), .link("topic-split-is-not-duplication"), .text(" 一条")])
        // A single bracket is ordinary punctuation and stays put.
        XCTAssertEqual(Markdown.parseInline("[not a link]"), [.text("[not a link]")])
        XCTAssertEqual(Markdown.parseInline("[[unclosed"), [.text("[[unclosed")])
    }

    func testAnUnmatchedMarkerStaysLiteral() {
        // Guessing where a run ends would silently restyle the rest of the sentence.
        XCTAssertEqual(Markdown.parseInline("a ` b"), [.text("a ` b")])
        XCTAssertEqual(Markdown.parseInline("100% ** done"), [.text("100% ** done")])
        XCTAssertEqual(Markdown.parseInline("keep ~~ unmatched"), [.text("keep ~~ unmatched")])
    }

    func testStrikethroughAndHTMLBreakInlineParsing() {
        XCTAssertEqual(
            Markdown.parseInline("status ~~retired~~ active"),
            [.text("status "), .strikethrough("retired"), .text(" active")]
        )
        XCTAssertEqual(
            Markdown.parseInline("first line<br>second line<br/>third <br /> fourth"),
            [.text("first line\nsecond line\nthird\nfourth")]
        )
        XCTAssertEqual(mdPlain(Markdown.parseInline("~~done~~<br/>next")), "done\nnext")
        XCTAssertEqual(mdPlainLength(Markdown.parseInline("~~done~~")), 4)
    }

    func testHeadingsKeepTheirLevel() {
        let blocks = Markdown.parseBlocks("# 态势板\n\n## ① 现状\n\n### %7\n")
        XCTAssertEqual(blocks, [
            .heading(level: 1, spans: [.text("态势板")]),
            .heading(level: 2, spans: [.text("① 现状")]),
            .heading(level: 3, spans: [.text("%7")]),
        ])
    }

    func testTheBoardsTableParsesIntoHeaderAndRows() {
        let md = """
        | pane | loc | 在做什么 |
        |---|---|---|
        | `%7` | infra:0.0 | 答了第四问 |
        | `%10` | infra:1.0 | 发 changelog |
        """
        guard case let .table(header, rows)? = Markdown.parseBlocks(md).first else {
            return XCTFail("expected a table, got \(Markdown.parseBlocks(md))")
        }
        XCTAssertEqual(header.count, 3)
        XCTAssertEqual(rows.count, 2)
        XCTAssertEqual(rows[0][0], [.code("%7")])
        XCTAssertEqual(rows[1][2], [.text("发 changelog")])
    }

    func testPipesWithoutASeparatorAreProse() {
        // `a | b` in a sentence is not a table, and treating it as one would eat the line.
        let blocks = Markdown.parseBlocks("| this is just | a line with pipes\n")
        guard case .paragraph = blocks.first else {
            return XCTFail("expected a paragraph, got \(blocks)")
        }
    }

    func testBulletsGroupAndBreak() {
        let blocks = Markdown.parseBlocks("- one\n- two\n\npara\n\n- three\n")
        XCTAssertEqual(blocks.count, 3)
        if case let .bullets(items) = blocks[0] {
            XCTAssertEqual(items.count, 2)
        } else {
            XCTFail("first block is not a bullet list: \(blocks[0])")
        }
        if case let .bullets(items) = blocks[2] {
            XCTAssertEqual(items.count, 1, "a list after a paragraph is its own list")
        } else {
            XCTFail("third block is not a bullet list: \(blocks[2])")
        }
    }

    // Mirrors mobileapp/src/ui/markdown.test.ts: the same three cases, the same document.
    func testOrderedListsParseWithTheirStart() {
        let blocks = Markdown.parseBlocks("1. first\n2. second")
        XCTAssertEqual(blocks, [.ordered([[.text("first")], [.text("second")]], start: 1)])
        let fromThree = Markdown.parseBlocks("3. third\n4. fourth")
        XCTAssertEqual(fromThree, [.ordered([[.text("third")], [.text("fourth")]], start: 3)])
    }

    func testAListItemAbsorbsItsContinuationLines() {
        // The board's "还等你定的" section: numbered items whose prose wraps onto indented
        // lines. Each wrapped line used to end the list and the Mac ran "1. … 2. … 3. …"
        // together as one paragraph (2026-09-13); the phone learned this on 2026-08-09.
        let blocks = Markdown.parseBlocks("1. first item\n   wrapped prose under it\n2. second item\n3. third")
        XCTAssertEqual(blocks.count, 1)
        XCTAssertEqual(blocks[0], .ordered([
            [.text("first item wrapped prose under it")], [.text("second item")], [.text("third")],
        ], start: 1))
        let bullets = Markdown.parseBlocks("- first\n  more of first\n- second")
        XCTAssertEqual(bullets, [.bullets([[.text("first more of first")], [.text("second")]])])
    }

    func testContinuationDoesNotSwallowTheNextBlock() {
        // A blank line, a heading, a fence or a table after an item still ends the list.
        let blocks = Markdown.parseBlocks("1. one\n\npara\n2. two\n## head\n- b\n| a | b |\n|---|---|\n| 1 | 2 |")
        XCTAssertEqual(blocks.count, 6)
        XCTAssertEqual(blocks[0], .ordered([[.text("one")]], start: 1))
        XCTAssertEqual(blocks[1], .paragraph([.text("para")]))
        XCTAssertEqual(blocks[2], .ordered([[.text("two")]], start: 2))
        XCTAssertEqual(blocks[3], .heading(level: 2, spans: [.text("head")]))
        XCTAssertEqual(blocks[4], .bullets([[.text("b")]]))
        if case .table = blocks[5] {} else { XCTFail("a table after a list is still a table: \(blocks[5])") }
    }

    func testAFenceKeepsItsContentVerbatim() {
        let blocks = Markdown.parseBlocks("```sh\ngtmux hq --board\n  indented\n```\n")
        XCTAssertEqual(blocks, [.code("gtmux hq --board\n  indented")])
    }

    func testAnUnclosedFenceStillYieldsItsContent() {
        // Truncated output is exactly when a reader most wants to see what there is.
        XCTAssertEqual(Markdown.parseBlocks("```\nhalf a thing\n"), [.code("half a thing")])
    }
}

// The board opens with `<!-- 写法规则:一格一句话… -->`, a note HQ leaves for whoever edits
// it next. Rendered, it was the first thing under the section heading: an instruction
// addressed to someone else, in the most prominent place on the page. Both surfaces
// showed it; both strip it, and these cases mirror the TS twin's.
final class MarkdownCommentTests: XCTestCase {
    func testDropsAnHTMLComment() {
        let blocks = Markdown.parseBlocks("<!-- 写法规则:一格一句话 -->\n\nreal content")
        XCTAssertFalse("\(blocks)".contains("写法规则"))
        XCTAssertTrue("\(blocks)".contains("real content"))
    }

    func testHandlesOneThatOpensAndClosesMidLine() {
        XCTAssertEqual(Markdown.stripComments("before <!-- x --> after"), "before  after")
    }

    func testHandlesSeveralAndAMultiLineOne() {
        XCTAssertEqual(Markdown.stripComments("a<!--1-->b<!--\n2\n-->c"), "abc")
    }

    func testKeepsTheTextAfterAnUnterminatedComment() {
        // HTML would call the rest a comment. The board is written by hand, and a typo'd
        // opener would then blank it from that point with nothing on screen to say why.
        XCTAssertEqual(Markdown.stripComments("keep <!-- this too"), "keep <!-- this too")
    }

    func testLeavesOrdinaryAngleBracketsAlone() {
        XCTAssertEqual(Markdown.stripComments("a < b and c > d"), "a < b and c > d")
    }
}
