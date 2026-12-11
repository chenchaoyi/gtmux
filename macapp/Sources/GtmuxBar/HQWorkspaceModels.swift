import Foundation

struct HQConversation: Codable, Hashable, Identifiable {
    var agent: String
    var homeId: String?
    var sessionId: String
    var name: String
    var pane: String?
    var loc: String?
    var id: String { [agent, homeId ?? "", sessionId].joined(separator: "/") }
}

struct HQParticipant: Codable, Identifiable, Hashable {
    var id: String
    var conversation: HQConversation
    var role: String
    var from: Int64
    var until: Int64?
    var removedAt: Int64?
    var active: Bool { removedAt == nil || removedAt == 0 }
}

struct HQHumanInput: Codable {
    var id: String
    var kind: String
    var prompt: String
    var why: String
    var impact: String
    var choices: [String]?
    var answerId: String?
    var at: Int64
}

struct HQGoalHold: Codable {
    var kind: String
    var sourceRef: String?
    var condition: String?
    var nextCheck: Int64?
    var since: Int64?
    var extensions: Int?
}

struct HQResponsibility: Codable {
    var hold: HQGoalHold?
}

struct HQMatter: Codable, Identifiable {
    var userInput: HQHumanInput? = nil
    var responsibility: HQResponsibility? = nil
    var id: String
    var title: String
    var state: String
    var assessment: String?
    var createdAt: Int64
    var updatedAt: Int64
    var revision: UInt64
    var participants: [HQParticipant]
    var parent: String?
    var mergedInto: String?
    var origin: HQMatterOrigin?
    var activeParticipants: [HQParticipant] { participants.filter(\.active) }
    var isHeld: Bool { state == "open" && responsibility?.hold != nil }
    func stateLabel(_ l: L10n) -> String {
        switch state {
        case "needs-input":
            if userInput?.answerId != nil { return l.tr("Reply saved · HQ following up", "答复已保存 · HQ 跟进中") }
            return userInput == nil ? l.tr("HQ needs to clarify", "待 HQ 明确问题") : l.tr("Your reply needed", "请你答复")
        case "completed": return l.tr("Completed", "已完成")
        case "closed": return l.tr("Closed", "已结束")
        case "open":
            if let kind = responsibility?.hold?.kind {
                switch kind {
                case "paused": return l.tr("Paused", "已暂缓")
                case "refused": return l.tr("On hold", "已暂停")
                default: return l.tr("Waiting externally", "等待外部")
                }
            }
            return l.tr("Following", "跟进中")
        default: return l.tr("Status unavailable", "状态未知")
        }
    }
}

struct HQMatterOrigin: Codable {
    var kind: String
    var ref: String
    func label(_ l: L10n) -> String {
        switch kind {
        case "board": return l.tr("From the situation board", "来源：态势板")
        case "task": return l.tr("From the task ledger", "来源：任务台账")
        case "conversation": return l.tr("From an existing conversation", "来源：已有对话")
        default: return l.tr("Source", "来源")
        }
    }
}

struct HQCandidate: Decodable, Identifiable {
    var agent: String
    var homeId: String?
    var sessionId: String
    var name: String
    var pane: String?
    var loc: String?
    var status: String
    var since: Int64
    var supervisor: Bool?
    var icon: String?
    var conversation: HQConversation {
        HQConversation(agent: agent, homeId: homeId, sessionId: sessionId, name: name, pane: pane, loc: loc)
    }
    var id: String { conversation.id }
}

struct HQWorkspaceSnapshot: Decodable {
    var sourcesIncluded: Bool? = nil
    var overview: HQOverviewSnapshot? = nil
    var schema: Int
    var revision: UInt64
    var sourceRevision: String?
    var activityRevision: Int64?
    var matters: [HQMatter]
    var conversations: [HQCandidate]
    var references: [HQCandidate]?
    var selectableConversations: [HQCandidate] { conversations + (references ?? []) }
    var supervisor: HQCandidate?
}

