import Foundation

/// Aggregated deterministic payload returned by `gtmux insights --json`.
struct HQInsightsReport: Codable, Equatable, Sendable {
    let generatedAt: Int64
    let days: Int
    let filterAgent: String
    let filterProject: String
    let availableAgents: [String]
    let availableProjects: [String]
    let index: HQInsightsIndexMeta
    let summary: HQInsightsSummary
    let heatmap: HQInsightsHeatmap
    let agents: [HQInsightsAgentShare]
    let projects: [HQInsightsProjectShare]
    let promptBuckets: [HQInsightsPromptBucket]
    let promptFinding: String
    let skills: [HQInsightsSkillStat]
    let dormantSkills: [HQInsightsDormantSkill]
    let installedSkillsCount: Int
    let tools: [HQInsightsToolStat]
    let frictionSessions: [HQInsightsFrictionSession]
    var latestReview: InsightsReviewReport?

    enum CodingKeys: String, CodingKey {
        case generatedAt = "generated_at"
        case days
        case filterAgent = "filter_agent"
        case filterProject = "filter_project"
        case availableAgents = "available_agents"
        case availableProjects = "available_projects"
        case index
        case summary
        case heatmap
        case agents
        case projects
        case promptBuckets = "prompt_buckets"
        case promptFinding = "prompt_finding"
        case skills
        case dormantSkills = "dormant_skills"
        case installedSkillsCount = "installed_skills_count"
        case tools
        case frictionSessions = "friction_sessions"
        case latestReview = "latest_review"
    }

    init(
        generatedAt: Int64 = 0,
        days: Int = 30,
        filterAgent: String = "",
        filterProject: String = "",
        availableAgents: [String] = [],
        availableProjects: [String] = [],
        index: HQInsightsIndexMeta = HQInsightsIndexMeta(),
        summary: HQInsightsSummary = HQInsightsSummary(),
        heatmap: HQInsightsHeatmap = HQInsightsHeatmap(),
        agents: [HQInsightsAgentShare] = [],
        projects: [HQInsightsProjectShare] = [],
        promptBuckets: [HQInsightsPromptBucket] = [],
        promptFinding: String = "",
        skills: [HQInsightsSkillStat] = [],
        dormantSkills: [HQInsightsDormantSkill] = [],
        installedSkillsCount: Int = 0,
        tools: [HQInsightsToolStat] = [],
        frictionSessions: [HQInsightsFrictionSession] = [],
        latestReview: InsightsReviewReport? = nil
    ) {
        self.generatedAt = generatedAt
        self.days = days
        self.filterAgent = filterAgent
        self.filterProject = filterProject
        self.availableAgents = availableAgents
        self.availableProjects = availableProjects
        self.index = index
        self.summary = summary
        self.heatmap = heatmap
        self.agents = agents
        self.projects = projects
        self.promptBuckets = promptBuckets
        self.promptFinding = promptFinding
        self.skills = skills
        self.dormantSkills = dormantSkills
        self.installedSkillsCount = installedSkillsCount
        self.tools = tools
        self.frictionSessions = frictionSessions
        self.latestReview = latestReview
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        generatedAt = try c.decodeIfPresent(Int64.self, forKey: .generatedAt) ?? 0
        days = try c.decodeIfPresent(Int.self, forKey: .days) ?? 30
        filterAgent = try c.decodeIfPresent(String.self, forKey: .filterAgent) ?? ""
        filterProject = try c.decodeIfPresent(String.self, forKey: .filterProject) ?? ""
        availableAgents = try c.decodeIfPresent([String].self, forKey: .availableAgents) ?? []
        availableProjects = try c.decodeIfPresent([String].self, forKey: .availableProjects) ?? []
        index = try c.decodeIfPresent(HQInsightsIndexMeta.self, forKey: .index) ?? HQInsightsIndexMeta()
        summary = try c.decodeIfPresent(HQInsightsSummary.self, forKey: .summary) ?? HQInsightsSummary()
        heatmap = try c.decodeIfPresent(HQInsightsHeatmap.self, forKey: .heatmap) ?? HQInsightsHeatmap()
        agents = try c.decodeIfPresent([HQInsightsAgentShare].self, forKey: .agents) ?? []
        projects = try c.decodeIfPresent([HQInsightsProjectShare].self, forKey: .projects) ?? []
        promptBuckets = try c.decodeIfPresent([HQInsightsPromptBucket].self, forKey: .promptBuckets) ?? []
        promptFinding = try c.decodeIfPresent(String.self, forKey: .promptFinding) ?? ""
        skills = try c.decodeIfPresent([HQInsightsSkillStat].self, forKey: .skills) ?? []
        dormantSkills = try c.decodeIfPresent([HQInsightsDormantSkill].self, forKey: .dormantSkills) ?? []
        installedSkillsCount = try c.decodeIfPresent(Int.self, forKey: .installedSkillsCount) ?? 0
        tools = try c.decodeIfPresent([HQInsightsToolStat].self, forKey: .tools) ?? []
        frictionSessions = try c.decodeIfPresent([HQInsightsFrictionSession].self, forKey: .frictionSessions) ?? []
        latestReview = try c.decodeIfPresent(InsightsReviewReport.self, forKey: .latestReview)
    }
}

