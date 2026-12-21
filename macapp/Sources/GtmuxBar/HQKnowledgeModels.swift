import Foundation

/// How many recent entries lead the knowledge index.
///
/// Small on purpose: this answers "what did it just learn", which is a glance, not a
/// browse. Everything else is reachable under its topic, so the number is a display
/// choice and not a limit on what can be acted on.
let KBRecentCount = 12

/// The other language's half of an entry (kb-bilingual).
struct KBAlt: Decodable, Equatable {
    let lang: String
    let title: String
    let body: String?
}

/// One read-only revision record returned by `gtmux knowledge history <id> --json`.
struct KBRevisionRow: Decodable, Identifiable, Equatable {
    let revision: String
    let entryID: String
    let at: Int64
    let op: String
    let title: String
    let body: String?
    let why: String?
    let origin: String?
    let sensitive: Bool?
    let encrypted: Bool?
    let current: Bool?

    var id: String { "\(revision)-\(at)-\(op)" }

    enum CodingKeys: String, CodingKey {
        case revision, at, op, title, body, why, origin, sensitive, encrypted, current
        case entryID = "id"
    }
}

struct KBHistoryPayload: Decodable, Equatable {
    let id: String
    let revisions: [KBRevisionRow]
}

/// One knowledge entry, as `gtmux knowledge list --json` prints it.
struct KBEntry: Decodable, Identifiable {
    let id: String
    let revision: String?
    let topic: String
    let title: String
    let at: Int64?
    let promotedAt: Int64?
    let landedAt: Int64?
    let promoteWhy: String?
    let promoteTarget: String?
    let landedRef: String?
    /// The entry's prose. `knowledge list --json` already carries it, so opening one
    /// entry costs no second process.
    let body: String?
    /// The three axes (hq-knowledge-engine): what it is, where it came from and how
    /// often, who must know it. `kindAssumed` marks a kind the migration guessed;
    /// `issueUrl` is the everyone audience's exit on a pending promotion.
    let kind: String?
    let kindAssumed: Bool?
    let provenance: String?
    let hits: Int?
    let audience: String?
    let audienceRepo: String?
    let status: String?
    let issueUrl: String?
    /// Language (kb-bilingual): the entry's own, whether it was inferred, and the other
    /// language's half when HQ wrote one. Absent from an older CLI: the source, untagged.
    let lang: String?
    let langAssumed: Bool?
    let alt: KBAlt?
    /// The commander's own detail (kb-sensitive-entries): stays on this machine, shown
    /// with a lock. Absent from an older CLI.
    let sensitive: Bool?

    enum CodingKeys: String, CodingKey {
        case id, revision, topic, title, at, body
        case promotedAt, landedAt, promoteWhy, promoteTarget, landedRef
        case kind, kindAssumed, provenance, hits, audience, audienceRepo, status, issueUrl
        case lang, langAssumed, alt, sensitive
    }

    /// resolved picks the half a reader gets — one rule on every surface: the source
    /// when it is the reader's language, else the alternate when that is, else the source
    /// with a tag naming its language.
    func resolved(_ readerLang: String) -> (title: String, body: String?, tag: String) {
        guard let l = lang, !l.isEmpty, l != readerLang else { return (title, body, "") }
        if let a = alt, a.lang == readerLang, !a.title.isEmpty { return (a.title, a.body ?? body, "") }
        return (title, body, l)
    }

    /// The title as shown: resolved, tagged when the reader did not get their language.
    func displayTitle(_ readerLang: String) -> String {
        let r = resolved(readerLang)
        return r.tag.isEmpty ? r.title : r.title + " [" + r.tag + "]"
    }

    /// The shown title split into the identifier at its head and the sentence after it.
    func titleParts(_ readerLang: String) -> (key: String?, rest: String) {
        splitTitleKey(displayTitle(readerLang), id: id)
    }

