import XCTest

@testable import GtmuxBar

/// All reads are synthetic; no CLI, HQ home, keychain or agent client is touched.
final class ResourceReadFake: @unchecked Sendable {
    private let lock = NSLock()
    private var commands: [[String]] = []
    private var _fail = false
    var delay: TimeInterval = 0
    var fail: Bool {
        get {
            lock.lock()
            defer { lock.unlock() }
            return _fail
        }
        set {
            lock.lock()
            defer { lock.unlock() }
            _fail = newValue
        }
    }
    var calls: [[String]] {
        lock.lock()
        defer { lock.unlock() }
        return commands
    }
    func read(_ args: [String]) -> Data? {
        lock.lock()
        commands.append(args)
        let fail = _fail
        lock.unlock()
        if delay > 0 { Thread.sleep(forTimeInterval: delay) }
        if fail { return nil }
        let json: String
        switch args {
        case ["hq", "--board", "--json"]:
            json = ###"{"exists":true,"text":"## Current work\nFixture board","updated_at":100}"###
        case ["knowledge", "list", "--summary", "--json"]:
            json =
                ###"[{"id":"fixture/lesson","revision":"rev-1","topic":"fixture","title":"Fixture lesson","at":100}]"###
        case ["knowledge", "show", "fixture/lesson", "--json"]:
            json =
                ###"{"id":"fixture/lesson","revision":"rev-1","topic":"fixture","title":"Fixture lesson","body":"Knowledge detail","at":100}"###
        case ["capture", "--list", "--json"], ["agents", "--json"]: json = "[]"
        case ["hq", "--records", "--json"]:
            json =
                ###"{"exists":true,"bytes":1200,"snapshots":2,"off_machine":"Fixture archive status"}"###
        case ["resource", "--json"]:
            json =
                ###"{"machine":{"tier":"green","mem_free_pct":60,"disk_free_gb":30,"disk_use_pct":80,"ncpu":8}}"###
        case ["usage", "--json"]:
            json =
                ###"{"sessions":[],"limits":{"windows":[{"label":"codex week","pct_used":35,"agent":"codex","kind":"week"}]}}"###
        case let a where a.first == "insights":
            json =
                ###"{"generated_at":100,"days":30,"available_agents":["claude"],"available_projects":["gtmux"],"index":{"last_sync_at":100,"tracked_files":2,"index_bytes":1024},"summary":{"sessions":2,"prompts":10,"turns":24,"avg_turns":12,"input_tokens":5000,"cached_tokens":3000,"output_tokens":2000,"total_tokens":10000,"cache_hit_rate":0.375,"correction_count":1,"correction_rate":0.1,"high_friction_count":0,"high_friction_rate":0},"heatmap":{"grid":[[0,0,0,0,0,0,0,0,0,0,1,0,0,0,0,0,0,0,0,0,0,0,0,0],[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0],[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0],[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0],[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0],[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0],[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0]],"max_cell":1,"peak_hour_start":9,"peak_hour_end":12,"late_night_pct":0,"weekend_pct":0},"agents":[{"agent":"claude","sessions":2,"prompts":10,"share":1.0,"correction_rate":0.1,"total_tokens":10000}],"projects":[{"project":"gtmux","sessions":2,"prompts":10,"share":1.0,"correction_rate":0.1}],"prompt_buckets":[{"id":"grounded","prompts":6,"corrections":0,"correction_rate":0,"avg_turns":2.0},{"id":"structured","prompts":4,"corrections":1,"correction_rate":0.25,"avg_turns":3.0},{"id":"medium","prompts":0,"corrections":0,"correction_rate":0,"avg_turns":0},{"id":"short_vague","prompts":0,"corrections":0,"correction_rate":0,"avg_turns":0}],"skills":[],"dormant_skills":[],"installed_skills_count":0,"tools":[],"friction_sessions":[]}"###
        default: return nil
        }
        return Data(json.utf8)
    }
}