/// Local incremental index freshness metadata.
struct HQInsightsIndexMeta: Codable, Equatable, Sendable {
    let lastSyncAt: Int64
    let trackedFiles: Int
    let indexBytes: Int64

    enum CodingKeys: String, CodingKey {
        case lastSyncAt = "last_sync_at"
        case trackedFiles = "tracked_files"
        case indexBytes = "index_bytes"
    }

    init(lastSyncAt: Int64 = 0, trackedFiles: Int = 0, indexBytes: Int64 = 0) {
        self.lastSyncAt = lastSyncAt
        self.trackedFiles = trackedFiles
        self.indexBytes = indexBytes
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        lastSyncAt = try c.decodeIfPresent(Int64.self, forKey: .lastSyncAt) ?? 0
        trackedFiles = try c.decodeIfPresent(Int.self, forKey: .trackedFiles) ?? 0
        indexBytes = try c.decodeIfPresent(Int64.self, forKey: .indexBytes) ?? 0
    }
}

/// Top KPI strip metrics.
struct HQInsightsSummary: Codable, Equatable, Sendable {
    let sessions: Int
    let prompts: Int
    let turns: Int
    let avgTurns: Double
    let inputTokens: Int64
    let cachedTokens: Int64
    let outputTokens: Int64
    let totalTokens: Int64
    let cacheHitRate: Double
    let correctionCount: Int
    let correctionRate: Double
    let highFrictionCount: Int
    let highFrictionRate: Double

    enum CodingKeys: String, CodingKey {
        case sessions
        case prompts
        case turns
        case avgTurns = "avg_turns"
        case inputTokens = "input_tokens"
        case cachedTokens = "cached_tokens"
        case outputTokens = "output_tokens"
        case totalTokens = "total_tokens"
        case cacheHitRate = "cache_hit_rate"
        case correctionCount = "correction_count"
        case correctionRate = "correction_rate"
        case highFrictionCount = "high_friction_count"
        case highFrictionRate = "high_friction_rate"
    }