    /// The memberwise shape older callers and tests use, with the axes optional: a row
    /// that predates them is a row without them.
    init(
        id: String, topic: String, title: String, at: Int64?, promotedAt: Int64?, landedAt: Int64?,
        promoteWhy: String?, promoteTarget: String?, landedRef: String?, body: String?,
        kind: String? = nil, kindAssumed: Bool? = nil, provenance: String? = nil, hits: Int? = nil,
        audience: String? = nil, audienceRepo: String? = nil, status: String? = nil,
        issueUrl: String? = nil,
        lang: String? = nil, langAssumed: Bool? = nil, alt: KBAlt? = nil, sensitive: Bool? = nil, revision: String? = nil
    ) {
        self.id = id
        self.revision = revision
        self.topic = topic
        self.title = title
        self.at = at
        self.promotedAt = promotedAt
        self.landedAt = landedAt
        self.promoteWhy = promoteWhy
        self.promoteTarget = promoteTarget
        self.landedRef = landedRef
        self.body = body
        self.kind = kind
        self.kindAssumed = kindAssumed
        self.provenance = provenance
        self.hits = hits
        self.audience = audience
        self.audienceRepo = audienceRepo
        self.status = status
        self.issueUrl = issueUrl
        self.lang = lang
        self.langAssumed = langAssumed
        self.alt = alt
        self.sensitive = sensitive
    }

    /// The axes as one metadata line: `pitfalls? · from mined ×6 · for this machine`.
    func axesLine(_ l10n: L10n) -> String {
        var parts: [String] = []
        if let k = kind, !k.isEmpty { parts.append(knowledgeKind(k, l10n) + ((kindAssumed ?? false) ? l10n.tr(" (unconfirmed category)", "（类别待确认）") : "")) }
        if let pv = provenance, !pv.isEmpty {
            var s = l10n.tr("Source: ", "来源：") + knowledgeProvenance(pv, l10n)
            if let h = hits, h > 1 { s += " ×\(h)" }
            parts.append(s)
        }
        if status == "hypothesis" { parts.append(l10n.tr("hypothesis", "待验证")) }
        if sensitive ?? false { parts.append(l10n.tr("Personal details", "个人资料")) }
        return parts.joined(separator: " · ")
    }

    /// Promoted and not yet carried: the one part of the knowledge lifecycle that waits on
    /// a person.
    var pending: Bool { (promotedAt ?? 0) > 0 && (landedAt ?? 0) == 0 }
}

/// splitTitleKey pulls the KEY off the head of an entry title.
///
/// HQ writes titles as "kb-entry-date-is-utc KB 条目落款用 UTC,…": a stable identifier
/// followed by the prose. Both matter, but not equally and not in the same voice. Printed
/// as one run, four kebab words take the most prominent line of a row and say the least,
/// which is what the reader sees first in a rail this narrow. The phone and iPad have set
/// the identifier on its own line in a monospace face since #1099; this surface went on
/// running the two together (reported 2026-09-18).
///
/// The split is decided by EVIDENCE, not by shape. A pass keyed on "looks kebab-case"
/// turns "well-known trap in the office network" into a key plus a fragment, and a title
/// losing its first phrase to a guess is worse than a title with a plain head. So the head
/// must also match the entry's own id, which the ledger derives from the title.
///
/// The id keeps only the first six words (knowledge.Slug caps it there), so a longer key
/// is compared by its first six; the key SHOWN is still the whole head. Same rule, same
/// number, as `splitTitleKey` in mobileapp/src/screens/knowledgeModel.ts.
let kbIDSlugWords = 6

func splitTitleKey(_ title: String, id: String) -> (key: String?, rest: String) {
    let trimmed = title.trimmingCharacters(in: .whitespacesAndNewlines)
    guard let sep = trimmed.firstIndex(where: { $0 == ":" || $0.isWhitespace }) else {
        return (nil, title)
    }
    let head = String(trimmed[trimmed.startIndex..<sep])
    let words = head.split(separator: "-", omittingEmptySubsequences: false)
    guard words.count >= 2,
        words.allSatisfy({ w in
            !w.isEmpty && w.allSatisfy { $0.isASCII && (($0.isLetter && $0.isLowercase) || $0.isNumber) }
        })
    else { return (nil, title) }
    let rest = trimmed[trimmed.index(after: sep)...].drop(while: { $0.isWhitespace })
    guard !rest.isEmpty else { return (nil, title) }
    let slug = id.split(separator: "/").last.map(String.init) ?? ""
    guard slug.hasPrefix(words.prefix(kbIDSlugWords).joined(separator: "-")) else {
        return (nil, title)
    }
    return (head, String(rest))
}