struct HQChatStep: Decodable {
    var kind: String
    var title: String
    var detail: String?
}
struct HQChatSegment: Decodable {
    var text: String?
    var steps: [HQChatStep]?
}
struct HQChatSender: Decodable {
    var kind: String
    var label: String
    var agent: String?
    var pane: String?
}
struct HQChatBreak: Decodable {
    var kind: String
    var at: Int64?
}
struct HQChatTurn: Decodable {
    var prompt: String
    var response: String
    var agent: String?
    var time: String?
    var segments: [HQChatSegment]?
    var from: HQChatSender?
    var sessionBreak: HQChatBreak?
    var signal: Bool?

    var isSystemWake: Bool {
        if from?.kind == "system" { return true }
        if from != nil { return false }
        return isSystemWakePrompt(prompt)
    }
}

struct HQGoalStatus: Decodable {
    var followupId: String
    var state: String
    var reason: String
    var observationId: String?
    var nextCheck: Int64?
}

struct HQMatterBriefing: Decodable {
    var health: String
    var stale: Bool?
    var lastActivityAt: Int64?
    var idleSeconds: Int64?
    var activeSessionCount: Int
    var workingSessionCount: Int
    var waitingSessionCount: Int
    var liveSessionsKnown: Bool
    var humanActionNeeded: Bool
    var summary: String?
    var summaryKind: String?
    var summaryAt: Int64?
    var nextStep: String?
}

struct HQMatterProjection: Decodable {
    var assessment: HQOverviewPreview?
    var latestReceipt: HQOverviewPreview?
    var nextResponsibility: HQGoalStatus
    var briefing: HQMatterBriefing?
}

struct HQWorkspaceMessage: Decodable, Identifiable {
    var id: String
    var matterId: String?
    var speaker: String
    var kind: String
    var body: String
    var at: Int64
    var seq: UInt64
    var replyTo: String?
    var delivery: String?
    var reason: String?
    var reply: HQChatTurn?
    var evidence: String?
    var target: HQConversation?
    var decisionStatus: String? = nil
    var resolvedBy: String? = nil
    var resolvedAt: Int64? = nil
}

struct HQWorkspaceChange: Decodable, Identifiable {
    var seq: UInt64
    var at: Int64
    var kind: String
    var matter: String?
    var target: String?
    var detail: String?
    var id: UInt64 { seq }
}

struct HQWorkspaceEvent: Decodable, Identifiable {
    var ts: Int64
    var seq: UInt64?
    var event: String
    var summary: String?
    var pane: String?
    var agentSession: String?
    var outcome: String?
    var id: String { "\(seq ?? 0)/\(ts)/\(event)" }
}

struct HQWorkspaceDetail: Decodable {
    var matterTitles: [String: String]?
    var schema: Int
    var matter: HQMatter?
    var messages: [HQWorkspaceMessage]
    var turns: [HQChatTurn]
    var earlierAvailable: Bool
    var messageEarlierAvailable: Bool?
    var transcriptEarlierAvailable: Bool?
    var earlierBefore: UInt64?
    var changes: [HQWorkspaceChange]
    var events: [HQWorkspaceEvent]
    var warnings: [String]
    var projection: HQMatterProjection? = nil
}

struct HQProposal: Codable, Identifiable, Equatable, Sendable {
    var id: String
    var category: String
    var project: String? = nil
    var matterId: String? = nil
    var summary: String
    var whyNow: String
    var evidenceRefs: [String]? = nil
    var proposedAction: String
    var autonomyLevel: String
    var reversibility: String
    var harmTier: String? = nil
    var status: String
    var createdAt: Int64
    var expiresAt: Int64? = nil
    var decidedAt: Int64? = nil
    var decisionReason: String? = nil
    var deferUntil: Int64? = nil
    var adviceId: String? = nil

    /// Standing auto-allow ("always") is restricted to reversible L1/L2 proposals.
    var allowsStandingAuto: Bool {
        reversibility == "reversible" && (autonomyLevel == "L1" || autonomyLevel == "L2")
    }

