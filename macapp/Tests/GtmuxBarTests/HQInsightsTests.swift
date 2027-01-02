import AppKit
import SwiftUI
import XCTest

@testable import GtmuxBar

@MainActor
final class HQInsightsTests: XCTestCase {
    private static let populatedReportJSON = """
    {
      "generated_at": 1765370000,
      "days": 30,
      "filter_agent": "",
      "filter_project": "",
      "available_agents": ["claude", "codex"],
      "available_projects": ["gtmux", "mobileapp"],
      "index": {
        "last_sync_at": 1765369900,
        "tracked_files": 42,
        "index_bytes": 131072
      },
      "summary": {
        "sessions": 18,
        "prompts": 140,
        "turns": 162,
        "avg_turns": 9.0,
        "input_tokens": 2400000,
        "cached_tokens": 7600000,
        "output_tokens": 1200000,
        "total_tokens": 11200000,
        "cache_hit_rate": 0.76,
        "correction_count": 21,
        "correction_rate": 0.15,
        "high_friction_count": 2,
        "high_friction_rate": 0.111
      },
      "heatmap": {
        "grid": [
          [0,0,0,0,0,0,0,0,0,2,4,6,3,5,9,8,4,2,1,0,0,1,2,1],
          [0,0,0,0,0,0,0,0,0,1,3,5,2,4,7,6,3,1,0,0,0,0,1,0],
          [0,0,0,0,0,0,0,0,0,2,2,4,3,3,6,5,4,2,0,0,0,0,0,0],
          [0,0,0,0,0,0,0,0,0,1,3,4,2,4,5,5,2,1,0,0,0,0,0,0],
          [0,0,0,0,0,0,0,0,0,1,2,3,2,3,4,3,2,1,0,0,0,0,0,0],
          [0,0,0,0,0,0,0,0,0,0,1,2,1,1,2,1,1,0,0,0,0,0,0,0],
          [0,0,0,0,0,0,0,0,0,0,0,1,1,1,1,1,0,0,0,0,0,0,0,0]
        ],
        "max_cell": 9,
        "peak_hour_start": 14,
        "peak_hour_end": 17,
        "late_night_pct": 0.05,
        "weekend_pct": 0.11
      },
      "agents": [
        {"agent": "claude", "sessions": 11, "prompts": 91, "share": 0.65, "correction_rate": 0.12, "total_tokens": 7400000},
        {"agent": "codex", "sessions": 7, "prompts": 49, "share": 0.35, "correction_rate": 0.20, "total_tokens": 3800000}
      ],
      "projects": [
        {"project": "gtmux", "sessions": 14, "prompts": 110, "share": 0.785, "correction_rate": 0.14},
        {"project": "mobileapp", "sessions": 4, "prompts": 30, "share": 0.215, "correction_rate": 0.18}
      ],
      "prompt_buckets": [
        {"id": "grounded", "prompts": 50, "corrections": 4, "correction_rate": 0.08, "avg_turns": 1.1},
        {"id": "structured", "prompts": 40, "corrections": 5, "correction_rate": 0.125, "avg_turns": 1.2},
        {"id": "medium", "prompts": 30, "corrections": 5, "correction_rate": 0.167, "avg_turns": 1.3},
        {"id": "short_vague", "prompts": 20, "corrections": 7, "correction_rate": 0.35, "avg_turns": 1.8}
      ],
      "prompt_finding": "Grounded prompts (with screenshots/files/logs) rework at 8.0% vs 35.0% for short vague prompts.",
      "skills": [
        {"name": "/openspec-propose", "invocations": 14, "sessions": 9, "share": 0.56},
        {"name": "/code-review", "invocations": 11, "sessions": 8, "share": 0.44}
      ],
      "dormant_skills": [
        {"name": "legacy-migration"},
        {"name": "unused-helper"}
      ],
      "installed_skills_count": 4,
      "tools": [
        {"tool": "Bash", "calls": 180, "errors": 22, "failure_rate": 0.122, "loops": 2, "top_error": "exit status 1: build failed"},
        {"tool": "Read", "calls": 240, "errors": 2, "failure_rate": 0.008, "loops": 0}
      ],
      "friction_sessions": [
        {
          "session_id": "sess-hot-1",
          "agent": "codex",
          "project": "gtmux",
          "last_at": 1765368000,
          "prompts": 12,
          "turns": 44,
          "corrections": 5,
          "correction_rate": 0.417,
          "tool_errors": 9,
          "tool_loops": 2,
          "friction_score": 82,
          "friction_reasons": ["tool_loop:2", "high_rework:42%", "tool_errors:9", "long_rework_session"],
          "source_path": "/tmp/fake/sess-hot-1.jsonl"
        }
      ]
    }
    """