/// One pending-distill candidate, as `gtmux capture --list --json` prints it. A candidate
/// is NOT a knowledge entry: it is a cheap one-line notice any worker can drop, waiting on
/// the supervisor's quality gate.
struct KBCandidate: Decodable {
    let at: Int64
    let topic: String
    let key: String
    let lesson: String
    /// Family number from `capture --list --json`: candidates that read as one lesson
    /// share it; a singleton has none.
    let group: Int?
}

/// Candidates SHARING a dedup key, as one thing to act on.
///
/// The grouping is not presentation. `gtmux knowledge dismiss --capture <key>` consumes
/// EVERY pending line with that key (the merge the distill discipline promises), so a row
/// per line would offer three buttons that each do the same thing to all three. The row is
/// the key, and it says how many lines it stands for.
struct KBCandidateGroup: Identifiable {
    let key: String
    let topic: String
    let lesson: String
    let at: Int64
    let count: Int
    /// The family this key belongs to (0 = none): rows of one family sit together, and
    /// the family's keys are what one `knowledge add --capture k1,k2,…` takes.
    let family: Int
    var id: String { key }
}

/// groupCandidates folds the spool by key, oldest group first (the oldest is the one
/// rotting), keeping the newest phrasing as the line to show.
func groupCandidates(_ cands: [KBCandidate]) -> [KBCandidateGroup] {
    var order: [String] = []
    var byKey: [String: [KBCandidate]] = [:]
    for c in cands {
        if byKey[c.key] == nil { order.append(c.key) }
        byKey[c.key, default: []].append(c)
    }
    return order.compactMap { key -> KBCandidateGroup? in
        guard let rows = byKey[key], let newest = rows.last else { return nil }
        let oldest = rows.map { $0.at }.min() ?? newest.at
        return KBCandidateGroup(
            key: key, topic: newest.topic, lesson: newest.lesson,
            at: oldest, count: rows.count, family: newest.group ?? 0)
    }
    // Oldest first, but a family stays together (by its earliest member), so the reader
    // sees "these three are one thing" without reading all three.
    .sorted { $0.at < $1.at }
    .familiesTogether()
}

extension Array where Element == KBCandidateGroup {
    func familiesTogether() -> [KBCandidateGroup] {
        var firstAt: [Int: Int64] = [:]
        for g in self where g.family > 0 {
            firstAt[g.family] = Swift.min(firstAt[g.family] ?? g.at, g.at)
        }
        return sorted { a, b in
            let ka = a.family > 0 ? (firstAt[a.family] ?? a.at) : a.at
            let kb = b.family > 0 ? (firstAt[b.family] ?? b.at) : b.at
            if ka != kb { return ka < kb }
            if a.family != b.family { return a.family < b.family }
            return a.at < b.at
        }
    }
}

/// What the board read returns. `exists:false` is ordinary — a fresh HQ has written none.
/// `structured` is additive from newer CLI builds and optional for backward compatibility.
struct BoardDoc: Decodable, Equatable {
    let exists: Bool
    let updatedAt: Int64?
    let text: String?
    let structured: BoardStructured?

    enum CodingKeys: String, CodingKey {
        case exists
        case updatedAt = "updated_at"
        case text
        case structured
    }

    init(exists: Bool, updatedAt: Int64? = nil, text: String? = nil, structured: BoardStructured? = nil) {
        self.exists = exists
        self.updatedAt = updatedAt
        self.text = text
        self.structured = structured
    }
}