    /// True when the proposal carries explicit high preventable harm.
    var isHighHarm: Bool {
        harmTier?.lowercased() == "high"
    }

    func categoryLabel(_ l: L10n) -> String {
        switch category {
        case "neglect": return l.tr("Neglect", "久未推进")
        case "momentum": return l.tr("Momentum", "趁势推进")
        case "hygiene": return l.tr("Hygiene", "环境整理")
        case "autonomy_upgrade": return l.tr("Autonomy", "自治升级")
        default: return category
        }
    }

    var categorySymbol: String {
        switch category {
        case "neglect": return "clock.badge.exclamationmark"
        case "momentum": return "bolt"
        case "hygiene": return "sparkles"
        case "autonomy_upgrade": return "slider.horizontal.3"
        default: return "lightbulb"
        }
    }
}

/// 30-day calibration advice summary matching Go `advice.Tally`.
struct HQCalibrationTally: Codable, Equatable, Sendable {
    var sinceSec: Int64 = 0
    var given: Int = 0
    var taken: Int = 0
    var declined: Int = 0
    var moot: Int = 0
    var open: Int = 0
    var omissions: Int = 0

    init(
        sinceSec: Int64 = 0,
        given: Int = 0,
        taken: Int = 0,
        declined: Int = 0,
        moot: Int = 0,
        open: Int = 0,
        omissions: Int = 0
    ) {
        self.sinceSec = sinceSec
        self.given = given
        self.taken = taken
        self.declined = declined
        self.moot = moot
        self.open = open
        self.omissions = omissions
    }

    private enum CodingKeys: String, CodingKey {
        case sinceSec, given, taken, declined, moot, open, omissions
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        sinceSec = try c.decodeIfPresent(Int64.self, forKey: .sinceSec) ?? 0
        given = try c.decodeIfPresent(Int.self, forKey: .given) ?? 0
        taken = try c.decodeIfPresent(Int.self, forKey: .taken) ?? 0
        declined = try c.decodeIfPresent(Int.self, forKey: .declined) ?? 0
        moot = try c.decodeIfPresent(Int.self, forKey: .moot) ?? 0
        open = try c.decodeIfPresent(Int.self, forKey: .open) ?? 0
        omissions = try c.decodeIfPresent(Int.self, forKey: .omissions) ?? 0
    }
}

/// Per-category calibration stats and user override state matching Go `advice.AboutStats`.
struct HQCalibrationCategory: Codable, Identifiable, Equatable, Sendable {
    var about: String
    var given: Int = 0
    var taken: Int = 0
    var declined: Int = 0
    var moot: Int = 0
    var open: Int = 0
    var omissions: Int = 0
    var highHarmOmissions: Int = 0
    var harmPrevented: Int = 0
    var harmMissed: Int = 0
    var harmWeightedRate: Double = 0
    var takenRate: Double = 0
    var hasRate: Bool = false
    var shouldThrottle: Bool = false
    var eligibleForL3: Bool = false
    var throttleRecovered: Bool = false
    var holdState: String? = nil
    var holdReason: String? = nil
    var userOverride: String? = nil
    var userOverrideReason: String? = nil
    var effectiveMode: String = "normal"

    var id: String { about }

    /// Normalized 3-way picker value (`auto` | `normal` | `quiet`).
    var selectedOverrideMode: String {
        switch userOverride?.lowercased() {
        case "quiet": return "quiet"
        case "normal": return "normal"
        default: return "auto"
        }
    }

    func categoryLabel(_ l: L10n) -> String {
        switch about {
        case "neglect": return l.tr("Neglect", "久未推进")
        case "momentum": return l.tr("Momentum", "趁势推进")
        case "hygiene": return l.tr("Hygiene", "环境整理")
        case "autonomy_upgrade": return l.tr("Autonomy", "自治升级")
        case "general": return l.tr("General", "常规")
        default: return about
        }
    }

    var categorySymbol: String {
        switch about {
        case "neglect": return "clock.badge.exclamationmark"
        case "momentum": return "bolt"
        case "hygiene": return "sparkles"
        case "autonomy_upgrade": return "slider.horizontal.3"
        default: return "tag"
        }
    }

