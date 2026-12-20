import Foundation

/// Per-agent live digest row decoded from `GET /api/digest` or `gtmux digest --json`
/// (`internal/radar/digest.go`). Used to enrich the Command Deck right-hand preview pane
/// with zero LLM calls.
struct PaletteDigestRow: Decodable, Equatable, Sendable {
    var paneID: String = ""
    var loc: String = ""
    var agent: String = ""
    var sessionID: String = ""
    var source: String = ""
    var status: String = ""
    var kind: String = ""
    var role: String = ""
    var project: String = ""
    var branch: String = ""
    var goal: String = ""
    var last: String = ""
    var ask: String = ""
    var task: String = ""
    var taskStatus: String = ""
    var error: String = ""
    var bg: String = ""
    var since: Int64 = 0
    var inMode: Bool = false
    var tok: Int64 = 0
    var ctx: Double = 0
    var rate: Int64 = 0
    var usageWarn: String = ""
    var rssMB: Int = 0
    var cpu: Double = 0
    var sense: String = ""

    enum CodingKeys: String, CodingKey {
        case paneID = "pane_id"
        case loc, agent
        case sessionID = "session_id"
        case source, status, kind, role, project, branch, goal, last, ask, task
        case taskStatus = "task_status"
        case error, bg, since
        case inMode = "in_mode"
        case tok, ctx, rate
        case usageWarn = "usage_warn"
        case rssMB = "rss_mb"
        case cpu, sense
    }

    init(
        paneID: String = "",
        loc: String = "",
        agent: String = "",
        sessionID: String = "",
        source: String = "",
        status: String = "",
        kind: String = "",
        role: String = "",
        project: String = "",
        branch: String = "",
        goal: String = "",
        last: String = "",
        ask: String = "",
        task: String = "",
        taskStatus: String = "",
        error: String = "",
        bg: String = "",
        since: Int64 = 0,
        inMode: Bool = false,
        tok: Int64 = 0,
        ctx: Double = 0,
        rate: Int64 = 0,
        usageWarn: String = "",
        rssMB: Int = 0,
        cpu: Double = 0,
        sense: String = ""
    ) {
        self.paneID = paneID
        self.loc = loc
        self.agent = agent
        self.sessionID = sessionID
        self.source = source
        self.status = status
        self.kind = kind
        self.role = role
        self.project = project
        self.branch = branch
        self.goal = goal
        self.last = last
        self.ask = ask
        self.task = task
        self.taskStatus = taskStatus
        self.error = error
        self.bg = bg
        self.since = since
        self.inMode = inMode
        self.tok = tok
        self.ctx = ctx
        self.rate = rate
        self.usageWarn = usageWarn
        self.rssMB = rssMB
        self.cpu = cpu
        self.sense = sense
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        paneID = (try? c.decode(String.self, forKey: .paneID)) ?? ""
        loc = (try? c.decode(String.self, forKey: .loc)) ?? ""
        agent = (try? c.decode(String.self, forKey: .agent)) ?? ""
        sessionID = (try? c.decode(String.self, forKey: .sessionID)) ?? ""
        source = (try? c.decode(String.self, forKey: .source)) ?? ""
        status = (try? c.decode(String.self, forKey: .status)) ?? ""
        kind = (try? c.decode(String.self, forKey: .kind)) ?? ""
        role = (try? c.decode(String.self, forKey: .role)) ?? ""
        project = (try? c.decode(String.self, forKey: .project)) ?? ""
        branch = (try? c.decode(String.self, forKey: .branch)) ?? ""
        goal = (try? c.decode(String.self, forKey: .goal)) ?? ""
        last = (try? c.decode(String.self, forKey: .last)) ?? ""
        ask = (try? c.decode(String.self, forKey: .ask)) ?? ""
        task = (try? c.decode(String.self, forKey: .task)) ?? ""
        taskStatus = (try? c.decode(String.self, forKey: .taskStatus)) ?? ""
        error = (try? c.decode(String.self, forKey: .error)) ?? ""
        bg = (try? c.decode(String.self, forKey: .bg)) ?? ""
        since = (try? c.decode(Int64.self, forKey: .since)) ?? 0
        inMode = (try? c.decode(Bool.self, forKey: .inMode)) ?? false
        tok = (try? c.decode(Int64.self, forKey: .tok)) ?? 0
        ctx = (try? c.decode(Double.self, forKey: .ctx)) ?? 0
        rate = (try? c.decode(Int64.self, forKey: .rate)) ?? 0
        usageWarn = (try? c.decode(String.self, forKey: .usageWarn)) ?? ""
        rssMB = (try? c.decode(Int.self, forKey: .rssMB)) ?? 0
        cpu = (try? c.decode(Double.self, forKey: .cpu)) ?? 0
        sense = (try? c.decode(String.self, forKey: .sense)) ?? ""
    }
}