    private static let emptyReportJSON = """
    {
      "generated_at": 1765370000,
      "days": 7,
      "available_agents": [],
      "available_projects": [],
      "index": {"last_sync_at": 0, "tracked_files": 0, "index_bytes": 0},
      "summary": {
        "sessions": 0, "prompts": 0, "turns": 0, "avg_turns": 0,
        "input_tokens": 0, "cached_tokens": 0, "output_tokens": 0, "total_tokens": 0,
        "cache_hit_rate": 0, "correction_count": 0, "correction_rate": 0,
        "high_friction_count": 0, "high_friction_rate": 0
      },
      "heatmap": {"max_cell": 0, "peak_hour_start": 0, "peak_hour_end": 0, "late_night_pct": 0, "weekend_pct": 0},
      "agents": null,
      "projects": null,
      "prompt_buckets": [
        {"id": "grounded", "prompts": 0, "corrections": 0, "correction_rate": 0, "avg_turns": 0},
        {"id": "structured", "prompts": 0, "corrections": 0, "correction_rate": 0, "avg_turns": 0},
        {"id": "medium", "prompts": 0, "corrections": 0, "correction_rate": 0, "avg_turns": 0},
        {"id": "short_vague", "prompts": 0, "corrections": 0, "correction_rate": 0, "avg_turns": 0}
      ],
      "skills": null,
      "dormant_skills": null,
      "installed_skills_count": 0,
      "tools": null,
      "friction_sessions": null
    }
    """

