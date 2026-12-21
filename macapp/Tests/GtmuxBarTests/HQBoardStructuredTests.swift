import AppKit
import SwiftUI
import XCTest
@testable import GtmuxBar

// SBP-004: Situation Board macOS sidebar promotion, structured payload decoding,
// same-second store refresh, content-derived outline IDs, Markdown strikethrough/<br>,
// and executive briefing presentation & layout verification.
@MainActor final class HQBoardStructuredTests: XCTestCase {
    private let structuredBoardJSON = """
    {
      "exists": true,
      "updated_at": 1760000000,
      "text": "# Situation Board\\n\\n## ① Now — live panes\\n| pane | doing |\\n|---|---|\\n| `%16` | polish board |\\n\\n## ② Handoff log\\n### 2026-12-10\\n- 02:52 Shipped structured API (`%16`)",
      "structured": {
        "version": 1,
        "freshness": {
          "updated_at": 1760000000,
          "age_sec": 300,
          "stale": false,
          "bytes": 12000,
          "lines": 64,
          "oversize": false
        },
        "fleet": {
          "total_live": 14,
          "waiting": 1,
          "working": 2,
          "errored": 0,
          "idle": 11,
          "shell": 1,
          "tracked_panes": 14,
          "decisions": 1,
          "open_proposals": 0,
          "active_matters": 7,
          "resource_tier": "red",
          "resource_summary": "disk 12 GB free",
          "hq_verdict": "needs_you",
          "drift_untracked": 1,
          "drift_gone": 0
        },
        "decisions": [
          {
            "id": "d-11",
            "number": 11,
            "group": "Release",
            "headline": "Approve v0.52 mobile build?",
            "detail": "Ready on branch; ~~old plan~~<br/>new plan verified on `%16`.",
            "has_suggestion": true,
            "matter_id": "matter-rel"
          }
        ],
        "panes": [
          {
            "id": "pane-idle",
            "pane_id": "%20",
            "pane_ids": ["%20"],
            "loc": "docs:0.0",
            "doing": "Docs check",
            "state": "Standing by",
            "headline": "Standing by",
            "live_present": true,
            "live_status": "idle",
            "live_agent": "claude",
            "category": "idle"
          },
          {
            "id": "pane-shell",
            "pane_id": "%30",
            "loc": "shell:0.0",
            "doing": "zsh",
            "headline": "Idle shell",
            "live_present": true,
            "live_status": "none",
            "category": "shell"
          },
          {
            "id": "pane-active",
            "pane_id": "%16",
            "pane_ids": ["%16"],
            "loc": "gtmux:0.0",
            "doing": "Board polish",
            "dispatched_by": "HQ",
            "priority": "P1",
            "state": "Implementing executive view<br/>Adding tests",
            "headline": "Implementing executive view",
            "live_present": true,
            "live_status": "working",
            "live_agent": "agy",
            "live_since_sec": 45,
            "category": "active"
          },
          {
            "id": "pane-attn",
            "pane_id": "%7",
            "loc": "release:1.0",
            "doing": "Publish gate",
            "headline": "Waiting on signing approval",
            "your_call": "Confirm release tag",
            "live_present": true,
            "live_status": "waiting",
            "live_agent": "codex",
            "category": "attention"
          },
          {
            "id": "pane-hq",
            "pane_id": "%1",
            "loc": "hq:0.0",
            "doing": "HQ Supervisor",
            "headline": "Watching fleet",
            "live_present": true,
            "live_status": "idle",
            "live_agent": "codex",
            "live_role": "supervisor",
            "category": "supervisor"
          }
        ],
        "reaped": [
          {
            "id": "pane-reaped",
            "pane_id": "%9",
            "loc": "old:0.0",
            "doing": "Old experiment",
            "headline": "~~Cancelled~~ merged",
            "category": "reaped",
            "is_reaped": true
          }
        ],
        "untracked_panes": [
          {
            "pane_id": "%99",
            "loc": "scratch:0.0",
            "agent": "codex",
            "status": "waiting",
            "task": "Ad-hoc triage",
            "since_sec": 15
          }
        ],
        "handoffs": [
          {
            "id": "ho-2026-12-10",
            "date": "2026-12-10",
            "title": "Board overhaul",
            "entries": [
              {
                "id": "he-1",
                "time": "02:52",
                "headline": "Shipped structured parser",
                "body": "Correlated live fleet with `%16`<br/>Added unit tests.",
                "panes": ["%16"]
              }
            ]
          },
          {
            "id": "ho-2026-12-09",
            "date": "2026-12-09",
            "title": "Earlier prep",
            "body": "Prepared initial schema."
          }
        ],
        "standing": [
          {
            "id": "st-1",
            "label": "Release policy",
            "body": "Preserve regional access rules."
          }
        ],
        "extra_sections": [
          {
            "id": "sec-1",
            "level": 2,
            "title": "Scratchpad",
            "body": "Temporary notes."
          }
        ]
      }
    }
    """