/// Blocking HQ matter enriched with overview preview and resolved linked execution panes.
struct PaletteHQMatterItem: Identifiable, Equatable {
    let matter: HQMatter
    let previewBody: String?
    let linkedPaneIDs: [String]
    let linkedWorkerNames: [String]

    var id: String { matter.id }
    var primaryLinkedPane: String? { linkedPaneIDs.first }

    var subtitle: String {
        if let q = matter.userInput?.prompt.trimmingCharacters(in: .whitespacesAndNewlines), !q.isEmpty {
            return q
        }
        if let a = matter.assessment?.trimmingCharacters(in: .whitespacesAndNewlines), !a.isEmpty {
            return a
        }
        if let p = previewBody?.trimmingCharacters(in: .whitespacesAndNewlines), !p.isEmpty {
            return p
        }
        return matter.stateLabel(L10n.shared)
    }

    var updatedAt: Int64 {
        matter.userInput?.at ?? matter.updatedAt
    }

    static func == (lhs: PaletteHQMatterItem, rhs: PaletteHQMatterItem) -> Bool {
        lhs.matter.id == rhs.matter.id
            && lhs.matter.revision == rhs.matter.revision
            && lhs.matter.state == rhs.matter.state
            && lhs.previewBody == rhs.previewBody
            && lhs.linkedPaneIDs == rhs.linkedPaneIDs
    }
}

/// Non-blocking, throttled live context store backing the Command Deck's right-hand
/// preview pane and HQ Attention section. Uses loopback `gtmux serve` HTTP first for
/// millisecond latency and falls back cleanly to standalone CLI reads.
final class PaletteContextStore: ObservableObject {
    @Published private(set) var digestsByPane: [String: PaletteDigestRow] = [:]
    @Published private(set) var digestsBySession: [String: PaletteDigestRow] = [:]
    @Published private(set) var hqSnapshot: HQWorkspaceSnapshot?
    @Published private(set) var actingProposalID: String?
    @Published var toastMessage: String?

    private var lastDigestRefresh: Date = .distantPast
    private var lastHQRefresh: Date = .distantPast
    private var digestInFlight = false
    private var hqInFlight = false
    private var toastResetWork: DispatchWorkItem?
    private var refreshTimer: Timer?
    private(set) var generation: UInt64 = 0

    private let digestThrottle: TimeInterval = 2.0
    private let hqThrottle: TimeInterval = 5.0
    private let fetchDigestsClosure: @Sendable () -> [PaletteDigestRow]?
    private let fetchSnapshotClosure: @Sendable () -> HQWorkspaceSnapshot?

    var isPollingActive: Bool { refreshTimer != nil }

    init(
        fetchDigests: @escaping @Sendable () -> [PaletteDigestRow]? = { PaletteContextStore.fetchDigestRows() },
        fetchSnapshot: @escaping @Sendable () -> HQWorkspaceSnapshot? = { PaletteContextStore.fetchHQSnapshot() }
    ) {
        self.fetchDigestsClosure = fetchDigests
        self.fetchSnapshotClosure = fetchSnapshot
    }

    deinit {
        refreshTimer?.invalidate()
    }

    func digest(for agent: Agent) -> PaletteDigestRow? {
        if !agent.paneID.isEmpty, let row = digestsByPane[agent.paneID] {
            return row
        }
        if !agent.sessionID.isEmpty, let row = digestsBySession[agent.sessionID] {
            return row
        }
        return nil
    }

    /// Blocking HQ matters needing human input, ordered to match HQ Overview.
    var blockingMatters: [PaletteHQMatterItem] {
        guard let snap = hqSnapshot else { return [] }
        let explicit = HQMatterGroup.needsInput.matters(in: snap)
        guard !explicit.isEmpty else { return [] }

        let byID = Dictionary(uniqueKeysWithValues: explicit.map { ($0.id, $0) })
        let previewByID: [String: String] = Dictionary(
            uniqueKeysWithValues: (snap.overview?.humanInput ?? []).compactMap { item in
                guard let body = item.preview?.body, !body.isEmpty else { return nil }
                return (item.matterId, body)
            }
        )
        let convPaneByID: [String: String] = Dictionary(
            uniqueKeysWithValues: snap.conversations.compactMap { conv in
                guard let pane = conv.pane, !pane.isEmpty else { return nil }
                return (conv.id, pane)
            }
        )

        var ordered: [HQMatter] = []
        var seen = Set<String>()
        for ov in snap.overview?.humanInput ?? [] {
            if let m = byID[ov.matterId], seen.insert(m.id).inserted {
                ordered.append(m)
            }
        }
        for m in explicit where seen.insert(m.id).inserted {
            ordered.append(m)
        }

        return ordered.map { matter in
            var panes: [String] = []
            var names: [String] = []
            var seenPane = Set<String>()
            for part in matter.activeParticipants where part.role == "execution" && (part.until == nil || part.until == 0) {
                let candidatePane = (part.conversation.pane?.isEmpty == false)
                    ? part.conversation.pane
                    : convPaneByID[part.conversation.id]
                if let p = candidatePane, !p.isEmpty, seenPane.insert(p).inserted {
                    panes.append(p)
                }
                if !part.conversation.name.isEmpty {
                    names.append(part.conversation.name)
                }
            }
            return PaletteHQMatterItem(
                matter: matter,
                previewBody: previewByID[matter.id],
                linkedPaneIDs: panes,
                linkedWorkerNames: names
            )
        }
    }