    // INS-004
    func testINS004_InsightsDecodeAndResourcePageMetadata() async throws {
        let originalLang = L10n.shared.mode
        defer { L10n.shared.mode = originalLang }

        // Verify sidebar ordering, bilingual titles, symbol, and shortcut destination.
        XCTAssertEqual(HQResourcePage.sidebarPages.prefix(2), [.board, .insights])
        XCTAssertEqual(HQResourcePage.insights.symbol, "chart.xyaxis.line")
        XCTAssertEqual(HQResourcePage.insights.workspaceShortcut, .resource(.insights))
        XCTAssertNotNil(
            NSImage(systemSymbolName: HQResourcePage.insights.symbol, accessibilityDescription: nil),
            "Insights SF Symbol must exist on macOS"
        )
        L10n.shared.mode = .en
        XCTAssertEqual(HQResourcePage.insights.title(.shared), "Insights")
        L10n.shared.mode = .zh
        XCTAssertEqual(HQResourcePage.insights.title(.shared), "会话洞察")

        // Verify populated JSON decoding across every model struct.
        let report = try JSONDecoder().decode(HQInsightsReport.self, from: Data(Self.populatedReportJSON.utf8))
        XCTAssertEqual(report.days, 30)
        XCTAssertEqual(report.availableAgents, ["claude", "codex"])
        XCTAssertEqual(report.availableProjects, ["gtmux", "mobileapp"])
        XCTAssertEqual(report.index.trackedFiles, 42)
        XCTAssertEqual(report.index.indexBytes, 131072)
        XCTAssertEqual(report.summary.sessions, 18)
        XCTAssertEqual(report.summary.prompts, 140)
        XCTAssertEqual(report.summary.totalTokens, 11_200_000)
        XCTAssertEqual(report.summary.cacheHitRate, 0.76, accuracy: 0.0001)
        XCTAssertEqual(report.summary.highFrictionCount, 2)
        XCTAssertEqual(HQInsightsView.rankingCaption(report, zh: false), "Ranked by score · Showing 1 of 2")
        XCTAssertEqual(HQInsightsView.rankingCaption(report, zh: true), "按评分排序 · 显示 1 / 2")
        XCTAssertEqual(report.heatmap.maxCell, 9)
        XCTAssertEqual(report.heatmap.count(day: 0, hour: 14), 9)
        XCTAssertEqual(report.heatmap.peakHourStart, 14)
        XCTAssertEqual(report.heatmap.peakHourEnd, 17)
        XCTAssertEqual(report.agents.count, 2)
        XCTAssertEqual(report.projects.count, 2)
        XCTAssertEqual(report.promptBuckets.map(\.id), ["grounded", "structured", "medium", "short_vague"])
        XCTAssertTrue(report.promptFinding.contains("8.0%"))
        XCTAssertEqual(report.skills.first?.name, "/openspec-propose")
        XCTAssertEqual(report.dormantSkills.map(\.name), ["legacy-migration", "unused-helper"])
        XCTAssertEqual(report.installedSkillsCount, 4)
        XCTAssertEqual(report.tools.first?.loops, 2)
        XCTAssertEqual(report.frictionSessions.first?.sourceDeleted, false)
        let removed = try JSONDecoder().decode(HQInsightsFrictionSession.self, from: Data(#"{"source_deleted":true}"#.utf8))
        XCTAssertTrue(removed.sourceDeleted)
        XCTAssertEqual(report.frictionSessions.first?.frictionScore, 82)
        XCTAssertEqual(report.frictionSessions.first?.frictionReasons.count, 4)

        // Verify empty payload with Go-style null slices decodes cleanly.
        let empty = try JSONDecoder().decode(HQInsightsReport.self, from: Data(Self.emptyReportJSON.utf8))
        XCTAssertEqual(empty.summary.sessions, 0)
        XCTAssertTrue(empty.agents.isEmpty)
        XCTAssertTrue(empty.skills.isEmpty)
        XCTAssertTrue(empty.dormantSkills.isEmpty)
        XCTAssertTrue(empty.tools.isEmpty)
        XCTAssertTrue(empty.frictionSessions.isEmpty)

        // Verify CLI argument assembly and filter-driven store refresh.
        XCTAssertEqual(
            HQResourceStore.insightsArgv(days: 90, agent: "codex", project: "gtmux", forceRefresh: true),
            ["insights", "--days", "90", "--agent", "codex", "--project", "gtmux", "--refresh", "--json"]
        )
        let lock = NSLock()
        var recordedCalls: [[String]] = []
        let store = HQResourceStore(read: { args in
            lock.lock()
            recordedCalls.append(args)
            lock.unlock()
            return Data(Self.populatedReportJSON.utf8)
        })
        store.setInsightsFilters(days: 7, agent: "claude", project: "gtmux")
        for _ in 0..<200 {
            if !store.refreshingPages.contains(.insights) && store.insights != nil { break }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        XCTAssertEqual(store.insights?.summary.sessions, 18)
        lock.lock()
        let calls = recordedCalls
        lock.unlock()
        XCTAssertEqual(calls.last, ["insights", "--days", "7", "--agent", "claude", "--project", "gtmux", "--json"])
    }

    // INS-004
    func testINS004_HQInsightsViewRendersPopulatedAndEmptyStates() throws {
        let originalLang = L10n.shared.mode
        defer { L10n.shared.mode = originalLang }

        let populated = try JSONDecoder().decode(HQInsightsReport.self, from: Data(Self.populatedReportJSON.utf8))
        let empty = try JSONDecoder().decode(HQInsightsReport.self, from: Data(Self.emptyReportJSON.utf8))

        for (label, report) in [("populated", populated), ("empty", empty)] {
            let store = HQResourceStore(read: { _ in nil })
            store.setInsightsForTest(report)

            for mode in [LangMode.en, .zh] {
                L10n.shared.mode = mode
                for scheme in [ColorScheme.light, .dark] {
                    let host = NSHostingView(
                        rootView: HQInsightsView(l10n: .shared, store: store)
                            .environment(\.colorScheme, scheme)
                            .background(Color(nsColor: .windowBackgroundColor))
                    )
                    let window = NSWindow(
                        contentRect: NSRect(x: 0, y: 0, width: 1040, height: 760),
                        styleMask: [.borderless],
                        backing: .buffered,
                        defer: false
                    )
                    window.isReleasedWhenClosed = false
                    window.appearance = NSAppearance(named: scheme == .light ? .aqua : .darkAqua)
                    window.contentView = host
                    defer { window.close() }

                    for width in [CGFloat(660), 1040] {
                        host.frame = NSRect(x: 0, y: 0, width: width, height: 760)
                        host.layoutSubtreeIfNeeded()
                        XCTAssertLessThanOrEqual(
                            host.fittingSize.width,
                            width + 1,
                            "HQInsightsView (\(label), \(mode), \(scheme)) overflowed at width \(width)"
                        )
                    }
                }
            }
        }
    }

    private static let coachingReviewJSON = """
    {
      "version": 1,
      "id": "rev-9f8e7d6c",
      "generated_at": 1765370100,
      "days": 30,
      "agent": "",
      "project": "gtmux",
      "engine": "deterministic",
      "sampled_sessions": 6,
      "redacted_hits": 4,
      "headline": "Reviewed 18 sessions (6 sampled, 4 sensitive spans masked): 2 strengths, 2 friction signals, 2 actionable recommendations.",
      "strengths": [
        {
          "title": "Strong prompt cache reuse",
          "detail": "Long-lived context stays warm across turns.",
          "evidence": "18 sessions · 76% cache hit rate",
          "metric": "76% cache",
          "severity": "positive"
        }
      ],
      "improvements": [
        {
          "title": "Short under-specified prompts trigger extra rework",
          "detail": "Short prompts without file paths require more turns.",
          "evidence": "Short/vague: 20 prompts · 1.8 avg turns · 35% rework",
          "metric": "35% rework",
          "severity": "high"
        }
      ],
      "recommendations": [
        {
          "id": "rec-prompt-grounding",
          "title": "Lead prompts with target file paths and acceptance check",
          "topic": "workflows",
          "lesson": "Include exact target file paths and verification commands in the first prompt.",
          "kind": "kb_rule",
          "evidence": "short_vague 1.8 turns vs grounded 1.1 turns",
          "saved_to_kb": false
        },
        {
          "id": "rec-tool-bash",
          "title": "Codify preflight check for Bash failures",
          "topic": "pitfalls",
          "lesson": "Fail fast after 2 identical build errors instead of looping.",
          "kind": "workflow_fix",
          "evidence": "Bash: 22/180 errors · 2 loops",
          "saved_to_kb": true
        }
      ]
    }
    """

    // INS2-004
    func testINS2004_CoachingReviewDecodeBackwardCompatAndCopy() throws {
        let originalLang = L10n.shared.mode
        defer { L10n.shared.mode = originalLang }

        // Backward compatibility: report JSON without latest_review decodes with nil latestReview.
        let withoutReview = try JSONDecoder().decode(HQInsightsReport.self, from: Data(Self.populatedReportJSON.utf8))
        XCTAssertNil(withoutReview.latestReview)

        // Populated report JSON with latest_review decodes all 3 coaching columns accurately.
        let withReviewJSON = Self.populatedReportJSON.replacingOccurrences(
            of: "\n}",
            with: ",\n  \"latest_review\": \(Self.coachingReviewJSON)\n}"
        )
        let withReview = try JSONDecoder().decode(HQInsightsReport.self, from: Data(withReviewJSON.utf8))
        let review = try XCTUnwrap(withReview.latestReview)
        XCTAssertEqual(review.version, 1)
        XCTAssertEqual(review.id, "rev-9f8e7d6c")
        XCTAssertEqual(review.days, 30)
        XCTAssertEqual(review.project, "gtmux")
        XCTAssertEqual(review.engine, "deterministic")
        XCTAssertEqual(review.sampledSessions, 6)
        XCTAssertEqual(review.redactedHits, 4)
        XCTAssertEqual(review.strengths.count, 1)
        XCTAssertEqual(review.strengths.first?.metric, "76% cache")
        XCTAssertEqual(review.improvements.count, 1)
        XCTAssertEqual(review.improvements.first?.severity, "high")
        XCTAssertEqual(review.recommendations.count, 2)
        XCTAssertEqual(review.recommendations[0].id, "rec-prompt-grounding")
        XCTAssertFalse(review.recommendations[0].savedToKB)
        XCTAssertEqual(review.recommendations[1].id, "rec-tool-bash")
        XCTAssertTrue(review.recommendations[1].savedToKB)

        // Go-style null slices inside InsightsReviewReport decode cleanly to empty arrays.
        let nullSlicesJSON = """
        {"version":1,"id":"rev-empty","generated_at":1,"days":7,"engine":"deterministic","sampled_sessions":0,"redacted_hits":0,"headline":"Empty","strengths":null,"improvements":null,"recommendations":null}
        """
        let emptyReview = try JSONDecoder().decode(InsightsReviewReport.self, from: Data(nullSlicesJSON.utf8))
        XCTAssertTrue(emptyReview.strengths.isEmpty)
        XCTAssertTrue(emptyReview.improvements.isEmpty)
        XCTAssertTrue(emptyReview.recommendations.isEmpty)

        XCTAssertNil(HQInsightsView.visibleEvidence(InsightsReviewItem(title: "Retries", evidence: " 2 loops ", metric: "2 loops")))
        XCTAssertEqual(HQInsightsView.visibleEvidence(InsightsReviewItem(title: "Retries", evidence: "build failed", metric: "2 loops")), "build failed")

        // Verify bilingual redaction badge text and Discuss with HQ prompts (using HQ, never Supervisor).
        L10n.shared.mode = .en
        XCTAssertEqual(HQInsightsView.redactionBadgeText(review: nil, l10n: .shared), "Local masking")
        XCTAssertEqual(HQInsightsView.redactionBadgeText(review: review, l10n: .shared), "4 masked locally")
        let enPrompt = HQInsightsView.discussWithHQPrompt(review: review, l10n: .shared)
        XCTAssertTrue(enPrompt.contains("rev-9f8e7d6c"))
        XCTAssertTrue(enPrompt.contains("Lead prompts with target file paths"))
        XCTAssertFalse(enPrompt.localizedCaseInsensitiveContains("supervisor"))
        let enRecPrompt = HQInsightsView.discussWithHQPrompt(
            review: review,
            recommendation: review.recommendations[0],
            l10n: .shared
        )
        XCTAssertTrue(enRecPrompt.contains("@workflows"))
        XCTAssertTrue(enRecPrompt.contains("Include exact target file paths"))

        L10n.shared.mode = .zh
        XCTAssertEqual(HQInsightsView.redactionBadgeText(review: nil, l10n: .shared), "本地脱敏")
        XCTAssertEqual(HQInsightsView.redactionBadgeText(review: review, l10n: .shared), "本地已脱敏 4 处")
        let zhPrompt = HQInsightsView.discussWithHQPrompt(review: review, l10n: .shared)
        XCTAssertTrue(zhPrompt.hasPrefix("> **【会话洞察 · 深度复盘】**"))
        XCTAssertTrue(zhPrompt.contains("\n\n我的想法 / 问题："))
        XCTAssertFalse(zhPrompt.contains("中控"))

        // Verify Phase 2 agent display names and macOS SF Symbols exist.
        XCTAssertEqual(HQInsightsView.agentDisplayName("cursor"), "Cursor")
        XCTAssertEqual(HQInsightsView.agentDisplayName("gemini"), "Gemini CLI")
        for sym in [
            "wand.and.stars", "lock.shield", "sparkles", "bubble.left.and.text.bubble.right",
            "checkmark.seal", "exclamationmark.triangle", "lightbulb", "checkmark.circle.fill",
            "square.and.arrow.down", "bubble.left", "hand.tap", "checkmark.shield",
        ] {
            XCTAssertNotNil(
                NSImage(systemSymbolName: sym, accessibilityDescription: nil),
                "Expected SF Symbol \(sym) to exist on macOS"
            )
        }
    }

    // INS2-004
    func testINS2004_CoachingReviewRendersOptInAndPopulatedColumnsWithoutOverflow() throws {
        let originalLang = L10n.shared.mode
        defer { L10n.shared.mode = originalLang }

        let optInReport = try JSONDecoder().decode(HQInsightsReport.self, from: Data(Self.populatedReportJSON.utf8))
        var reviewedReport = optInReport
        reviewedReport.latestReview = try JSONDecoder().decode(
            InsightsReviewReport.self,
            from: Data(Self.coachingReviewJSON.utf8)
        )

        var askedPrompts: [String] = []
        for (label, report) in [("opt-in-empty", optInReport), ("review-populated", reviewedReport)] {
            let store = HQResourceStore(read: { _ in nil })
            store.setInsightsForTest(report)

            for mode in [LangMode.en, .zh] {
                L10n.shared.mode = mode
                for scheme in [ColorScheme.light, .dark] {
                    let host = NSHostingView(
                        rootView: HQResourcesView(
                            l10n: .shared,
                            store: store,
                            page: .insights,
                            onAskHQ: { askedPrompts.append($0) }
                        )
                        .environment(\.colorScheme, scheme)
                        .background(Color(nsColor: .windowBackgroundColor))
                    )
                    let window = NSWindow(
                        contentRect: NSRect(x: 0, y: 0, width: 1040, height: 820),
                        styleMask: [.borderless],
                        backing: .buffered,
                        defer: false
                    )
                    window.isReleasedWhenClosed = false
                    window.appearance = NSAppearance(named: scheme == .light ? .aqua : .darkAqua)
                    window.contentView = host
                    defer { window.close() }

                    for width in [CGFloat(660), 1040] {
                        host.frame = NSRect(x: 0, y: 0, width: width, height: 820)
                        host.layoutSubtreeIfNeeded()
                        if let directory = ProcessInfo.processInfo.environment["GTMUX_UI_EVIDENCE_DIR"] {
                            let bitmap = try XCTUnwrap(host.bitmapImageRepForCachingDisplay(in: host.bounds))
                            host.cacheDisplay(in: host.bounds, to: bitmap)
                            let name = "insights-\(label)-\(mode.rawValue)-\(scheme)-\(Int(width)).png"
                            try XCTUnwrap(bitmap.representation(using: .png, properties: [:]))
                                .write(to: URL(fileURLWithPath: directory).appendingPathComponent(name))
                        }
                        XCTAssertLessThanOrEqual(
                            host.fittingSize.width,
                            width + 1,
                            "HQInsightsView Coaching Review (\(label), \(mode), \(scheme)) overflowed at width \(width)"
                        )
                    }
                }
            }
        }
        XCTAssertTrue(askedPrompts.isEmpty)
    }

    // R1WM-010
    func testR1WM010_HQInsightsViewUses960pxReadingColumnWidth() throws {
        XCTAssertEqual(HQInsightsView.readingColumnMaxWidth, 960, "HQInsightsView reading column must match UI-CRAFT.md 960pt ceiling")

        let report = try JSONDecoder().decode(HQInsightsReport.self, from: Data(Self.populatedReportJSON.utf8))
        let store = HQResourceStore(read: { _ in nil })
        store.setInsightsForTest(report)

        let host = NSHostingView(
            rootView: HQResourcesView(l10n: .shared, store: store, page: .insights)
                .environment(\.colorScheme, .dark)
        )
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 1280, height: 820),
            styleMask: [.borderless],
            backing: .buffered,
            defer: false
        )
        window.isReleasedWhenClosed = false
        window.contentView = host
        defer { window.close() }

        host.frame = NSRect(x: 0, y: 0, width: 1280, height: 820)
        host.layoutSubtreeIfNeeded()
        XCTAssertLessThanOrEqual(host.fittingSize.width, 1281)
    }
}
