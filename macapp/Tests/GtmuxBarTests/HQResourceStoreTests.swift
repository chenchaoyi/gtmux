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
}