    /// Non-blocking HQ suggestions (proposals) currently pending user action.
    var activeProposals: [HQProposal] {
        HQOverviewModel.proposals(in: hqSnapshot)
    }

    var hqAttentionCount: Int {
        blockingMatters.count + activeProposals.count
    }

    /// Matters linked to a specific tmux pane (for showing context in the agent preview).
    func linkedMatters(forPane paneID: String) -> [HQMatter] {
        guard !paneID.isEmpty, let snap = hqSnapshot else { return [] }
        let convPaneByID: [String: String] = Dictionary(
            uniqueKeysWithValues: snap.conversations.compactMap { conv in
                guard let pane = conv.pane, !pane.isEmpty else { return nil }
                return (conv.id, pane)
            }
        )
        return snap.matters.filter { matter in
            guard matter.state == "needs-input" || matter.state == "open" else { return false }
            return matter.activeParticipants.contains { part in
                guard part.until == nil || part.until == 0 else { return false }
                let resolvedPane = (part.conversation.pane?.isEmpty == false)
                    ? part.conversation.pane
                    : convPaneByID[part.conversation.id]
                return resolvedPane == paneID
            }
        }
    }

    /// Starts the 3s live context refresh timer while the Command Deck is visible.
    func startVisiblePolling(interval: TimeInterval = 3.0) {
        refreshTimer?.invalidate()
        refresh(force: true)
        refreshTimer = Timer.scheduledTimer(withTimeInterval: interval, repeats: true) { [weak self] _ in
            self?.refresh()
        }
    }

    /// Stops visible polling and invalidates any in-flight refresh completions on hide.
    func cancel() {
        refreshTimer?.invalidate()
        refreshTimer = nil
        generation &+= 1
        digestInFlight = false
        hqInFlight = false
        actingProposalID = nil
        clearToast()
    }

    func refresh(force: Bool = false) {
        refreshDigest(force: force)
        refreshHQ(force: force)
    }