    // SBP-004
    func testSidebarIncludesSituationBoardWithLocalizedTitles() {
        let original = L10n.shared.mode
        defer { L10n.shared.mode = original }

        XCTAssertTrue(HQResourcePage.sidebarPages.contains(.board))
        XCTAssertEqual(HQResourcePage.sidebarPages.first, .board)

        L10n.shared.mode = .en
        XCTAssertEqual(HQResourcePage.board.title(.shared), "Situation Board")

        L10n.shared.mode = .zh
        XCTAssertEqual(HQResourcePage.board.title(.shared), "态势板")
    }

    // SBP-004
    func testBoardDocDecodesStructuredPayloadAndRemainsBackwardCompatible() throws {
        let doc = try JSONDecoder().decode(BoardDoc.self, from: Data(structuredBoardJSON.utf8))
        XCTAssertTrue(doc.exists)
        XCTAssertEqual(doc.updatedAt, 1760000000)

        let structured = try XCTUnwrap(doc.structured)
        XCTAssertEqual(structured.version, 1)
        XCTAssertEqual(structured.freshness.lines, 64)
        XCTAssertFalse(structured.freshness.stale)
        XCTAssertEqual(structured.fleet.totalLive, 14)
        XCTAssertEqual(structured.fleet.resourceTier, "red")
        XCTAssertEqual(structured.fleet.resourceSummary, "disk 12 GB free")
        XCTAssertEqual(structured.fleet.hqVerdict, "needs_you")
        XCTAssertEqual(structured.decisions.count, 1)
        XCTAssertEqual(structured.decisions[0].number, 11)
        XCTAssertTrue(structured.decisions[0].hasSuggestion)
        XCTAssertEqual(structured.panes.count, 5)
        XCTAssertEqual(structured.reaped.count, 1)
        XCTAssertEqual(structured.untrackedPanes.map(\.paneId), ["%99"])
        XCTAssertEqual(structured.handoffs.count, 2)
        XCTAssertEqual(structured.handoffs[0].entries.first?.panes, ["%16"])
        XCTAssertEqual(structured.standing.first?.label, "Release policy")
        XCTAssertEqual(structured.extraSections.first?.title, "Scratchpad")

        // Older CLI omits `structured` completely.
        let legacyJSON = ###"{"exists":true,"updated_at":1760000000,"text":"## ① Now\nhello"}"###
        let legacy = try JSONDecoder().decode(BoardDoc.self, from: Data(legacyJSON.utf8))
        XCTAssertTrue(legacy.exists)
        XCTAssertNil(legacy.structured)
        XCTAssertEqual(legacy.text, "## ① Now\nhello")
    }