@MainActor final class HQResourceStoreTests: XCTestCase {
    func settled(_ store: HQResourceStore) async throws {
        for _ in 0..<400 {
            if store.refreshingPages.isEmpty { return }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        XCTFail("resource read did not settle")
    }

    func testOnlySelectedDestinationReadsAndStartIsIdempotent() async throws {
        let fake = ResourceReadFake()
        let store = HQResourceStore(read: fake.read)
        for page in HQResourcePage.allCases {
            let before = fake.calls.count
            store.start(page: page)
            try await settled(store)
            let calls = Array(fake.calls.dropFirst(before))
            switch page {
            case .board: XCTAssertEqual(calls, [["hq", "--board", "--json"]])
            case .insights: XCTAssertEqual(calls, [["insights", "--days", "30", "--json"]])
            case .knowledge:
                XCTAssertEqual(
                    calls,
                    [
                        ["knowledge", "list", "--summary", "--json"], ["capture", "--list", "--json"],
                        ["hq", "--records", "--json"],
                    ])
            case .machine: XCTAssertEqual(calls, [["resource", "--json"], ["agents", "--json"]])
            case .usage: XCTAssertEqual(calls, [["usage", "--json"]])
            }
            store.start(page: page)
            XCTAssertEqual(fake.calls.count, before + calls.count, "reopening must not duplicate polling")
            XCTAssertTrue(store.isPolling)
        }
        store.stop()
        let before = fake.calls.count
        store.refresh()
        XCTAssertEqual(fake.calls.count, before)
        XCTAssertNil(store.activePage)
        XCTAssertFalse(store.isPolling)
    }

    func testFailedReadRetainsSnapshotAndRetryClearsError() async throws {
        let fake = ResourceReadFake()
        let store = HQResourceStore(read: fake.read)
        store.start(page: .knowledge)
        try await settled(store)
        XCTAssertEqual(store.entries.map(\.id), ["fixture/lesson"])
        XCTAssertEqual(store.memory.snapshots, 2)
        fake.fail = true
        store.refresh()
        try await settled(store)
        XCTAssertEqual(store.entries.map(\.id), ["fixture/lesson"])
        XCTAssertEqual(store.memory.snapshots, 2)
        XCTAssertTrue(store.failedPages.contains(.knowledge))
        fake.fail = false
        store.refresh()
        try await settled(store)
        XCTAssertFalse(store.failedPages.contains(.knowledge))
        store.stop()
    }

    func testLatePriorReadCannotReplaceSelectedPageAndSamePageIsGated() async throws {
        let fake = ResourceReadFake()
        fake.delay = 0.03
        let store = HQResourceStore(read: fake.read)
        store.start(page: .board)
        store.refresh()
        store.start(page: .usage)
        try await settled(store)
        XCTAssertEqual(store.activePage, .usage)
        XCTAssertEqual(store.usage?.limits?.windows?.first?.pctUsed, 35)
        XCTAssertNotNil(store.board)
        XCTAssertEqual(fake.calls.filter { $0 == ["hq", "--board", "--json"] }.count, 1)
        store.stop()
    }

    func testKnowledgeCachesTopicsAndLoadsEntryDetailOnDemand() async throws {
        let fake = ResourceReadFake()
        let store = HQResourceStore(read: fake.read)
        store.start(page: .knowledge)
        try await settled(store)

        XCTAssertEqual(store.topics.map(\.name), ["fixture"])
        guard let summary = store.entries.first else {
            return XCTFail("expected fixture entry")
        }
        XCTAssertNil(summary.body)

        store.loadEntryDetail(summary)
        for _ in 0..<200 {
            if !store.loadingEntryIDs.contains(summary.id) && store.entryDetails[summary.id] != nil {
                break
            }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        XCTAssertEqual(store.resolvedEntry(summary).body, "Knowledge detail")
        XCTAssertEqual(
            fake.calls.filter { $0 == ["knowledge", "show", "fixture/lesson", "--json"] }.count, 1)

        // Second request for the same revision must hit cache without invoking CLI again.
        store.loadEntryDetail(summary)
        try await Task.sleep(nanoseconds: 20_000_000)
        XCTAssertEqual(
            fake.calls.filter { $0 == ["knowledge", "show", "fixture/lesson", "--json"] }.count, 1)
        store.stop()
    }

    @MainActor
    func testLoadEntryDetailPassesRevealOnlyForSensitiveEntries() async throws {
        let lock = NSLock()
        var recorded: [[String]] = []
        let store = HQResourceStore(
            read: { args in
                lock.lock()
                recorded.append(args)
                lock.unlock()
                if args == ["knowledge", "show", "accounts/ssh", "--json"] {
                    return Data(#"{"id":"accounts/ssh","topic":"accounts","title":"SSH","at":2,"sensitive":true,"revision":"rev-sec"}"#.utf8)
                }
                if args == ["knowledge", "show", "accounts/ssh", "--json", "--reveal"] {
                    return Data(#"{"id":"accounts/ssh","topic":"accounts","title":"SSH","body":"ssh deploy@host","at":2,"sensitive":true,"revision":"rev-sec"}"#.utf8)
                }
                return nil
            }
        )
        let summary = try JSONDecoder().decode(
            KBEntry.self,
            from: Data(#"{"id":"accounts/ssh","topic":"accounts","title":"SSH","at":2,"sensitive":true,"revision":"rev-sec"}"#.utf8)
        )
        store.loadEntryDetail(summary)
        for _ in 0..<200 {
            if !store.loadingEntryIDs.contains(summary.id) && store.entryDetails[summary.id] != nil {
                break
            }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        XCTAssertNil(store.resolvedEntry(summary).body)
        lock.lock()
        let beforeReveal = recorded.filter { $0 == ["knowledge", "show", "accounts/ssh", "--json", "--reveal"] }.count
        lock.unlock()
        XCTAssertEqual(beforeReveal, 0)

        store.loadEntryDetail(summary, reveal: true)
        for _ in 0..<200 {
            if !store.loadingEntryIDs.contains(summary.id) && store.resolvedEntry(summary).body == "ssh deploy@host" {
                break
            }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        XCTAssertEqual(store.resolvedEntry(summary).body, "ssh deploy@host")
        lock.lock()
        let count = recorded.filter { $0 == ["knowledge", "show", "accounts/ssh", "--json", "--reveal"] }.count
        lock.unlock()
        XCTAssertEqual(count, 1)
    }

    @MainActor
    func testHMQ005MachineRefreshPopulatesPaneAgentsWarnKeyAndTimestamp() async throws {
        let lock = NSLock()
        var calls: [[String]] = []
        let store = HQResourceStore(
            read: { args in
                lock.lock()
                calls.append(args)
                lock.unlock()
                switch args {
                case ["resource", "--json"]:
                    return Data(
                        """
                        {
                          "machine": {
                            "tier": "amber",
                            "disk_free_gb": 18,
                            "disk_use_pct": 96,
                            "mem_free_pct": 39,
                            "mem_tier": "warn",
                            "load_ratio": 0.75,
                            "ncpu": 14,
                            "warn": "磁盘快满了，剩 18GB",
                            "warn_key": "disk-low"
                          },
                          "agents": {"%7": {"rss_mb": 1276, "cpu": 2.7}}
                        }
                        """.utf8)
                case ["agents", "--json"]:
                    return Data(
                        """
                        [
                          {"pane_id": "%7", "session": "repo", "agent": "Claude Code", "status": "working", "task": "Build"}
                        ]
                        """.utf8)
                default:
                    return nil
                }
            }
        )
        store.start(page: .machine)
        try await settled(store)
        store.stop()

        lock.lock()
        let recorded = calls
        lock.unlock()
        XCTAssertEqual(recorded, [["resource", "--json"], ["agents", "--json"]])
        XCTAssertEqual(store.resource?.machine.warnKey, "disk-low")
        XCTAssertEqual(store.paneAgents["%7"]?.agent, "Claude Code")
        XCTAssertEqual(store.paneAgents["%7"]?.status, "working")
        XCTAssertNotNil(store.machineUpdatedAt)
    }

    // INS2-004
    @MainActor
    func testINS2004_GenerateInsightsReviewAndSaveRecommendationToKB() async throws {
        let lock = NSLock()
        var apiCalls: [(path: String, body: [String: Any])] = []
        var shouldFailKB = false

        let reviewJSON = """
        {
          "version": 1,
          "id": "rev-store-1",
          "generated_at": 1765370200,
          "days": 14,
          "agent": "codex",
          "project": "gtmux",
          "engine": "deterministic",
          "sampled_sessions": 4,
          "redacted_hits": 2,
          "headline": "Reviewed 4 sessions (2 sensitive spans masked).",
          "strengths": [
            {"title": "File-grounded prompts", "detail": "Fast convergence", "metric": "1.2 turns", "severity": "positive"}
          ],
          "improvements": [
            {"title": "Recurring Bash failures", "detail": "Looping on build", "metric": "25% fail", "severity": "high"}
          ],
          "recommendations": [
            {
              "id": "rec-1",
              "title": "Include target paths up front",
              "topic": "workflows",
              "lesson": "Name files and verification checks in the initial prompt.",
              "kind": "kb_rule",
              "evidence": "1.2 vs 2.4 turns",
              "saved_to_kb": false
            },
            {
              "id": "rec-2",
              "title": "Fail fast on repeated Bash errors",
              "topic": "pitfalls",
              "lesson": "Stop and inspect environment after 2 identical errors.",
              "kind": "workflow_fix",
              "evidence": "2 loops",
              "saved_to_kb": false
            }
          ]
        }
        """

        let store = HQResourceStore(
            read: { _ in nil },
            postAPI: { path, data in
                let parsed = (try? JSONSerialization.jsonObject(with: data) as? [String: Any]) ?? [:]
                lock.lock()
                apiCalls.append((path, parsed))
                let failKB = shouldFailKB
                lock.unlock()

                if path == "/api/insights/review" {
                    return .response(200, Data(reviewJSON.utf8))
                }
                if path == "/api/insights/kb" {
                    if failKB {
                        return .response(500, Data(#"{"error":"disk full"}"#.utf8))
                    }
                    return .response(200, Data(#"{"ok":true,"saved_to_kb":true,"marked":true}"#.utf8))
                }
                return .unavailable
            }
        )

        // Seed base insights report with no review yet.
        store.insightsDays = 14
        store.insightsAgent = "codex"
        store.insightsProject = "gtmux"
        store.setInsightsForTest(HQInsightsReport(days: 14, summary: HQInsightsSummary(sessions: 4, prompts: 20)))
        XCTAssertNil(store.insights?.latestReview)

        // 1. Trigger opt-in Coaching Review via POST /api/insights/review.
        store.generateInsightsReview()
        XCTAssertTrue(store.isGeneratingInsightsReview)
        for _ in 0..<200 {
            if !store.isGeneratingInsightsReview { break }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        XCTAssertFalse(store.isGeneratingInsightsReview)
        XCTAssertNil(store.insightsReviewError)
        let review = try XCTUnwrap(store.insightsReport?.latestReview)
        XCTAssertEqual(review.id, "rev-store-1")
        XCTAssertEqual(review.redactedHits, 2)
        XCTAssertEqual(review.recommendations.count, 2)

        // 2. Save first recommendation to KB via POST /api/insights/kb.
        let rec1 = review.recommendations[0]
        store.saveInsightsRecommendationToKB(rec1, reviewID: review.id)
        XCTAssertTrue(store.savingRecommendationIDs.contains("rec-1"))
        // Optimistic update flips savedToKB immediately.
        XCTAssertEqual(store.insights?.latestReview?.recommendations[0].savedToKB, true)
        for _ in 0..<200 {
            if !store.savingRecommendationIDs.contains("rec-1") { break }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        XCTAssertFalse(store.savingRecommendationIDs.contains("rec-1"))
        XCTAssertEqual(store.insights?.latestReview?.recommendations[0].savedToKB, true)
        XCTAssertNil(store.insightsKBError)

        // 3. Simulate HTTP 500 on second recommendation and confirm optimistic rollback.
        lock.withLock { shouldFailKB = true }
        let rec2 = review.recommendations[1]
        store.saveInsightsRecommendationToKB(rec2, reviewID: review.id)
        for _ in 0..<200 {
            if !store.savingRecommendationIDs.contains("rec-2") { break }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        XCTAssertEqual(store.insights?.latestReview?.recommendations[1].savedToKB, false)
        XCTAssertEqual(store.insightsKBError, "disk full")

        // Verify exact POST paths and payloads.
        let recorded = lock.withLock { apiCalls }
        XCTAssertEqual(recorded.map(\.path), ["/api/insights/review", "/api/insights/kb", "/api/insights/kb"])
        XCTAssertEqual(recorded[0].body["days"] as? Int, 14)
        XCTAssertEqual(recorded[0].body["agent"] as? String, "codex")
        XCTAssertEqual(recorded[0].body["project"] as? String, "gtmux")
        XCTAssertEqual(recorded[1].body["topic"] as? String, "workflows")
        XCTAssertEqual(recorded[1].body["review_id"] as? String, "rev-store-1")
        XCTAssertEqual(recorded[1].body["recommendation_id"] as? String, "rec-1")
    }

    // INS2-004
    @MainActor
    func testINS2004_InsightsReviewAndKBFallbackToCLIWhenServeUnavailable() async throws {
        let lock = NSLock()
        var cliReadCalls: [[String]] = []
        var cliCaptureCalls: [(topic: String, lesson: String)] = []

        let fallbackReviewJSON = """
        {
          "version": 1,
          "id": "rev-cli-1",
          "generated_at": 1765370300,
          "days": 30,
          "engine": "deterministic",
          "sampled_sessions": 2,
          "redacted_hits": 1,
          "headline": "CLI fallback review",
          "strengths": [],
          "improvements": [],
          "recommendations": [
            {"id": "rec-cli", "title": "CLI Rule", "topic": "workflows", "lesson": "Use CLI fallback cleanly.", "kind": "kb_rule", "saved_to_kb": false}
          ]
        }
        """

        let store = HQResourceStore(
            read: { args in
                lock.lock()
                cliReadCalls.append(args)
                lock.unlock()
                if args.prefix(2) == ["insights", "review"] {
                    return Data(fallbackReviewJSON.utf8)
                }
                return nil
            },
            postAPI: { _, _ in .unavailable },
            captureKBCLI: { topic, lesson in
                lock.lock()
                cliCaptureCalls.append((topic, lesson))
                lock.unlock()
                return nil
            }
        )
        store.setInsightsForTest(HQInsightsReport(days: 30, summary: HQInsightsSummary(sessions: 2, prompts: 8)))

        store.generateInsightsReview()
        for _ in 0..<200 {
            if !store.isGeneratingInsightsReview { break }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        let rev = try XCTUnwrap(store.insights?.latestReview)
        XCTAssertEqual(rev.id, "rev-cli-1")

        store.saveInsightsRecommendationToKB(rev.recommendations[0], reviewID: rev.id)
        for _ in 0..<200 {
            if !store.savingRecommendationIDs.contains("rec-cli") { break }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        XCTAssertEqual(store.insights?.latestReview?.recommendations[0].savedToKB, true)

        let (reads, captures) = lock.withLock { (cliReadCalls, cliCaptureCalls) }
        XCTAssertEqual(reads, [["insights", "review", "--days", "30", "--json"]])
        XCTAssertEqual(captures.count, 1)
        XCTAssertEqual(captures.first?.topic, "workflows")
        XCTAssertEqual(captures.first?.lesson, "Use CLI fallback cleanly.")
    }

    // R1WM-009
    @MainActor
    func testR1WM009_GenerateInsightsReviewDiscardsStaleGenerationPayload() async throws {
        let entered = DispatchSemaphore(value: 0)
        let release = DispatchSemaphore(value: 0)
        let staleReviewJSON = """
        {
          "version": 1,
          "id": "rev-stale-30d",
          "generated_at": 1765370200,
          "days": 30,
          "engine": "deterministic",
          "sampled_sessions": 6,
          "redacted_hits": 0,
          "headline": "Stale 30d review",
          "strengths": [],
          "improvements": [],
          "recommendations": []
        }
        """

        let store = HQResourceStore(
            read: { args in
                if args.first == "insights" {
                    return Data(#"{"generated_at":200,"days":7,"available_agents":[],"available_projects":[],"index":{"last_sync_at":200,"tracked_files":1,"index_bytes":512},"summary":{"sessions":1,"prompts":2,"turns":4,"avg_turns":4,"input_tokens":100,"cached_tokens":0,"output_tokens":50,"total_tokens":150,"cache_hit_rate":0,"correction_count":0,"correction_rate":0,"high_friction_count":0,"high_friction_rate":0},"heatmap":{"grid":[[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0],[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0],[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0],[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0],[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0],[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0],[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0]],"max_cell":0,"peak_hour_start":0,"peak_hour_end":0,"late_night_pct":0,"weekend_pct":0},"agents":[],"projects":[],"prompt_buckets":[],"skills":[],"dormant_skills":[],"installed_skills_count":0,"tools":[],"friction_sessions":[]}"#.utf8)
                }
                return nil
            },
            postAPI: { path, _ in
                if path == "/api/insights/review" {
                    entered.signal()
                    _ = release.wait(timeout: .now() + 5)
                    return .response(200, Data(staleReviewJSON.utf8))
                }
                return .unavailable
            }
        )
        store.setInsightsForTest(HQInsightsReport(days: 30, summary: HQInsightsSummary(sessions: 6, prompts: 20)))

        var doneCalled = false
        store.generateInsightsReview { _ in
            doneCalled = true
        }
        XCTAssertEqual(entered.wait(timeout: .now() + 2), .success, "review request must start")
        XCTAssertTrue(store.isGeneratingInsightsReview)

        // Change timeframe filter while the 30d review request is in flight.
        store.setInsightsFilters(days: 7)
        try await settled(store)
        XCTAssertEqual(store.insights?.days, 7)
        XCTAssertFalse(store.isGeneratingInsightsReview)

        // Release the stale 30d review response and verify it does not overwrite the 7d snapshot.
        release.signal()
        for _ in 0..<200 {
            if doneCalled { break }
            try await Task.sleep(nanoseconds: 5_000_000)
        }
        XCTAssertTrue(doneCalled)
        XCTAssertFalse(store.isGeneratingInsightsReview)
        XCTAssertNil(store.insights?.latestReview, "stale 30d review must not attach to 7d insights snapshot")
        XCTAssertNil(store.insightsReviewError)
    }

    // USG-POL-002: Verify structured CLI poll failures map to actionable EN/ZH messages,
    // preserve cached snapshots on subsequent failures, and clear on recovery.
    func testUSGPOL002_StructuredPollFailuresSurfaceActionableReasons() async throws {
        let validUsage = Data(#"{"sessions":[],"limits":{"windows":[{"label":"codex week","pct_used":12,"agent":"codex","agent_name":"Codex","kind":"week"}]}}"#.utf8)
        let lock = NSLock()
        var nextResult: GtmuxCLI.PollCLIResult = .failed(status: -2, stderr: "timeout")
        let store = HQResourceStore(readResult: { _ in
            lock.lock()
            defer { lock.unlock() }
            return nextResult
        })
        let savedLang = L10n.shared.mode
        defer { L10n.shared.mode = savedLang }

        // 1. Timeout before any cached snapshot exists: omits cached-data wording.
        store.start(page: .usage)
        try await settled(store)
        XCTAssertEqual(store.pageFailures[.usage], .timeout)
        XCTAssertFalse(store.loadedPages.contains(.usage))
        L10n.shared.mode = .en
        let enNoCache = try XCTUnwrap(store.failureMessage(for: .usage, l10n: .shared))
        XCTAssertTrue(enNoCache.contains(">15s"))
        XCTAssertFalse(enNoCache.contains("Showing cached data"))
        L10n.shared.mode = .zh
        let zhNoCache = try XCTUnwrap(store.failureMessage(for: .usage, l10n: .shared))
        XCTAssertTrue(zhNoCache.contains(">15s"))
        XCTAssertFalse(zhNoCache.contains("缓存数据"))

        // 2. Successful read populates cache and clears failure.
        lock.lock()
        nextResult = .ok(validUsage)
        lock.unlock()
        store.refresh()
        try await settled(store)
        XCTAssertTrue(store.loadedPages.contains(.usage))
        XCTAssertFalse(store.failedPages.contains(.usage))
        XCTAssertNil(store.pageFailures[.usage])
        XCTAssertNil(store.failureMessage(for: .usage, l10n: .shared))

        // 3. Timeout after cache exists: keeps snapshot and reports cached-data wording.
        lock.lock()
        nextResult = .failed(status: -2, stderr: "timeout")
        lock.unlock()
        store.refresh()
        try await settled(store)
        XCTAssertEqual(store.usage?.limits?.windows?.first?.pctUsed, 12)
        L10n.shared.mode = .en
        XCTAssertTrue(try XCTUnwrap(store.failureMessage(for: .usage, l10n: .shared)).contains("Showing cached data"))
        L10n.shared.mode = .zh
        XCTAssertTrue(try XCTUnwrap(store.failureMessage(for: .usage, l10n: .shared)).contains("缓存数据"))

        // 4. Output size limit (-3), launch failure (-1), non-zero exit with stderr, and decode error.
        let cases: [(GtmuxCLI.PollCLIResult, HQPageFailure, String, String)] = [
            (.failed(status: -3, stderr: "process output exceeds byte limit"), .outputTooLarge, "size limit", "超出上限"),
            (.failed(status: -1, stderr: ""), .launchFailed, "gtmux CLI", "gtmux CLI"),
            (.failed(status: 2, stderr: "config broken\nstack trace"), .exit(status: 2, detail: "config broken"), "config broken", "config broken"),
            (.ok(Data("not-json".utf8)), .decodeError, "Invalid response format", "格式异常"),
        ]
        for (result, expectedFailure, enNeedle, zhNeedle) in cases {
            lock.lock()
            nextResult = result
            lock.unlock()
            store.refresh()
            try await settled(store)
            XCTAssertEqual(store.pageFailures[.usage], expectedFailure)
            XCTAssertEqual(store.usage?.limits?.windows?.first?.pctUsed, 12)
            L10n.shared.mode = .en
            XCTAssertTrue(try XCTUnwrap(store.failureMessage(for: .usage, l10n: .shared)).contains(enNeedle))
            L10n.shared.mode = .zh
            XCTAssertTrue(try XCTUnwrap(store.failureMessage(for: .usage, l10n: .shared)).contains(zhNeedle))
        }
        store.stop()
    }
}