    func refreshDigest(force: Bool = false) {
        let now = Date()
        guard !digestInFlight else { return }
        if !force, now.timeIntervalSince(lastDigestRefresh) < digestThrottle { return }
        digestInFlight = true
        lastDigestRefresh = now
        let gen = generation
        let fetch = fetchDigestsClosure

        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            let rows = fetch()
            DispatchQueue.main.async {
                guard let self, self.generation == gen else { return }
                self.digestInFlight = false
                if let rows {
                    self.applyDigestRows(rows)
                }
            }
        }
    }

    func refreshHQ(force: Bool = false) {
        let now = Date()
        guard !hqInFlight else { return }
        if !force, now.timeIntervalSince(lastHQRefresh) < hqThrottle { return }
        hqInFlight = true
        lastHQRefresh = now
        let gen = generation
        let fetch = fetchSnapshotClosure

        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            let snapshot = fetch()
            DispatchQueue.main.async {
                guard let self, self.generation == gen else { return }
                self.hqInFlight = false
                if let snapshot {
                    self.hqSnapshot = snapshot
                }
            }
        }
    }

    func actOnProposal(_ proposal: HQProposal, action: String, l10n: L10n) {
        guard actingProposalID == nil else { return }
        actingProposalID = proposal.id
        let id = proposal.id
        let okMsg: String
        switch action {
        case "approve": okMsg = l10n.tr("Proposal approved", "已批准建议")
        case "defer": okMsg = l10n.tr("Proposal snoozed", "已稍后处理")
        default: okMsg = l10n.tr("Proposal dismissed", "已忽略建议")
        }
        let failMsg = l10n.tr("Proposal action failed", "建议操作失败")
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            let ok = Self.sendProposalActionSync(id: id, action: action)
            DispatchQueue.main.async {
                guard let self else { return }
                self.actingProposalID = nil
                self.showToast(ok ? okMsg : failMsg)
                if ok {
                    self.refreshHQ(force: true)
                }
            }
        }
    }

    func showToast(_ message: String) {
        toastMessage = message
        toastResetWork?.cancel()
        let work = DispatchWorkItem { [weak self] in self?.toastMessage = nil }
        toastResetWork = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.8, execute: work)
    }

    func clearToast() {
        toastResetWork?.cancel()
        toastResetWork = nil
        toastMessage = nil
    }

    private func applyDigestRows(_ rows: [PaletteDigestRow]) {
        var byPane: [String: PaletteDigestRow] = [:]
        var bySession: [String: PaletteDigestRow] = [:]
        for r in rows {
            if !r.paneID.isEmpty { byPane[r.paneID] = r }
            if !r.sessionID.isEmpty { bySession[r.sessionID] = r }
        }
        digestsByPane = byPane
        digestsBySession = bySession
    }

    // MARK: Test helpers

    func setDigestsForTesting(_ rows: [PaletteDigestRow]) {
        applyDigestRows(rows)
    }

    func setHQSnapshotForTesting(_ snapshot: HQWorkspaceSnapshot?) {
        hqSnapshot = snapshot
    }

    // MARK: Loopback HTTP + CLI fallbacks (off-main)

    nonisolated private static func getLocalServe(path: String, timeout: TimeInterval) -> Data? {
        guard let ep = RadarSnapshotReader.currentServeEndpoint() else { return nil }
        let clean = path.hasPrefix("/") ? String(path.dropFirst()) : path
        let url = ep.baseURL.appendingPathComponent(clean)
        var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: timeout)
        req.httpMethod = "GET"
        req.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
        req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")

        let cfg = URLSessionConfiguration.ephemeral
        cfg.connectionProxyDictionary = [:]
        cfg.urlCache = nil
        cfg.httpCookieStorage = nil
        let session = URLSession(configuration: cfg)
        defer { session.finishTasksAndInvalidate() }

        let sem = DispatchSemaphore(value: 0)
        var out: Data?
        let task = session.dataTask(with: req) { data, resp, _ in
            if let http = resp as? HTTPURLResponse, (200..<300).contains(http.statusCode),
               let data, !data.isEmpty
            {
                out = data
            }
            sem.signal()
        }
        task.resume()
        _ = sem.wait(timeout: .now() + timeout + 0.5)
        return out
    }

    nonisolated static func decodeDigestJSON(_ data: Data) -> [PaletteDigestRow]? {
        try? JSONDecoder().decode([PaletteDigestRow].self, from: data)
    }

    nonisolated static func decodeHQSnapshotJSON(_ data: Data) -> HQWorkspaceSnapshot? {
        let d = JSONDecoder()
        d.keyDecodingStrategy = .convertFromSnakeCase
        guard let snap = try? d.decode(HQWorkspaceSnapshot.self, from: data), snap.schema == 1 else {
            return nil
        }
        return snap
    }

    nonisolated private static func fetchDigestRows() -> [PaletteDigestRow]? {
        if let data = getLocalServe(path: "/api/digest", timeout: 2.5),
           let rows = decodeDigestJSON(data)
        {
            return rows
        }
        let res = GtmuxCLI.captureBounded(["digest", "--json"], timeout: 5, outputLimit: 2_097_152)
        guard res.status == 0, let data = res.stdout.data(using: .utf8) else { return nil }
        return decodeDigestJSON(data)
    }

    nonisolated private static func fetchHQSnapshot() -> HQWorkspaceSnapshot? {
        if let data = getLocalServe(path: "/api/hq/workspace", timeout: 3.0),
           let snap = decodeHQSnapshotJSON(data)
        {
            return snap
        }
        return try? HQWorkspaceClient().summary()
    }

    nonisolated private static func sendProposalActionSync(id: String, action: String) -> Bool {
        if let ep = RadarSnapshotReader.currentServeEndpoint(),
           let body = try? JSONSerialization.data(withJSONObject: ["id": id, "action": action])
        {
            var req = URLRequest(
                url: ep.baseURL.appendingPathComponent("api/hq/proposals/act"),
                cachePolicy: .reloadIgnoringLocalCacheData,
                timeoutInterval: 8.0
            )
            req.httpMethod = "POST"
            req.httpBody = body
            req.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")

            let cfg = URLSessionConfiguration.ephemeral
            cfg.connectionProxyDictionary = [:]
            let session = URLSession(configuration: cfg)
            defer { session.finishTasksAndInvalidate() }

            let sem = DispatchSemaphore(value: 0)
            var ok = false
            let task = session.dataTask(with: req) { _, resp, _ in
                if let http = resp as? HTTPURLResponse, (200..<300).contains(http.statusCode) {
                    ok = true
                }
                sem.signal()
            }
            task.resume()
            _ = sem.wait(timeout: .now() + 8.5)
            if ok { return true }
        }
        let res = GtmuxCLI.captureBounded(["hq", "proposals", "act", "--id", id, "--action", action], timeout: 10)
        return res.status == 0
    }
}