    // SBP-004
    func testResourceStoreRefreshesSameSecondBoardTextAndStructuredChanges() async throws {
        let lock = NSLock()
        var currentPayload = #"{"exists":true,"updated_at":1760000000,"text":"v1"}"#
        let store = HQResourceStore(read: { args in
            guard args == ["hq", "--board", "--json"] else { return nil }
            let json = lock.withLock { currentPayload }
            return Data(json.utf8)
        })
        store.start(page: .board)
        for _ in 0..<200 {
            if store.refreshingPages.isEmpty { break }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        XCTAssertEqual(store.board?.text, "v1")

        // Same `updated_at`, updated text and structured payload must still publish.
        let updatedPayload = structuredBoardJSON
        lock.withLock { currentPayload = updatedPayload }
        store.refresh()
        for _ in 0..<200 {
            if store.refreshingPages.isEmpty && store.board?.structured != nil { break }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        store.stop()
        XCTAssertEqual(store.board?.updatedAt, 1760000000)
        XCTAssertEqual(store.board?.structured?.fleet.working, 2)
    }

    // SBP-004
    func testExecutiveFleetSortingDrawersAndFiltering() throws {
        let doc = try JSONDecoder().decode(BoardDoc.self, from: Data(structuredBoardJSON.utf8))
        let structured = try XCTUnwrap(doc.structured)

        let ordered = HQBoardPresentation.primaryPanes(from: structured, filter: .all, query: "")
        XCTAssertEqual(ordered.map(\.id), ["pane-attn", "pane-active", "pane-hq", "pane-idle"])

        let shells = HQBoardPresentation.shellPanes(from: structured, filter: .all, query: "")
        XCTAssertEqual(shells.map(\.id), ["pane-shell"])

        let reaped = HQBoardPresentation.reapedPanes(from: structured, filter: .all, query: "")
        XCTAssertEqual(reaped.map(\.id), ["pane-reaped"])

        let activeOnly = HQBoardPresentation.primaryPanes(from: structured, filter: .active, query: "")
        XCTAssertEqual(activeOnly.map(\.paneId), ["%16"])

        let searched = HQBoardPresentation.handoffs(from: structured, filter: .all, query: "%16")
        XCTAssertEqual(searched.count, 1)
        XCTAssertEqual(searched[0].id, "ho-2026-12-10")
        XCTAssertEqual(searched[0].entries.count, 1)
    }

    // SBP-004
    func testOutlineIDsStayStableAcrossPrependsAndMarkdownHandlesStrikethroughAndBreaks() {
        let v1 = BoardOutline.parse("## ② Handoff log\n### 2026-12-09\n~~old~~<br/>kept\n")
        let v2 = BoardOutline.parse("## ② Handoff log\n### 2026-12-10\nnew entry\n### 2026-12-09\n~~old~~<br/>kept\n")
        XCTAssertEqual(v1[0].id, v2[0].id)
        XCTAssertEqual(v1[0].children[0].id, v2[0].children[1].id)

        let spans = Markdown.parseInline("~~removed~~<br>next line<br />end")
        XCTAssertEqual(spans, [.strikethrough("removed"), .text("\nnext line\nend")])
    }

    // SBP-004
    func testStructuredBoardViewFitsCompactAndWideWidthsInBothAppearances() async throws {
        let json = structuredBoardJSON
        let store = HQResourceStore(read: { args in
            args == ["hq", "--board", "--json"] ? Data(json.utf8) : nil
        })
        store.start(page: .board)
        for _ in 0..<200 {
            if store.refreshingPages.isEmpty && store.board != nil { break }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        store.stop()
        XCTAssertNotNil(store.board?.structured)

        for scheme in [ColorScheme.light, .dark] {
            let host = NSHostingView(
                rootView: HQBoardView(l10n: .shared, store: store)
                    .environment(\.colorScheme, scheme)
                    .font(HQTypography.body)
                    .environment(\.markdownTypography, .workspace)
            )
            for width in [CGFloat(640), 900, 1100] {
                host.frame = NSRect(x: 0, y: 0, width: width, height: 760)
                host.layoutSubtreeIfNeeded()
                XCTAssertLessThanOrEqual(host.fittingSize.width, width + 1, "Overflow at \(width) in \(scheme)")
            }
        }
    }

    // HBNS-004
    func testHBNS004_BoardDocDecodesExplicitNullArraySlicesCleanly() throws {
        let nullSlicesJSON = """
        {
          "exists": true,
          "updated_at": 1760000100,
          "text": "# Board",
          "structured": {
            "version": 1,
            "freshness": null,
            "fleet": null,
            "decisions": null,
            "panes": [
              {
                "id": "p-1",
                "pane_id": "%16",
                "pane_ids": null,
                "doing": "Fix crash",
                "headline": "Working",
                "live_present": true,
                "category": "active"
              }
            ],
            "reaped": null,
            "untracked_panes": null,
            "handoffs": [
              {
                "id": "ho-prose",
                "date": "2026-12-20",
                "title": "2026-12-20 Archive",
                "entries": null,
                "body": "Compacted older entries."
              }
            ],
            "standing": null,
            "extra_sections": null
          }
        }
        """
        let doc = try JSONDecoder().decode(BoardDoc.self, from: Data(nullSlicesJSON.utf8))
        let structured = try XCTUnwrap(doc.structured)
        XCTAssertEqual(structured.decisions, [])
        XCTAssertEqual(structured.reaped, [])
        XCTAssertEqual(structured.untrackedPanes, [])
        XCTAssertEqual(structured.standing, [])
        XCTAssertEqual(structured.extraSections, [])
        XCTAssertEqual(structured.panes.count, 1)
        XCTAssertEqual(structured.panes[0].paneIds, [])
        XCTAssertEqual(structured.handoffs.count, 1)
        XCTAssertEqual(structured.handoffs[0].entries, [])
        XCTAssertEqual(structured.handoffs[0].body, "Compacted older entries.")
    }
}
