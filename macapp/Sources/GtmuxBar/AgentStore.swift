import AppKit
import SwiftUI

/// HQState is the supervisor's at-a-glance state on the HQ medallion — the SAME
/// six-state model as the mobile HQ disc (MOBILE §17), so the two surfaces read the
/// supervisor identically. Resolved by `AgentStore.hqState(...)`.
enum HQState: Equatable {
    case absent    // no supervisor session (grey, start affordance)
    case hqCall    // the supervisor itself is waiting on you (red + "!")
    case needsYou  // ≥1 worker is waiting (red + count)
    case resource  // the machine is at the RED resource tier (red + "⚠")
    case working   // the supervisor is processing a turn (cyan)
    case normal    // all quiet (green)
}

/// The `gtmux resource --json` report. The medallion needs only `machine.tier`; the HQ
/// card's machine row and the reader's machine tab (menubar-hq-report) read the rest.
/// Every field the Go side marks omitempty is optional here (a missing tier = healthy).
struct ResourceReport: Decodable, Equatable {
    struct Machine: Decodable, Equatable {
        var tier: String?
        var diskFreeGB: Int?
        var diskUsePct: Int?
        var memFreePct: Int?
        var memTier: String?
        var loadRatio: Double?
        var ncpu: Int?
        /// The core's own first-warning sentence ("memory warn"), "" or absent when fine.
        var warn: String?
        /// Language-independent warning code ("disk-low", "disk-critical", "load-high", ...).
        var warnKey: String?
        var battery: Battery?
        enum CodingKeys: String, CodingKey {
            case tier, ncpu, warn, battery
            case warnKey = "warn_key"
            case diskFreeGB = "disk_free_gb", diskUsePct = "disk_use_pct"
            case memFreePct = "mem_free_pct", memTier = "mem_tier", loadRatio = "load_ratio"
        }
    }
    struct Battery: Decodable, Equatable {
        var present: Bool
        var percent: Int
        var onAC: Bool
        var state: String?
        var timeLeft: String?
        enum CodingKeys: String, CodingKey {
            case present, percent, state
            case onAC = "on_ac", timeLeft = "time_left"
        }
    }
    struct AgentUse: Decodable, Equatable {
        var rssMB: Int
        var cpu: Double
        var procs: Int?
        var topCmd: String?
        var topRSSMB: Int?
        enum CodingKeys: String, CodingKey {
            case cpu, procs
            case rssMB = "rss_mb", topCmd = "top_cmd", topRSSMB = "top_rss_mb"
        }
    }
    struct Sample: Decodable, Equatable {
        var at: Int64
        var memFreePct: Int
        var diskUsePct: Int
        var loadRatio: Double
        enum CodingKeys: String, CodingKey {
            case at
            case memFreePct = "mem_free_pct", diskUsePct = "disk_use_pct", loadRatio = "load_ratio"
        }
    }
    struct Orphan: Decodable, Identifiable, Equatable {
        var pid: Int
        var rssMB: Int
        var cpu: Double
        var comm: String
        var kind: String?
        var hint: String?
        var id: Int { pid }
        enum CodingKeys: String, CodingKey { case pid, cpu, comm, kind, hint, rssMB = "rss_mb" }
    }
    var machine: Machine
    var agents: [String: AgentUse]?
    var orphans: [ResourceReport.Orphan]?
    var history: [ResourceReport.Sample]?
}

/// Status is the agent state language (DESIGN §1). Color is the ONLY status
/// channel (never used for agent identity); shape + glyph carry it too.
enum Status: String, CaseIterable {
    case waiting, working, idle, running

    /// Quiet agents share one user-facing group; raw status remains evidence.
    var section: Status { self == .running ? .idle : self }

    var color: Color {
        switch self {
        case .waiting: return Theme.Status.waiting
        case .working: return Theme.Status.working
        case .idle:    return Theme.Status.idle
        case .running: return Theme.Status.none
        }
    }

    var nsColor: NSColor {
        switch self {
        case .waiting: return Theme.Status.waitingNS
        case .working: return Theme.Status.workingNS
        case .idle:    return Theme.Status.idleNS
        case .running: return Theme.Status.noneNS
        }
    }

    /// Section/sort order: needs-you → working → idle → running (DESIGN §3).
    var rank: Int {
        switch self {
        case .waiting: return 0
        case .working: return 1
        case .idle:    return 2
        case .running: return 3
        }
    }
}