    func effectiveModeLabel(_ l: L10n) -> String {
        switch effectiveMode {
        case "quiet": return l.tr("Quiet", "已静音")
        case "throttled": return l.tr("Throttled", "自动降频")
        case "l3_ready": return l.tr("L3 Ready", "可升档")
        default: return l.tr("Active", "正常提醒")
        }
    }

    init(
        about: String,
        given: Int = 0,
        taken: Int = 0,
        declined: Int = 0,
        moot: Int = 0,
        open: Int = 0,
        omissions: Int = 0,
        highHarmOmissions: Int = 0,
        harmPrevented: Int = 0,
        harmMissed: Int = 0,
        harmWeightedRate: Double = 0,
        takenRate: Double = 0,
        hasRate: Bool = false,
        shouldThrottle: Bool = false,
        eligibleForL3: Bool = false,
        throttleRecovered: Bool = false,
        holdState: String? = nil,
        holdReason: String? = nil,
        userOverride: String? = nil,
        userOverrideReason: String? = nil,
        effectiveMode: String = "normal"
    ) {
        self.about = about
        self.given = given
        self.taken = taken
        self.declined = declined
        self.moot = moot
        self.open = open
        self.omissions = omissions
        self.highHarmOmissions = highHarmOmissions
        self.harmPrevented = harmPrevented
        self.harmMissed = harmMissed
        self.harmWeightedRate = harmWeightedRate
        self.takenRate = takenRate
        self.hasRate = hasRate
        self.shouldThrottle = shouldThrottle
        self.eligibleForL3 = eligibleForL3
        self.throttleRecovered = throttleRecovered
        self.holdState = holdState
        self.holdReason = holdReason
        self.userOverride = userOverride
        self.userOverrideReason = userOverrideReason
        self.effectiveMode = effectiveMode
    }

    private enum CodingKeys: String, CodingKey {
        case about, given, taken, declined, moot, open, omissions
        case highHarmOmissions, harmPrevented, harmMissed, harmWeightedRate
        case takenRate, hasRate, shouldThrottle, eligibleForL3, throttleRecovered
        case holdState, holdReason, userOverride, userOverrideReason, effectiveMode
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        about = try c.decode(String.self, forKey: .about)
        given = try c.decodeIfPresent(Int.self, forKey: .given) ?? 0
        taken = try c.decodeIfPresent(Int.self, forKey: .taken) ?? 0
        declined = try c.decodeIfPresent(Int.self, forKey: .declined) ?? 0
        moot = try c.decodeIfPresent(Int.self, forKey: .moot) ?? 0
        open = try c.decodeIfPresent(Int.self, forKey: .open) ?? 0
        omissions = try c.decodeIfPresent(Int.self, forKey: .omissions) ?? 0
        highHarmOmissions = try c.decodeIfPresent(Int.self, forKey: .highHarmOmissions) ?? 0
        harmPrevented = try c.decodeIfPresent(Int.self, forKey: .harmPrevented) ?? 0
        harmMissed = try c.decodeIfPresent(Int.self, forKey: .harmMissed) ?? 0
        harmWeightedRate = try c.decodeIfPresent(Double.self, forKey: .harmWeightedRate) ?? 0
        takenRate = try c.decodeIfPresent(Double.self, forKey: .takenRate) ?? 0
        hasRate = try c.decodeIfPresent(Bool.self, forKey: .hasRate) ?? false
        shouldThrottle = try c.decodeIfPresent(Bool.self, forKey: .shouldThrottle) ?? false
        eligibleForL3 = try c.decodeIfPresent(Bool.self, forKey: .eligibleForL3) ?? false
        throttleRecovered = try c.decodeIfPresent(Bool.self, forKey: .throttleRecovered) ?? false
        holdState = try c.decodeIfPresent(String.self, forKey: .holdState)
        holdReason = try c.decodeIfPresent(String.self, forKey: .holdReason)
        userOverride = try c.decodeIfPresent(String.self, forKey: .userOverride)
        userOverrideReason = try c.decodeIfPresent(String.self, forKey: .userOverrideReason)
        effectiveMode = try c.decodeIfPresent(String.self, forKey: .effectiveMode) ?? "normal"
    }
}