    init(
        sessions: Int = 0,
        prompts: Int = 0,
        turns: Int = 0,
        avgTurns: Double = 0,
        inputTokens: Int64 = 0,
        cachedTokens: Int64 = 0,
        outputTokens: Int64 = 0,
        totalTokens: Int64 = 0,
        cacheHitRate: Double = 0,
        correctionCount: Int = 0,
        correctionRate: Double = 0,
        highFrictionCount: Int = 0,
        highFrictionRate: Double = 0
    ) {
        self.sessions = sessions
        self.prompts = prompts
        self.turns = turns
        self.avgTurns = avgTurns
        self.inputTokens = inputTokens
        self.cachedTokens = cachedTokens
        self.outputTokens = outputTokens
        self.totalTokens = totalTokens
        self.cacheHitRate = cacheHitRate
        self.correctionCount = correctionCount
        self.correctionRate = correctionRate
        self.highFrictionCount = highFrictionCount
        self.highFrictionRate = highFrictionRate
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        sessions = try c.decodeIfPresent(Int.self, forKey: .sessions) ?? 0
        prompts = try c.decodeIfPresent(Int.self, forKey: .prompts) ?? 0
        turns = try c.decodeIfPresent(Int.self, forKey: .turns) ?? 0
        avgTurns = try c.decodeIfPresent(Double.self, forKey: .avgTurns) ?? 0
        inputTokens = try c.decodeIfPresent(Int64.self, forKey: .inputTokens) ?? 0
        cachedTokens = try c.decodeIfPresent(Int64.self, forKey: .cachedTokens) ?? 0
        outputTokens = try c.decodeIfPresent(Int64.self, forKey: .outputTokens) ?? 0
        totalTokens = try c.decodeIfPresent(Int64.self, forKey: .totalTokens) ?? 0
        cacheHitRate = try c.decodeIfPresent(Double.self, forKey: .cacheHitRate) ?? 0
        correctionCount = try c.decodeIfPresent(Int.self, forKey: .correctionCount) ?? 0
        correctionRate = try c.decodeIfPresent(Double.self, forKey: .correctionRate) ?? 0
        highFrictionCount = try c.decodeIfPresent(Int.self, forKey: .highFrictionCount) ?? 0
        highFrictionRate = try c.decodeIfPresent(Double.self, forKey: .highFrictionRate) ?? 0
    }
}

/// 7x24 (Mon=0..Sun=6, Hour=0..23) real user prompt activity matrix.
struct HQInsightsHeatmap: Codable, Equatable, Sendable {
    static let emptyGrid: [[Int]] = Array(repeating: Array(repeating: 0, count: 24), count: 7)

    let grid: [[Int]]
    let maxCell: Int
    let peakHourStart: Int
    let peakHourEnd: Int
    let lateNightPct: Double
    let weekendPct: Double

    enum CodingKeys: String, CodingKey {
        case grid
        case maxCell = "max_cell"
        case peakHourStart = "peak_hour_start"
        case peakHourEnd = "peak_hour_end"
        case lateNightPct = "late_night_pct"
        case weekendPct = "weekend_pct"
    }

    init(
        grid: [[Int]] = HQInsightsHeatmap.emptyGrid,
        maxCell: Int = 0,
        peakHourStart: Int = 0,
        peakHourEnd: Int = 0,
        lateNightPct: Double = 0,
        weekendPct: Double = 0
    ) {
        self.grid = grid
        self.maxCell = maxCell
        self.peakHourStart = peakHourStart
        self.peakHourEnd = peakHourEnd
        self.lateNightPct = lateNightPct
        self.weekendPct = weekendPct
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        grid = try c.decodeIfPresent([[Int]].self, forKey: .grid) ?? HQInsightsHeatmap.emptyGrid
        maxCell = try c.decodeIfPresent(Int.self, forKey: .maxCell) ?? 0
        peakHourStart = try c.decodeIfPresent(Int.self, forKey: .peakHourStart) ?? 0
        peakHourEnd = try c.decodeIfPresent(Int.self, forKey: .peakHourEnd) ?? 0
        lateNightPct = try c.decodeIfPresent(Double.self, forKey: .lateNightPct) ?? 0
        weekendPct = try c.decodeIfPresent(Double.self, forKey: .weekendPct) ?? 0
    }