/// One agent pane, consuming `gtmux agents --json` (DESIGN §14). Tolerates older
/// JSON without the source/native fields (decodeIfPresent).
// RestorePlan mirrors the core's read-only restore preview. The menu bar uses
// --pending: missing saved sessions plus live detached sessions. The CLI remains
// the single source of truth, independent of external radar histories.
struct RestorePlan: Codable, Equatable {
    var savePath = ""
    var sessions: [RestorePlanSession] = []

    var agentCount: Int { sessions.reduce(0) { $0 + $1.agents.count } }
}

struct RestorePlanSession: Codable, Equatable, Identifiable {
    var name = ""
    var windows = 0
    var panes = 0
    var agents: [RestorePlanAgent] = []
    var state: String?
    var id: String { name }
}

// Go emits null for an empty plan and omits agents for plain-shell sessions.
// Both are known empty values, not a failed availability read.
extension RestorePlan {
    enum CodingKeys: String, CodingKey { case savePath, sessions }
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        savePath = try c.decode(String.self, forKey: .savePath)
        sessions = try c.decodeIfPresent([RestorePlanSession].self, forKey: .sessions) ?? []
    }
}

extension RestorePlanSession {
    enum CodingKeys: String, CodingKey { case name, windows, panes, agents, state }
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        name = try c.decode(String.self, forKey: .name)
        windows = try c.decode(Int.self, forKey: .windows)
        panes = try c.decode(Int.self, forKey: .panes)
        agents = try c.decodeIfPresent([RestorePlanAgent].self, forKey: .agents) ?? []
        state = try c.decodeIfPresent(String.self, forKey: .state)
    }
}

struct RestorePlanAgent: Codable, Equatable, Identifiable {
    var agent = ""
    var loc = ""
    var cwd = ""
    var sessionId = ""
    var goal = ""
    var alive = true
    var id: String { loc + sessionId }

    /// What to show as the conversation's label: its goal, else the directory.
    var label: String { goal.isEmpty ? cwd : goal }
}

struct Agent: Identifiable, Equatable {
    var paneID = ""
    var session = ""
    var window = ""
    var pane = ""
    var loc = ""
    var agent = ""
    var status = "running"
    var task = ""
    var latest = false
    var activity = false
    // native-terminal generalization (DESIGN §7)
    var source = "tmux"
    // "supervisor" marks the hq (中控) session — rendered as its OWN layer (the HQ
    // card above the sections), never stacked inside the status groups. "" = normal.
    var role = ""
    var project = ""
    var terminal = ""
    var follow: SessionFollowSettings?
    var homeID = ""
    var creationClient = ""
    var currentClient = ""
    var launchHost: LaunchHost?
    var observedConversation: ConversationObservation?
    var canReadConversation: Bool?
    var client = ""  // native Codex origin: chatgpt_desktop | terminal
    var tab = ""
    var activityAt = 0 // epoch seconds of last activity (for relative time); 0 = unknown
    var since = 0      // epoch seconds the current state began (for a "working 7m" duration)
    var sinceUncertain = false
    var icon = ""      // identity icon hint: a .app path (→ that app's real icon) or an image path
    // native (source=="native") only: the agent session id (adopt key) + the core's
    // verdict that `gtmux adopt` would take it now (idle, resumable, conversation on
    // disk, not a ChatGPT desktop thread).
    var sessionID = ""
    var adoptable = false
    // errored-idle modifier: this idle session ended on an API/tool error. Surfaces
    // mark it with an amber ⚠ (NOT red — red is waiting). false = finished normally.
    var errored = false
    var errorText = ""
    // background-running modifier: this idle session's turn ended with background
    // work (a run_in_background shell, …) still in flight. Marked with an amber ⧗
    // (NOT red). false = truly finished. bgCount = how many; bgText = a short label.
    var bg = false
    var bgCount = 0
    var bgText = ""
    var bgItems: [BackgroundItem] = []
    /// No terminal client is attached to this pane's session — nothing on screen is
    /// showing it, so a click cannot "bring its tab forward" (there is no tab). gtmux
    /// opens one instead of doing nothing, but the row says so first: a jump that
    /// silently did nothing read as a broken app.
    var detached = false
    // watched (tiered-pane-control): this row is a user-promoted PLAIN pane, not a
    // coding agent — no agent status. Rendered in its OWN "watched" section below the
    // agent sections, visually distinct. false = a normal agent.
    var watched = false
    // Human-side cross-surface review/unread state (session-review-flag).
    var needsReview = false
    var reviewSource: String? = nil
    var reviewAt: Int? = nil