/// Executive posture of `notes/board.md` correlated with live fleet telemetry.
struct BoardStructured: Codable, Equatable {
    let version: Int
    let freshness: BoardFreshness
    let fleet: BoardFleetSummary
    let decisions: [BoardDecision]
    let panes: [BoardPaneItem]
    let reaped: [BoardPaneItem]
    let untrackedPanes: [BoardUntrackedPane]
    let handoffs: [BoardHandoffGroup]
    let standing: [BoardStandingItem]
    let extraSections: [BoardExtraSection]

    enum CodingKeys: String, CodingKey {
        case version, freshness, fleet, decisions, panes, reaped, handoffs, standing
        case untrackedPanes = "untracked_panes"
        case extraSections = "extra_sections"
    }

    init(
        version: Int = 1,
        freshness: BoardFreshness,
        fleet: BoardFleetSummary,
        decisions: [BoardDecision] = [],
        panes: [BoardPaneItem] = [],
        reaped: [BoardPaneItem] = [],
        untrackedPanes: [BoardUntrackedPane] = [],
        handoffs: [BoardHandoffGroup] = [],
        standing: [BoardStandingItem] = [],
        extraSections: [BoardExtraSection] = []
    ) {
        self.version = version
        self.freshness = freshness
        self.fleet = fleet
        self.decisions = decisions
        self.panes = panes
        self.reaped = reaped
        self.untrackedPanes = untrackedPanes
        self.handoffs = handoffs
        self.standing = standing
        self.extraSections = extraSections
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        version = try c.decodeIfPresent(Int.self, forKey: .version) ?? 1
        freshness = try c.decodeIfPresent(BoardFreshness.self, forKey: .freshness) ?? BoardFreshness()
        fleet = try c.decodeIfPresent(BoardFleetSummary.self, forKey: .fleet) ?? BoardFleetSummary()
        decisions = try c.decodeIfPresent([BoardDecision].self, forKey: .decisions) ?? []
        panes = try c.decodeIfPresent([BoardPaneItem].self, forKey: .panes) ?? []
        reaped = try c.decodeIfPresent([BoardPaneItem].self, forKey: .reaped) ?? []
        untrackedPanes = try c.decodeIfPresent([BoardUntrackedPane].self, forKey: .untrackedPanes) ?? []
        handoffs = try c.decodeIfPresent([BoardHandoffGroup].self, forKey: .handoffs) ?? []
        standing = try c.decodeIfPresent([BoardStandingItem].self, forKey: .standing) ?? []
        extraSections = try c.decodeIfPresent([BoardExtraSection].self, forKey: .extraSections) ?? []
    }
}

/// Recency and budget health for `notes/board.md`.
struct BoardFreshness: Codable, Equatable {
    let updatedAt: Int64
    let ageSec: Int64
    let stale: Bool
    let bytes: Int
    let lines: Int
    let oversize: Bool

    enum CodingKeys: String, CodingKey {
        case stale, bytes, lines, oversize
        case updatedAt = "updated_at"
        case ageSec = "age_sec"
    }

    init(updatedAt: Int64 = 0, ageSec: Int64 = 0, stale: Bool = false, bytes: Int = 0, lines: Int = 0, oversize: Bool = false) {
        self.updatedAt = updatedAt
        self.ageSec = ageSec
        self.stale = stale
        self.bytes = bytes
        self.lines = lines
        self.oversize = oversize
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        updatedAt = try c.decodeIfPresent(Int64.self, forKey: .updatedAt) ?? 0
        ageSec = try c.decodeIfPresent(Int64.self, forKey: .ageSec) ?? 0
        stale = try c.decodeIfPresent(Bool.self, forKey: .stale) ?? false
        bytes = try c.decodeIfPresent(Int.self, forKey: .bytes) ?? 0
        lines = try c.decodeIfPresent(Int.self, forKey: .lines) ?? 0
        oversize = try c.decodeIfPresent(Bool.self, forKey: .oversize) ?? false
    }
}