    func count(day: Int, hour: Int) -> Int {
        guard day >= 0, day < grid.count, hour >= 0, hour < grid[day].count else { return 0 }
        return grid[day][hour]
    }
}

/// Prompts, sessions, rework rate, and token totals per agent.
struct HQInsightsAgentShare: Codable, Equatable, Sendable, Identifiable {
    var id: String { agent }
    let agent: String
    let sessions: Int
    let prompts: Int
    let share: Double
    let correctionRate: Double
    let totalTokens: Int64

    enum CodingKeys: String, CodingKey {
        case agent
        case sessions
        case prompts
        case share
        case correctionRate = "correction_rate"
        case totalTokens = "total_tokens"
    }

    init(
        agent: String,
        sessions: Int = 0,
        prompts: Int = 0,
        share: Double = 0,
        correctionRate: Double = 0,
        totalTokens: Int64 = 0
    ) {
        self.agent = agent
        self.sessions = sessions
        self.prompts = prompts
        self.share = share
        self.correctionRate = correctionRate
        self.totalTokens = totalTokens
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        agent = try c.decodeIfPresent(String.self, forKey: .agent) ?? ""
        sessions = try c.decodeIfPresent(Int.self, forKey: .sessions) ?? 0
        prompts = try c.decodeIfPresent(Int.self, forKey: .prompts) ?? 0
        share = try c.decodeIfPresent(Double.self, forKey: .share) ?? 0
        correctionRate = try c.decodeIfPresent(Double.self, forKey: .correctionRate) ?? 0
        totalTokens = try c.decodeIfPresent(Int64.self, forKey: .totalTokens) ?? 0
    }
}

/// Prompts and sessions per normalized project.
struct HQInsightsProjectShare: Codable, Equatable, Sendable, Identifiable {
    var id: String { project }
    let project: String
    let sessions: Int
    let prompts: Int
    let share: Double
    let correctionRate: Double

    enum CodingKeys: String, CodingKey {
        case project
        case sessions
        case prompts
        case share
        case correctionRate = "correction_rate"
    }

    init(
        project: String,
        sessions: Int = 0,
        prompts: Int = 0,
        share: Double = 0,
        correctionRate: Double = 0
    ) {
        self.project = project
        self.sessions = sessions
        self.prompts = prompts
        self.share = share
        self.correctionRate = correctionRate
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        project = try c.decodeIfPresent(String.self, forKey: .project) ?? ""
        sessions = try c.decodeIfPresent(Int.self, forKey: .sessions) ?? 0
        prompts = try c.decodeIfPresent(Int.self, forKey: .prompts) ?? 0
        share = try c.decodeIfPresent(Double.self, forKey: .share) ?? 0
        correctionRate = try c.decodeIfPresent(Double.self, forKey: .correctionRate) ?? 0
    }
}

/// Rework rate and average turns for one deterministic prompt style bucket.
struct HQInsightsPromptBucket: Codable, Equatable, Sendable, Identifiable {
    let id: String
    let prompts: Int
    let corrections: Int
    let correctionRate: Double
    let avgTurns: Double

    enum CodingKeys: String, CodingKey {
        case id
        case prompts
        case corrections
        case correctionRate = "correction_rate"
        case avgTurns = "avg_turns"
    }

    init(
        id: String,
        prompts: Int = 0,
        corrections: Int = 0,
        correctionRate: Double = 0,
        avgTurns: Double = 0
    ) {
        self.id = id
        self.prompts = prompts
        self.corrections = corrections
        self.correctionRate = correctionRate
        self.avgTurns = avgTurns
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        prompts = try c.decodeIfPresent(Int.self, forKey: .prompts) ?? 0
        corrections = try c.decodeIfPresent(Int.self, forKey: .corrections) ?? 0
        correctionRate = try c.decodeIfPresent(Double.self, forKey: .correctionRate) ?? 0
        avgTurns = try c.decodeIfPresent(Double.self, forKey: .avgTurns) ?? 0
    }
}