    var id: String {
        if !paneID.isEmpty { return paneID }
        if isNative && !sessionID.isEmpty { return "native:\(homeID.isEmpty ? "" : homeID + ":")\(sessionID)" }
        return "\(source):\(terminal):\(tab):\(project):\(agent)"
    }
    var state: Status { Status(rawValue: status) ?? .running }
    var isNative: Bool { source == "native" }
    var isDesktop: Bool { isNative && (currentClient == "unconfirmed" || client == "chatgpt_desktop") }
    var readableConversation: Bool { isNative && (canReadConversation ?? (currentClient.isEmpty && client == "chatgpt_desktop")) }
    var statusOnlyDesktop: Bool { isDesktop && follow?.hq != true }
    var isSupervisor: Bool { role == "supervisor" }

    /// Row line 1 (bold): the coding agent's OWN session name — the title it sets
    /// on its pane (what you see as the terminal title), NOT the tmux session or a
    /// cwd-derived project. Falls back to the tmux session / native project when
    /// the agent set no title yet.
    var primary: String {
        if !task.isEmpty { return task }
        if isNative { return project.isEmpty ? terminal : project }
        return session.isEmpty ? loc : session
    }
    /// Row line 2 (dim): where it lives — tmux "session · %pane", or the native
    /// terminal. This is context for the bold agent session name above it.
    var secondary: String {
        if isNative { return terminal }
        let base = session.isEmpty ? loc : session
        let location = paneID.isEmpty ? base : "\(base) · \(paneID)"
        return observedConversation == nil ? location : location + " · " + (L10n.shared.lang == "zh" ? "关联待确认" : "Association pending")
    }

    /// CLI args to jump to this agent (DESIGN §7): tmux by pane id, native by
    /// terminal app + tab title.
    func jumpArgs() -> [String] {
        if isNative { return ["focus", "--terminal", terminal, "--tab", tab] }
        return ["focus", paneID]
    }
}

struct BackgroundItem: Decodable, Equatable {
    let kind: String
    let label: String
    let detail: String
    init(kind: String = "task", label: String, detail: String = "") {
        self.kind = kind
        self.label = label
        self.detail = detail
    }
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        kind = (try? c.decode(String.self, forKey: .kind)) ?? "task"
        label = (try? c.decode(String.self, forKey: .label)) ?? ""
        detail = (try? c.decode(String.self, forKey: .detail)) ?? ""
    }
    enum CodingKeys: String, CodingKey { case kind, label, detail }
}

struct ConversationObservation: Decodable, Equatable {
    let sessionID: String
    let homeID: String
    let state: String
    enum CodingKeys: String, CodingKey { case sessionID = "session_id", homeID = "home_id", state }
}

extension Agent: Decodable {
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        func s(_ k: CodingKeys) -> String { (try? c.decode(String.self, forKey: k)) ?? "" }
        func b(_ k: CodingKeys) -> Bool { (try? c.decode(Bool.self, forKey: k)) ?? false }
        paneID = s(.paneID); session = s(.session); window = s(.window); pane = s(.pane)
        loc = s(.loc); agent = s(.agent); task = s(.task)
        status = (try? c.decode(String.self, forKey: .status)) ?? "running"
        latest = b(.latest); activity = b(.activity)
        source = (try? c.decode(String.self, forKey: .source)) ?? "tmux"
        role = s(.role)
        homeID = s(.homeID); creationClient = s(.creationClient); currentClient = s(.currentClient)
        launchHost = try? c.decode(LaunchHost.self, forKey: .launchHost)
        observedConversation = try? c.decode(ConversationObservation.self, forKey: .observedConversation)
        canReadConversation = try? c.decode(Bool.self, forKey: .canReadConversation)
        follow = try? c.decode(SessionFollowSettings.self, forKey: .follow)
        project = s(.project); terminal = s(.terminal); client = s(.client); tab = s(.tab)
        activityAt = (try? c.decode(Int.self, forKey: .activityAt)) ?? 0
        since = (try? c.decode(Int.self, forKey: .since)) ?? 0
        sinceUncertain = b(.sinceUncertain)
        icon = s(.icon)
        sessionID = s(.sessionID); adoptable = b(.adoptable)
        errored = b(.errored); errorText = s(.errorText)
        bg = b(.bg); bgCount = (try? c.decode(Int.self, forKey: .bgCount)) ?? 0; bgText = s(.bgText)
        bgItems = (try? c.decode([BackgroundItem].self, forKey: .bgItems)) ?? []
        detached = b(.detached)
        watched = b(.watched)
        needsReview = b(.needsReview)
        reviewSource = try? c.decode(String.self, forKey: .reviewSource)
        reviewAt = try? c.decode(Int.self, forKey: .reviewAt)
    }
    enum CodingKeys: String, CodingKey {
        case observedConversation = "observed_conversation"
        case launchHost = "launch_host"
        case homeID = "home_id", creationClient = "creation_client", currentClient = "current_client", canReadConversation = "can_read_conversation"
        case paneID = "pane_id"
        case session, window, pane, loc, agent, status, task, latest, activity, watched
        case source, role, project, terminal, client, tab, icon, since, adoptable, bg, follow
        case activityAt = "activity_at"
        case sinceUncertain = "since_uncertain"
        case sessionID = "session_id"
        case errored = "error"
        case detached
        case errorText = "error_text"
        case bgCount = "bg_count"
        case bgText = "bg_text"
        case bgItems = "bg_items"
        case needsReview = "needs_review"
        case reviewSource = "review_source"
        case reviewAt = "review_at"
    }
}