/// Executive KPIs across the live fleet and situation board.
struct BoardFleetSummary: Codable, Equatable {
    let totalLive: Int
    let waiting: Int
    let working: Int
    let errored: Int
    let idle: Int
    let shell: Int
    let trackedPanes: Int
    let decisions: Int
    let openProposals: Int
    let activeMatters: Int
    let resourceTier: String
    let resourceSummary: String
    let hqVerdict: String
    let driftUntracked: Int
    let driftGone: Int

    enum CodingKeys: String, CodingKey {
        case waiting, working, errored, idle, shell, decisions
        case totalLive = "total_live"
        case trackedPanes = "tracked_panes"
        case openProposals = "open_proposals"
        case activeMatters = "active_matters"
        case resourceTier = "resource_tier"
        case resourceSummary = "resource_summary"
        case hqVerdict = "hq_verdict"
        case driftUntracked = "drift_untracked"
        case driftGone = "drift_gone"
    }

    init(
        totalLive: Int = 0, waiting: Int = 0, working: Int = 0, errored: Int = 0,
        idle: Int = 0, shell: Int = 0, trackedPanes: Int = 0, decisions: Int = 0,
        openProposals: Int = 0, activeMatters: Int = 0, resourceTier: String = "",
        resourceSummary: String = "", hqVerdict: String = "", driftUntracked: Int = 0,
        driftGone: Int = 0
    ) {
        self.totalLive = totalLive
        self.waiting = waiting
        self.working = working
        self.errored = errored
        self.idle = idle
        self.shell = shell
        self.trackedPanes = trackedPanes
        self.decisions = decisions
        self.openProposals = openProposals
        self.activeMatters = activeMatters
        self.resourceTier = resourceTier
        self.resourceSummary = resourceSummary
        self.hqVerdict = hqVerdict
        self.driftUntracked = driftUntracked
        self.driftGone = driftGone
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        totalLive = try c.decodeIfPresent(Int.self, forKey: .totalLive) ?? 0
        waiting = try c.decodeIfPresent(Int.self, forKey: .waiting) ?? 0
        working = try c.decodeIfPresent(Int.self, forKey: .working) ?? 0
        errored = try c.decodeIfPresent(Int.self, forKey: .errored) ?? 0
        idle = try c.decodeIfPresent(Int.self, forKey: .idle) ?? 0
        shell = try c.decodeIfPresent(Int.self, forKey: .shell) ?? 0
        trackedPanes = try c.decodeIfPresent(Int.self, forKey: .trackedPanes) ?? 0
        decisions = try c.decodeIfPresent(Int.self, forKey: .decisions) ?? 0
        openProposals = try c.decodeIfPresent(Int.self, forKey: .openProposals) ?? 0
        activeMatters = try c.decodeIfPresent(Int.self, forKey: .activeMatters) ?? 0
        resourceTier = try c.decodeIfPresent(String.self, forKey: .resourceTier) ?? ""
        resourceSummary = try c.decodeIfPresent(String.self, forKey: .resourceSummary) ?? ""
        hqVerdict = try c.decodeIfPresent(String.self, forKey: .hqVerdict) ?? ""
        driftUntracked = try c.decodeIfPresent(Int.self, forKey: .driftUntracked) ?? 0
        driftGone = try c.decodeIfPresent(Int.self, forKey: .driftGone) ?? 0
    }
}

/// One numbered pending decision extracted from the board's attention section.
struct BoardDecision: Codable, Equatable, Identifiable {
    let id: String
    let number: Int
    let group: String
    let headline: String
    let detail: String
    let hasSuggestion: Bool
    let matterId: String

    enum CodingKeys: String, CodingKey {
        case id, number, group, headline, detail
        case hasSuggestion = "has_suggestion"
        case matterId = "matter_id"
    }