/// Invocation stats for one Skill or slash command.
struct HQInsightsSkillStat: Codable, Equatable, Sendable, Identifiable {
    var id: String { name }
    let name: String
    let invocations: Int
    let sessions: Int
    let share: Double

    init(name: String, invocations: Int = 0, sessions: Int = 0, share: Double = 0) {
        self.name = name
        self.invocations = invocations
        self.sessions = sessions
        self.share = share
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        invocations = try c.decodeIfPresent(Int.self, forKey: .invocations) ?? 0
        sessions = try c.decodeIfPresent(Int.self, forKey: .sessions) ?? 0
        share = try c.decodeIfPresent(Double.self, forKey: .share) ?? 0
    }
}

/// Installed Skill with zero invocations in the selected timeframe.
struct HQInsightsDormantSkill: Codable, Equatable, Sendable, Identifiable {
    var id: String { name }
    let name: String

    init(name: String) {
        self.name = name
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
    }
}

/// Reliability and consecutive failure loop metrics for one tool.
struct HQInsightsToolStat: Codable, Equatable, Sendable, Identifiable {
    var id: String { tool }
    let tool: String
    let calls: Int
    let errors: Int
    let failureRate: Double
    let loops: Int
    let topError: String

    enum CodingKeys: String, CodingKey {
        case tool
        case calls
        case errors
        case failureRate = "failure_rate"
        case loops
        case topError = "top_error"
    }

    init(
        tool: String,
        calls: Int = 0,
        errors: Int = 0,
        failureRate: Double = 0,
        loops: Int = 0,
        topError: String = ""
    ) {
        self.tool = tool
        self.calls = calls
        self.errors = errors
        self.failureRate = failureRate
        self.loops = loops
        self.topError = topError
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        tool = try c.decodeIfPresent(String.self, forKey: .tool) ?? ""
        calls = try c.decodeIfPresent(Int.self, forKey: .calls) ?? 0
        errors = try c.decodeIfPresent(Int.self, forKey: .errors) ?? 0
        failureRate = try c.decodeIfPresent(Double.self, forKey: .failureRate) ?? 0
        loops = try c.decodeIfPresent(Int.self, forKey: .loops) ?? 0
        topError = try c.decodeIfPresent(String.self, forKey: .topError) ?? ""
    }
}

/// One high-friction or drillable session summary.
struct HQInsightsFrictionSession: Codable, Equatable, Sendable, Identifiable {
    var id: String { sessionId.isEmpty ? "\(agent)-\(lastAt)-\(frictionScore)" : "\(agent):\(sessionId)" }
    let sessionId: String
    let agent: String
    let project: String
    let lastAt: Int64
    let prompts: Int
    let turns: Int
    let corrections: Int
    let correctionRate: Double
    let toolErrors: Int
    let toolLoops: Int
    let frictionScore: Int
    let frictionReasons: [String]
    let sourceDeleted: Bool
    let sourcePath: String

    enum CodingKeys: String, CodingKey {
        case sessionId = "session_id"
        case agent
        case project
        case lastAt = "last_at"
        case prompts
        case turns
        case corrections
        case correctionRate = "correction_rate"
        case toolErrors = "tool_errors"
        case toolLoops = "tool_loops"
        case frictionScore = "friction_score"
        case frictionReasons = "friction_reasons"
        case sourceDeleted = "source_deleted"
        case sourcePath = "source_path"
    }