/// AgentStore polls the CLI and publishes agents to SwiftUI. Plain (non-actor)
/// ObservableObject so AppKit reads it on the main thread; the @Published write
/// is marshaled to main by refresh().
final class AgentStore: ObservableObject {
    @Published private(set) var agents: [Agent] = []

    // The fast poll can take longer than its 1.5s timer interval (native Codex
    // discovery scans rollout files). Never let a slow tick pile up CLI children.
    private let refreshGate = AgentRefreshGate()
    private let resourceGate = AgentRefreshGate()
    private let restoreGate = AgentRefreshGate()
    private let readPoll: ([String]) -> Data?
    private let readAgents: () -> [Agent]?
    private let readResource: () -> ResourceReport?
    private var hasRefreshed = false
    private var lastRefreshFailed = false

    init() {
        self.readPoll = { RadarSnapshotReader.shared.capture($0) }
        self.readAgents = { RadarSnapshotReader.shared.captureAgents() }
        self.readResource = { RadarSnapshotReader.shared.captureResource() }
    }

    init(readPoll: @escaping ([String]) -> Data?) {
        self.readPoll = readPoll
        self.readAgents = {
            guard let data = readPoll(["agents", "--json"]) else { return nil }
            return try? JSONDecoder().decode([Agent].self, from: data)
        }
        self.readResource = {
            guard let data = readPoll(["resource", "--json"]) else { return nil }
            return try? JSONDecoder().decode(ResourceReport.self, from: data)
        }
    }

    /// True while a restore this app started is still running.
    ///
    /// A restore opens a tab per session and can take many seconds. Until this existed the
    /// row looked identical before and after the click, so the honest reading of the screen
    /// was "nothing happened" and the natural response was to click again — which used to
    /// restore the whole working set twice. The CLI now refuses the second run outright
    /// (a process-owned restore lease); this is the half that keeps the user from having to find out.
    @Published private(set) var restoring = false

    @Published private(set) var restoreError = false
    func beginRestore() { restoreError = false; restoring = true }
    func endRestore(failed: Bool = false) { restoring = false; restoreError = failed }

    /// Test seam: the section grouping is a pure function of `agents`, and the poll that
    /// normally fills it needs a live tmux. Without this the grouping — where a failure
    /// is either seen or buried — could only be checked by eye.
    func setAgentsForTesting(_ rows: [Agent]) { agents = rows }

    /// Only missing saved sessions or detached live sessions. nil means unknown.
    @Published private(set) var restorePlan: RestorePlan?

    var showsRestore: Bool { restoring || restoreError || (restorePlan.map { !$0.sessions.isEmpty } ?? true) }

    /// Independent of radar rows: external histories and partial recovery do not
    /// determine whether tmux has a working set left to restore. Runs on a slow
    /// timer and when opening the menu, never on the fast agent poll.
    func refreshRestorePlan() {
        guard restoreGate.enter() else { return }
        DispatchQueue.global(qos: .utility).async {
            let plan = self.readPoll(["restore", "--plan", "--pending", "--json"])
                .flatMap { try? JSONDecoder().decode(RestorePlan.self, from: $0) }
            DispatchQueue.main.async {
                // Release before publication: a subscriber may immediately request
                // another read, which must not be dropped as still in flight.
                self.restoreGate.leave()
                self.restorePlan = plan
            }
        }
    }