    init(
        id: String, number: Int, group: String = "", headline: String,
        detail: String = "", hasSuggestion: Bool = false, matterId: String = ""
    ) {
        self.id = id
        self.number = number
        self.group = group
        self.headline = headline
        self.detail = detail
        self.hasSuggestion = hasSuggestion
        self.matterId = matterId
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        number = try c.decodeIfPresent(Int.self, forKey: .number) ?? 0
        group = try c.decodeIfPresent(String.self, forKey: .group) ?? ""
        headline = try c.decodeIfPresent(String.self, forKey: .headline) ?? ""
        detail = try c.decodeIfPresent(String.self, forKey: .detail) ?? ""
        hasSuggestion = try c.decodeIfPresent(Bool.self, forKey: .hasSuggestion) ?? false
        matterId = try c.decodeIfPresent(String.self, forKey: .matterId) ?? ""
    }
}

/// One board pane row correlated with live tmux and agent telemetry.
struct BoardPaneItem: Codable, Equatable, Identifiable {
    let id: String
    let paneId: String
    let paneIds: [String]
    let loc: String
    let doing: String
    let dispatchedBy: String
    let priority: String
    let state: String
    let headline: String
    let yourCall: String
    let lesson: String
    let livePresent: Bool
    let liveStatus: String
    let liveAgent: String
    let liveRole: String
    let liveSinceSec: Int64
    let liveError: String
    let category: String
    let isReaped: Bool

    enum CodingKeys: String, CodingKey {
        case id, loc, doing, priority, state, headline, lesson, category
        case paneId = "pane_id"
        case paneIds = "pane_ids"
        case dispatchedBy = "dispatched_by"
        case yourCall = "your_call"
        case livePresent = "live_present"
        case liveStatus = "live_status"
        case liveAgent = "live_agent"
        case liveRole = "live_role"
        case liveSinceSec = "live_since_sec"
        case liveError = "live_error"
        case isReaped = "is_reaped"
    }

    init(
        id: String, paneId: String = "", paneIds: [String] = [], loc: String = "",
        doing: String = "", dispatchedBy: String = "", priority: String = "",
        state: String = "", headline: String = "", yourCall: String = "", lesson: String = "",
        livePresent: Bool = false, liveStatus: String = "", liveAgent: String = "",
        liveRole: String = "", liveSinceSec: Int64 = 0, liveError: String = "",
        category: String = "idle", isReaped: Bool = false
    ) {
        self.id = id
        self.paneId = paneId
        self.paneIds = paneIds
        self.loc = loc
        self.doing = doing
        self.dispatchedBy = dispatchedBy
        self.priority = priority
        self.state = state
        self.headline = headline
        self.yourCall = yourCall
        self.lesson = lesson
        self.livePresent = livePresent
        self.liveStatus = liveStatus
        self.liveAgent = liveAgent
        self.liveRole = liveRole
        self.liveSinceSec = liveSinceSec
        self.liveError = liveError
        self.category = category
        self.isReaped = isReaped
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        paneId = try c.decodeIfPresent(String.self, forKey: .paneId) ?? ""
        paneIds = try c.decodeIfPresent([String].self, forKey: .paneIds) ?? []
        loc = try c.decodeIfPresent(String.self, forKey: .loc) ?? ""
        doing = try c.decodeIfPresent(String.self, forKey: .doing) ?? ""
        dispatchedBy = try c.decodeIfPresent(String.self, forKey: .dispatchedBy) ?? ""
        priority = try c.decodeIfPresent(String.self, forKey: .priority) ?? ""
        state = try c.decodeIfPresent(String.self, forKey: .state) ?? ""
        headline = try c.decodeIfPresent(String.self, forKey: .headline) ?? ""
        yourCall = try c.decodeIfPresent(String.self, forKey: .yourCall) ?? ""
        lesson = try c.decodeIfPresent(String.self, forKey: .lesson) ?? ""
        livePresent = try c.decodeIfPresent(Bool.self, forKey: .livePresent) ?? false
        liveStatus = try c.decodeIfPresent(String.self, forKey: .liveStatus) ?? ""
        liveAgent = try c.decodeIfPresent(String.self, forKey: .liveAgent) ?? ""
        liveRole = try c.decodeIfPresent(String.self, forKey: .liveRole) ?? ""
        liveSinceSec = try c.decodeIfPresent(Int64.self, forKey: .liveSinceSec) ?? 0
        liveError = try c.decodeIfPresent(String.self, forKey: .liveError) ?? ""
        category = try c.decodeIfPresent(String.self, forKey: .category) ?? "idle"
        isReaped = try c.decodeIfPresent(Bool.self, forKey: .isReaped) ?? false
    }
}