    init(
        sessionId: String,
        agent: String = "",
        project: String = "",
        lastAt: Int64 = 0,
        prompts: Int = 0,
        turns: Int = 0,
        corrections: Int = 0,
        correctionRate: Double = 0,
        toolErrors: Int = 0,
        toolLoops: Int = 0,
        frictionScore: Int = 0,
        frictionReasons: [String] = [],
        sourceDeleted: Bool = false,
        sourcePath: String = ""
    ) {
        self.sessionId = sessionId
        self.agent = agent
        self.project = project
        self.lastAt = lastAt
        self.prompts = prompts
        self.turns = turns
        self.corrections = corrections
        self.correctionRate = correctionRate
        self.toolErrors = toolErrors
        self.toolLoops = toolLoops
        self.frictionScore = frictionScore
        self.frictionReasons = frictionReasons
        self.sourceDeleted = sourceDeleted
        self.sourcePath = sourcePath
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        sessionId = try c.decodeIfPresent(String.self, forKey: .sessionId) ?? ""
        agent = try c.decodeIfPresent(String.self, forKey: .agent) ?? ""
        project = try c.decodeIfPresent(String.self, forKey: .project) ?? ""
        lastAt = try c.decodeIfPresent(Int64.self, forKey: .lastAt) ?? 0
        prompts = try c.decodeIfPresent(Int.self, forKey: .prompts) ?? 0
        turns = try c.decodeIfPresent(Int.self, forKey: .turns) ?? 0
        corrections = try c.decodeIfPresent(Int.self, forKey: .corrections) ?? 0
        correctionRate = try c.decodeIfPresent(Double.self, forKey: .correctionRate) ?? 0
        toolErrors = try c.decodeIfPresent(Int.self, forKey: .toolErrors) ?? 0
        toolLoops = try c.decodeIfPresent(Int.self, forKey: .toolLoops) ?? 0
        frictionScore = try c.decodeIfPresent(Int.self, forKey: .frictionScore) ?? 0
        frictionReasons = try c.decodeIfPresent([String].self, forKey: .frictionReasons) ?? []
        sourceDeleted = try c.decodeIfPresent(Bool.self, forKey: .sourceDeleted) ?? false
        sourcePath = try c.decodeIfPresent(String.self, forKey: .sourcePath) ?? ""
    }
}

/// One evidence-backed finding in the Coaching Review Strengths or Improvements column.
struct InsightsReviewItem: Codable, Equatable, Sendable, Identifiable {
    var id: String { "\(title)|\(metric)|\(severity)|\(evidence)" }
    let title: String
    let detail: String
    let evidence: String
    let metric: String
    let severity: String

    init(
        title: String,
        detail: String = "",
        evidence: String = "",
        metric: String = "",
        severity: String = ""
    ) {
        self.title = title
        self.detail = detail
        self.evidence = evidence
        self.metric = metric
        self.severity = severity
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
        detail = try c.decodeIfPresent(String.self, forKey: .detail) ?? ""
        evidence = try c.decodeIfPresent(String.self, forKey: .evidence) ?? ""
        metric = try c.decodeIfPresent(String.self, forKey: .metric) ?? ""
        severity = try c.decodeIfPresent(String.self, forKey: .severity) ?? ""
    }
}

/// One actionable suggestion that can be captured into HQ KB or discussed with HQ.
struct InsightsReviewRecommendation: Codable, Equatable, Sendable, Identifiable {
    let id: String
    let title: String
    let topic: String
    let lesson: String
    let kind: String
    let evidence: String
    var savedToKB: Bool

    enum CodingKeys: String, CodingKey {
        case id
        case title
        case topic
        case lesson
        case kind
        case evidence
        case savedToKB = "saved_to_kb"
    }

    init(
        id: String,
        title: String = "",
        topic: String = "",
        lesson: String = "",
        kind: String = "",
        evidence: String = "",
        savedToKB: Bool = false
    ) {
        self.id = id
        self.title = title
        self.topic = topic
        self.lesson = lesson
        self.kind = kind
        self.evidence = evidence
        self.savedToKB = savedToKB
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
        topic = try c.decodeIfPresent(String.self, forKey: .topic) ?? ""
        lesson = try c.decodeIfPresent(String.self, forKey: .lesson) ?? ""
        kind = try c.decodeIfPresent(String.self, forKey: .kind) ?? ""
        evidence = try c.decodeIfPresent(String.self, forKey: .evidence) ?? ""
        savedToKB = try c.decodeIfPresent(Bool.self, forKey: .savedToKB) ?? false
    }
}