    /// The machine's resource severity tier ("" | "amber" | "red"), from a slow
    /// `gtmux resource --json` poll. Feeds the HQ medallion's `resource` state — which
    /// reddens ONLY on "red" (a genuine bottleneck), never a soft "amber" (低噪, in
    /// parity with the mobile HQ disc).
    @Published private(set) var machineTier: String = ""
    /// The whole machine snapshot behind that tier, for the HQ card's machine row
    /// (menubar-hq-report). nil until the first slow poll answers.
    @Published private(set) var resource: ResourceReport?

    func refresh() {
        guard refreshGate.enter() else { return }
        DispatchQueue.global(qos: .userInitiated).async {
            defer { self.refreshGate.leave() }
            guard let decoded = self.readAgents() else {
                DispatchQueue.main.async { self.lastRefreshFailed = true }
                return
            }
            DispatchQueue.main.async {
                let shouldPublish = !self.hasRefreshed || self.lastRefreshFailed || self.agents != decoded
                self.hasRefreshed = true
                self.lastRefreshFailed = false
                if shouldPublish {
                    self.agents = decoded
                }
            }
        }
    }

    /// Poll the machine resource tier (a SECOND, slow shell-out — the machine changes on
    /// a human/hardware cadence, not per fast tick). Driven by its own ~25s timer, not
    /// the fast agents refresh. Reads local serve `/api/resource` with CLI fallback.
    func refreshResource() {
        guard resourceGate.enter() else { return }
        DispatchQueue.global(qos: .utility).async {
            defer { self.resourceGate.leave() }
            guard let report = self.readResource() else { return }
            let tier = report.machine.tier ?? ""
            DispatchQueue.main.async {
                if self.machineTier != tier { self.machineTier = tier }
                if self.resource != report { self.resource = report }
            }
        }
    }

    /// Test seam: inject agents synchronously (used by unit tests).
    func setForTesting(_ a: [Agent]) { agents = a }

    /// Test seam: inject the resource tier synchronously.
    func setTierForTesting(_ t: String) { machineTier = t }

    // counts
    var managedAgents: [Agent] { agents.filter { !$0.statusOnlyDesktop } }
    var total: Int { managedAgents.count }
    var waiting: Int { managedAgents.filter { $0.state == .waiting }.count }
    var working: Int { managedAgents.filter { $0.state == .working }.count }
    var idleCount: Int { total - waiting - working } // idle + running, matches CLI summary

    /// Most-urgent overall state, for the status-bar glyph (DESIGN §2).
    var mostUrgent: Status {
        if waiting > 0 { return .waiting }
        if working > 0 { return .working }
        if managedAgents.contains(where: { $0.state == .idle }) { return .idle }
        return .running // also the calm/none case when empty
    }

    /// The status-bar count (DESIGN §2 / HANDOFF P0.4): the most-urgent ACTIONABLE
    /// state's count — waiting, else working, else NOTHING. The done (idle) state
    /// carries NO count: its ✓ glyph already says "your turn", and a number there just
    /// adds noise to the calm state (this reverts the earlier ITERATIONS-D1 done-count
    /// per the newer HANDOFF authority). Counts INCLUDE HQ— the supervisor is one more
    /// thing that can be waiting on you (waiting/working don't exclude it).
    var badge: String {
        if waiting > 0 { return "\(waiting)" }
        if working > 0 { return "\(working)" }
        return ""
    }

    /// Agents grouped into three activity sections, in fixed order, each non-empty
    /// section only. Applies fuzzy search.
    /// `errored` marks the section of idle sessions whose turn ended on a FAILURE. It is
    /// a section, not a status: the state language has exactly four states, and an error
    /// is a fact about how an idle turn ENDED. It gets its own group because "finished"
    /// and "stopped on an error" ask different things of the reader, and burying the
    /// second among the first put a session that needs a person under a green ✓.
    ///
    /// It is NOT folded into `waiting` either — that section means an agent is asking
    /// something you can answer, and an error is not a question (commander, 2026-08-17).
    func sections(query: String) -> [(status: Status, errored: Bool, agents: [Agent])] {
        var out: [(Status, Bool, [Agent])] = []
        for st in [Status.waiting, .working, .idle] {
            // Native (non-tmux) sessions are their own category, not mixed into the
            // tmux status groups.
            // The supervisor renders as its own HQ card, never inside the sections.
            // Watched (opt-in plain) panes render in their OWN section below, not here.
            let group = agents.filter {
                $0.state.section == st && !($0.state == .idle && $0.errored)
                    && !$0.isNative && !$0.isSupervisor && !$0.watched && matches($0, query)
            }
            // Finished (idle): most-recently-finished first (its `since` is frozen at
            // last activity, so order stays stable). Other sections: by name.
            let rows = st == .idle
                ? group.sorted { l, r in l.since != r.since ? l.since > r.since : l.id < r.id }
                : group.sorted { l, r in
                    let cmp = l.primary.localizedCaseInsensitiveCompare(r.primary)
                    return cmp != .orderedSame ? cmp == .orderedAscending : l.id < r.id
                }
            if !rows.isEmpty { out.append((st, false, rows)) }
            // Right after "needs you", before "working".
            if st == .waiting {
                let bad = agents
                    .filter { $0.errored && $0.state == .idle && !$0.isNative && !$0.isSupervisor
                        && !$0.watched && matches($0, query) }
                    .sorted { l, r in l.since != r.since ? l.since > r.since : l.id < r.id }
                if !bad.isEmpty { out.append((.idle, true, bad)) }
            }
        }
        return out
    }