/// Recent declined, omission, or annotated advice item matching Go `advice.Advice`.
struct HQCalibrationFeedbackItem: Codable, Identifiable, Equatable, Sendable {
    var id: String
    var at: Int64
    var what: String
    var why: String? = nil
    var about: String? = nil
    var harmTier: String? = nil
    var outcome: String? = nil
    var words: String? = nil
    var markedAt: Int64? = nil
}

/// Unified HQ calibration snapshot returned by `gtmux hq calibration status --json`.
struct HQCalibrationSnapshot: Codable, Equatable, Sendable {
    var windowDays: Int = 30
    var tally: HQCalibrationTally = HQCalibrationTally()
    var categories: [HQCalibrationCategory] = []
    var recentFeedback: [HQCalibrationFeedbackItem] = []
    var expiredStale: Int = 0

    init(
        windowDays: Int = 30,
        tally: HQCalibrationTally = HQCalibrationTally(),
        categories: [HQCalibrationCategory] = [],
        recentFeedback: [HQCalibrationFeedbackItem] = [],
        expiredStale: Int = 0
    ) {
        self.windowDays = windowDays
        self.tally = tally
        self.categories = categories
        self.recentFeedback = recentFeedback
        self.expiredStale = expiredStale
    }

    private enum CodingKeys: String, CodingKey {
        case windowDays
        case tally
        case categories
        case recentFeedback
        case expiredStale
    }

    private enum SnakeCodingKeys: String, CodingKey {
        case windowDays = "window_days"
        case recentFeedback = "recent_feedback"
        case expiredStale = "expired_stale"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        let s = try decoder.container(keyedBy: SnakeCodingKeys.self)
        windowDays = try c.decodeIfPresent(Int.self, forKey: .windowDays)
            ?? s.decodeIfPresent(Int.self, forKey: .windowDays)
            ?? 30
        tally = try c.decodeIfPresent(HQCalibrationTally.self, forKey: .tally) ?? HQCalibrationTally()
        categories = try c.decodeIfPresent([HQCalibrationCategory].self, forKey: .categories) ?? []
        recentFeedback = try c.decodeIfPresent([HQCalibrationFeedbackItem].self, forKey: .recentFeedback)
            ?? s.decodeIfPresent([HQCalibrationFeedbackItem].self, forKey: .recentFeedback)
            ?? []
        expiredStale = try c.decodeIfPresent(Int.self, forKey: .expiredStale)
            ?? s.decodeIfPresent(Int.self, forKey: .expiredStale)
            ?? 0
    }
}

/// JSON wrapper returned by `gtmux hq calibration omission --json`.
struct HQCalibrationOmissionResponse: Decodable, Equatable, Sendable {
    var id: String
    var snapshot: HQCalibrationSnapshot
}

struct HQWorkspaceAction: Encodable {
    var op: String
    var id: String?
    var matter: String?
    var into: String?
    var title: String?
    var body: String?
    var state: String?
    var kind: String?
    var replyTo: String?
    var revision: UInt64?
    var association: HQParticipant?
    var associationId: String?
    var associations: [String]?
    var from: Int64?
    var until: Int64?
    var acknowledgeUncertain: Bool?
}

enum HQWorkspaceSelection: Hashable {
    case matter(String)
    case overview, conversation, activity, newTask
    case resource(HQResourcePage)
    var resourcePage: HQResourcePage? {
        if case .resource(let page) = self { return page }
        return nil
    }
    var showsComposer: Bool {
        switch self {
        case .matter, .conversation, .newTask: return true
        case .overview, .activity, .resource: return false
        }
    }
    var scope: String? {
        switch self {
        case .matter(let id): return id
        case .conversation: return "global"
        case .activity: return "activity"
        case .overview, .newTask, .resource: return nil
        }
    }
}