/// Persisted opt-in periodic deep coaching review attached to `HQInsightsReport`.
struct InsightsReviewReport: Codable, Equatable, Sendable {
    let version: Int
    let id: String
    let generatedAt: Int64
    let days: Int
    let agent: String
    let project: String
    let engine: String
    let sampledSessions: Int
    let redactedHits: Int
    let headline: String
    let strengths: [InsightsReviewItem]
    let improvements: [InsightsReviewItem]
    var recommendations: [InsightsReviewRecommendation]

    enum CodingKeys: String, CodingKey {
        case version
        case id
        case generatedAt = "generated_at"
        case days
        case agent
        case project
        case engine
        case sampledSessions = "sampled_sessions"
        case redactedHits = "redacted_hits"
        case headline
        case strengths
        case improvements
        case recommendations
    }

    init(
        version: Int = 1,
        id: String = "",
        generatedAt: Int64 = 0,
        days: Int = 30,
        agent: String = "",
        project: String = "",
        engine: String = "deterministic",
        sampledSessions: Int = 0,
        redactedHits: Int = 0,
        headline: String = "",
        strengths: [InsightsReviewItem] = [],
        improvements: [InsightsReviewItem] = [],
        recommendations: [InsightsReviewRecommendation] = []
    ) {
        self.version = version
        self.id = id
        self.generatedAt = generatedAt
        self.days = days
        self.agent = agent
        self.project = project
        self.engine = engine
        self.sampledSessions = sampledSessions
        self.redactedHits = redactedHits
        self.headline = headline
        self.strengths = strengths
        self.improvements = improvements
        self.recommendations = recommendations
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        version = try c.decodeIfPresent(Int.self, forKey: .version) ?? 1
        id = try c.decodeIfPresent(String.self, forKey: .id) ?? ""
        generatedAt = try c.decodeIfPresent(Int64.self, forKey: .generatedAt) ?? 0
        days = try c.decodeIfPresent(Int.self, forKey: .days) ?? 30
        agent = try c.decodeIfPresent(String.self, forKey: .agent) ?? ""
        project = try c.decodeIfPresent(String.self, forKey: .project) ?? ""
        engine = try c.decodeIfPresent(String.self, forKey: .engine) ?? "deterministic"
        sampledSessions = try c.decodeIfPresent(Int.self, forKey: .sampledSessions) ?? 0
        redactedHits = try c.decodeIfPresent(Int.self, forKey: .redactedHits) ?? 0
        headline = try c.decodeIfPresent(String.self, forKey: .headline) ?? ""
        strengths = try c.decodeIfPresent([InsightsReviewItem].self, forKey: .strengths) ?? []
        improvements = try c.decodeIfPresent([InsightsReviewItem].self, forKey: .improvements) ?? []
        recommendations = try c.decodeIfPresent([InsightsReviewRecommendation].self, forKey: .recommendations) ?? []
    }
}

/// Response returned by `POST /api/insights/kb`.
struct InsightsKBCaptureResponse: Codable, Equatable, Sendable {
    let ok: Bool
    let savedToKB: Bool
    let marked: Bool

    enum CodingKeys: String, CodingKey {
        case ok
        case savedToKB = "saved_to_kb"
        case marked
    }

    init(ok: Bool = false, savedToKB: Bool = false, marked: Bool = false) {
        self.ok = ok
        self.savedToKB = savedToKB
        self.marked = marked
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        ok = try c.decodeIfPresent(Bool.self, forKey: .ok) ?? false
        savedToKB = try c.decodeIfPresent(Bool.self, forKey: .savedToKB) ?? false
        marked = try c.decodeIfPresent(Bool.self, forKey: .marked) ?? false
    }
}