    struct RadarSection: Equatable {
        let status: Status
        let errored: Bool
        let agents: [Agent]
        var hasUnread: Bool { agents.contains { $0.needsReview } }
    }

    /// Groups tmux worker agents into Waiting -> Errored -> Working -> Idle.
    /// Flagged unread/bookmarked panes stay inside their execution-state section;
    /// inside Idle, unread panes float to the top sorted by reviewAt desc so they
    /// stand out without adding a separate orthogonal section axis.
    func radarSections(query: String) -> [RadarSection] {
        Self.groupRadarSections(agents, query: query)
    }

    static func groupRadarSections(_ agents: [Agent], query: String = "") -> [RadarSection] {
        let eligible = agents.filter { !$0.isNative && !$0.isSupervisor && !$0.watched && matchesFilter($0, query) }
        var out: [RadarSection] = []

        let waiting = eligible
            .filter { $0.state.section == .waiting }
            .sorted { l, r in
                let cmp = l.primary.localizedCaseInsensitiveCompare(r.primary)
                return cmp != .orderedSame ? cmp == .orderedAscending : l.id < r.id
            }
        if !waiting.isEmpty {
            out.append(RadarSection(status: .waiting, errored: false, agents: waiting))
        }

        let errored = eligible
            .filter { $0.errored && $0.state == .idle }
            .sorted { l, r in
                if l.since != r.since { return l.since > r.since }
                return l.id < r.id
            }
        if !errored.isEmpty {
            out.append(RadarSection(status: .idle, errored: true, agents: errored))
        }

        let working = eligible
            .filter { $0.state.section == .working }
            .sorted { l, r in
                let cmp = l.primary.localizedCaseInsensitiveCompare(r.primary)
                return cmp != .orderedSame ? cmp == .orderedAscending : l.id < r.id
            }
        if !working.isEmpty {
            out.append(RadarSection(status: .working, errored: false, agents: working))
        }

        let idle = eligible
            .filter { $0.state.section == .idle && !$0.errored }
            .sorted { l, r in
                if l.needsReview != r.needsReview { return l.needsReview }
                if l.needsReview {
                    let a = l.reviewAt ?? l.since
                    let b = r.reviewAt ?? r.since
                    if a != b { return a > b }
                }
                if l.since != r.since { return l.since > r.since }
                return l.id < r.id
            }
        if !idle.isEmpty {
            out.append(RadarSection(status: .idle, errored: false, agents: idle))
        }

        return out
    }

    private static func matchesFilter(_ a: Agent, _ q: String) -> Bool {
        let q = q.trimmingCharacters(in: .whitespacesAndNewlines)
        if q.isEmpty { return true }
        let hay = [a.session, a.loc, a.agent, a.task, a.paneID, a.project, a.terminal, a.tab, a.errorText, a.bgText]
            .joined(separator: " ")
            .lowercased()
        return q.lowercased().split(separator: " ").allSatisfy { hay.contains($0) }
    }

    /// The live supervisor (中控) session, if any — rendered as the HQ card above
    /// the sections (its own layer, per the hq-presentation change).
    var supervisor: Agent? { agents.first { $0.isSupervisor } }

    /// Non-supervisor, non-native sessions waiting on you — the count that drives the HQ
    /// medallion's `needsYou` state (mirrors the mobile disc's worker filter).
    var workerWaiting: Int {
        agents.filter { !$0.isSupervisor && (!$0.isNative || ($0.isDesktop && $0.follow?.hq == true)) && $0.state == .waiting }.count
    }