/// A live tmux pane not yet listed on `notes/board.md`.
struct BoardUntrackedPane: Codable, Equatable, Identifiable {
    let paneId: String
    let loc: String
    let agent: String
    let status: String
    let role: String
    let task: String
    let sinceSec: Int64

    var id: String { paneId }

    enum CodingKeys: String, CodingKey {
        case loc, agent, status, role, task
        case paneId = "pane_id"
        case sinceSec = "since_sec"
    }

    init(
        paneId: String, loc: String = "", agent: String = "", status: String = "",
        role: String = "", task: String = "", sinceSec: Int64 = 0
    ) {
        self.paneId = paneId
        self.loc = loc
        self.agent = agent
        self.status = status
        self.role = role
        self.task = task
        self.sinceSec = sinceSec
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        paneId = try c.decode(String.self, forKey: .paneId)
        loc = try c.decodeIfPresent(String.self, forKey: .loc) ?? ""
        agent = try c.decodeIfPresent(String.self, forKey: .agent) ?? ""
        status = try c.decodeIfPresent(String.self, forKey: .status) ?? ""
        role = try c.decodeIfPresent(String.self, forKey: .role) ?? ""
        task = try c.decodeIfPresent(String.self, forKey: .task) ?? ""
        sinceSec = try c.decodeIfPresent(Int64.self, forKey: .sinceSec) ?? 0
    }
}

/// One dated group under the handoff log section.
struct BoardHandoffGroup: Codable, Equatable, Identifiable {
    let id: String
    let date: String
    let title: String
    let entries: [BoardHandoffEntry]
    let body: String

    init(id: String, date: String = "", title: String, entries: [BoardHandoffEntry] = [], body: String = "") {
        self.id = id
        self.date = date
        self.title = title
        self.entries = entries
        self.body = body
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        date = try c.decodeIfPresent(String.self, forKey: .date) ?? ""
        title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
        entries = try c.decodeIfPresent([BoardHandoffEntry].self, forKey: .entries) ?? []
        body = try c.decodeIfPresent(String.self, forKey: .body) ?? ""
    }
}

/// One timestamped milestone entry inside a handoff group.
struct BoardHandoffEntry: Codable, Equatable, Identifiable {
    let id: String
    let time: String
    let headline: String
    let body: String
    let panes: [String]

    init(id: String, time: String = "", headline: String, body: String = "", panes: [String] = []) {
        self.id = id
        self.time = time
        self.headline = headline
        self.body = body
        self.panes = panes
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        time = try c.decodeIfPresent(String.self, forKey: .time) ?? ""
        headline = try c.decodeIfPresent(String.self, forKey: .headline) ?? ""
        body = try c.decodeIfPresent(String.self, forKey: .body) ?? ""
        panes = try c.decodeIfPresent([String].self, forKey: .panes) ?? []
    }
}

/// One durable policy item under standing context.
struct BoardStandingItem: Codable, Equatable, Identifiable {
    let id: String
    let label: String
    let body: String

    init(id: String, label: String, body: String) {
        self.id = id
        self.label = label
        self.body = body
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        label = try c.decodeIfPresent(String.self, forKey: .label) ?? ""
        body = try c.decodeIfPresent(String.self, forKey: .body) ?? ""
    }
}

/// A custom board section outside the standard structure.
struct BoardExtraSection: Codable, Equatable, Identifiable {
    let id: String
    let level: Int
    let title: String
    let body: String

    init(id: String, level: Int = 2, title: String, body: String) {
        self.id = id
        self.level = level
        self.title = title
        self.body = body
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        level = try c.decodeIfPresent(Int.self, forKey: .level) ?? 2
        title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
        body = try c.decodeIfPresent(String.self, forKey: .body) ?? ""
    }
}