    /// The HQ medallion's state — the same six-state model + priority as the mobile HQ
    /// disc (MOBILE §17). Resource reddens ONLY on the RED tier (a soft amber does not).
    var hqState: HQState {
        AgentStore.hqState(supervisor: supervisor, waiting: workerWaiting, resourceCritical: machineTier == "red")
    }

    /// Pure HQ-state resolver (priority-ordered) — mirrors the mobile `discState` so both
    /// surfaces read the supervisor identically. Static + pure for unit testing.
    static func hqState(supervisor: Agent?, waiting: Int, resourceCritical: Bool) -> HQState {
        guard let hq = supervisor else { return .absent }
        if hq.state == .waiting { return .hqCall }   // HQ's own call is top
        if waiting > 0 { return .needsYou }          // a worker waiting outranks resource
        if resourceCritical { return .resource }     // a genuine bottleneck (red tier only)
        if hq.state == .working { return .working }
        return .normal
    }

    /// The HQ intelligence headline's KIND — a pure, testable classification of the
    /// chief-of-staff conclusion the view renders as a sentence. Extracted from the view
    /// so it is unit-testable AND can't silently disagree with the medallion color: EVERY
    /// red state (.hqCall / .needsYou / .resource) maps to a non-`allNormal` kind, so the
    /// row never shows red next to "all normal — nothing needs you". Fixes the reported
    /// contradiction where a red resource tier still read "all normal".
    enum FleetHeadline: Equatable {
        case call                              // HQ itself needs your decision
        case worker(name: String, others: Int) // exactly one worker waiting on you
        case workers(Int)                      // N workers waiting on you
        case resource                          // machine under resource pressure (red tier)
        case allNormal                         // a quiet fleet
    }

    /// Pure resolver for the HQ headline (hq-meta-layer). Priority mirrors hqState: HQ
    /// call > worker(s) waiting > resource pressure > all normal. Keying the resource
    /// branch HERE is what stops the "red row + 'all normal' text" divergence.
    static func fleetHeadline(state: HQState, agents: [Agent]) -> FleetHeadline {
        if state == .hqCall { return .call }
        let workers = agents.filter { !$0.isSupervisor && (!$0.isNative || ($0.isDesktop && $0.follow?.hq == true)) }
        let waiting = workers.filter { $0.state == .waiting }
        if waiting.count == 1 {
            let f = waiting[0]
            return .worker(name: f.session.isEmpty ? f.primary : f.session, others: workers.count - 1)
        }
        if waiting.count > 1 { return .workers(waiting.count) }
        if state == .resource { return .resource }
        return .allNormal
    }

    /// Sensed non-tmux (native) sessions — their own category, most-recent first.
    /// Sense-only: no jump/reply; adoptable ones can be pulled into tmux.
    func nativeSessions(query: String, desktop: Bool = false) -> [Agent] {
        agents.filter { $0.isNative && $0.isDesktop == desktop && matches($0, query) }
            .sorted { l, r in l.since != r.since ? l.since > r.since : l.id < r.id }
    }

    /// User-watched PLAIN panes (tiered-pane-control) — their OWN section below the
    /// agent sections, so a promoted dev-server / log pane rides along without ever
    /// competing with "which agent needs you". By loc, so the order is stable.
    func watchedPanes(query: String) -> [Agent] {
        agents.filter { $0.watched && matches($0, query) }
            .sorted { l, r in
                let cmp = l.loc.localizedCaseInsensitiveCompare(r.loc)
                return cmp != .orderedSame ? cmp == .orderedAscending : l.id < r.id
            }
    }

    /// Matching supervisor (HQ) session when present and matching `query`.
    func matchingSupervisor(query: String) -> Agent? {
        guard let sup = supervisor, matches(sup, query) else { return nil }
        return sup
    }

    /// Panes eligible for the web-shared-input allowlist (Preferences → Shared
    /// input). Real tmux panes only — a guest types via `tmux send-keys`, so
    /// native/hook-less rows can't be targets. Ordered like the radar (state
    /// rank → session title) so the host recognises each pane by the SAME
    /// identity (avatar + `primary` session name) shown in the session list,
    /// not an indistinguishable "Claude Code · %N".
    var shareablePanes: [Agent] {
        agents
            .filter { !$0.isNative && !$0.paneID.isEmpty }
            .sorted { l, r in
                if l.state.rank != r.state.rank { return l.state.rank < r.state.rank }
                let cmp = l.primary.localizedCaseInsensitiveCompare(r.primary)
                return cmp != .orderedSame ? cmp == .orderedAscending : l.id < r.id
            }
    }

    /// Flattened, ordered agent list (for keyboard navigation).
    func ordered(query: String) -> [Agent] {
        sections(query: query).flatMap { $0.agents }
    }

    /// Fuzzy match over session/project/window/task/agent/pane (DESIGN §4).
    func matches(_ a: Agent, _ query: String) -> Bool {
        searchScore(a, query) > 0
    }

    /// Relevance score for search ranking: exact > prefix > primary substring >
    /// secondary substring > subsequence fuzzy match. Returns 0 when unmatched.
    func searchScore(_ a: Agent, _ query: String) -> Int {
        let q = query.trimmingCharacters(in: .whitespaces).lowercased()
        if q.isEmpty { return 1 }
        var primaryFields = [a.primary, a.session, a.paneID]
        if a.isSupervisor { primaryFields.append("hq") }
        let normalizedPrimary = primaryFields
            .map { $0.trimmingCharacters(in: .whitespaces).lowercased() }
            .filter { !$0.isEmpty }
        if normalizedPrimary.contains(where: { $0 == q }) { return 100 }
        if normalizedPrimary.contains(where: { $0.hasPrefix(q) }) { return 80 }
        if normalizedPrimary.contains(where: { $0.contains(q) }) { return 60 }

        let primaryPinyin = PalettePinyinSearch.matchScore(fields: normalizedPrimary, query: q)
        if primaryPinyin >= 50 { return primaryPinyin }

        var secondaryFields = [a.project, a.window, a.terminal, a.tab, a.task, a.agent, a.errorText, a.bgText]
        if a.isSupervisor { secondaryFields.append("supervisor") }
        let normalizedSecondary = secondaryFields
            .map { $0.trimmingCharacters(in: .whitespaces).lowercased() }
            .filter { !$0.isEmpty }
        if normalizedSecondary.contains(where: { $0.contains(q) }) { return 40 }

        let combinedPinyin = PalettePinyinSearch.matchScore(fields: normalizedPrimary + normalizedSecondary, query: q)
        let bestPinyin = max(primaryPinyin, combinedPinyin)
        if bestPinyin > 0 { return bestPinyin }

        let hay = (normalizedPrimary + normalizedSecondary).joined(separator: " ")
        return Self.fuzzy(q, in: hay) ? 20 : 0
    }

    /// Relevance score for text/keyword entries such as built-in palette commands.
    static func textSearchScore(primary: [String], keywords: [String], query: String) -> Int {
        let q = query.trimmingCharacters(in: .whitespaces).lowercased()
        if q.isEmpty { return 1 }
        let pNorm = primary.map { $0.lowercased() }.filter { !$0.isEmpty }
        if pNorm.contains(where: { $0 == q }) { return 100 }
        if pNorm.contains(where: { $0.hasPrefix(q) }) { return 80 }
        if pNorm.contains(where: { $0.contains(q) }) { return 60 }
        let kNorm = keywords.map { $0.lowercased() }.filter { !$0.isEmpty }
        if kNorm.contains(where: { $0 == q }) { return 75 }
        if kNorm.contains(where: { $0.hasPrefix(q) }) { return 55 }
        if kNorm.contains(where: { $0.contains(q) }) { return 40 }
        let pinyinScore = PalettePinyinSearch.matchScore(fields: pNorm + kNorm, query: q)
        if pinyinScore > 0 { return pinyinScore }
        let hay = (pNorm + kNorm).joined(separator: " ")
        return Self.fuzzy(q, in: hay) ? 20 : 0
    }

    /// Sort an already-ordered agent array by descending search relevance when `query` is
    /// non-empty, preserving relative order on ties (used by Command Palette search).
    func rankBySearch(_ rows: [Agent], query: String) -> [Agent] {
        let q = query.trimmingCharacters(in: .whitespaces)
        if q.isEmpty { return rows }
        return rows.enumerated().sorted { l, r in
            let ls = searchScore(l.element, q)
            let rs = searchScore(r.element, q)
            if ls != rs { return ls > rs }
            return l.offset < r.offset
        }.map(\.element)
    }

    /// Subsequence fuzzy match (all chars of needle appear in order).
    static func fuzzy(_ needle: String, in hay: String) -> Bool {
        if hay.contains(needle) { return true }
        var it = hay.makeIterator()
        for ch in needle {
            var found = false
            while let h = it.next() {
                if h == ch { found = true; break }
            }
            if !found { return false }
        }
        return true
    }
}
