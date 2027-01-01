// Package insights builds a local-first, cgo-free, deterministic multi-agent
// session analytics index over native agent transcripts (Claude Code, Codex,
// Antigravity, Kimi Code, OpenCode, DeepSeek Harness, Cursor, and Gemini CLI).
//
// It never duplicates raw transcript logs. Instead, it keeps one compact
// watermarked ledger under state.StorePath("insights") and folds newly appended
// bytes incrementally into per-session summaries.
package insights

import "time"

// Keep v3 readable. Refresh available sources independently so a budgeted
// migration never drops the only surviving summary of a missing transcript.
const indexSchemaVersion = 3
const extractionVersion = 1

// Prompt style bucket identifiers used across CLI, HTTP API, Web, macOS, and Mobile.
const (
	BucketGrounded   = "grounded"
	BucketStructured = "structured"
	BucketMedium     = "medium"
	BucketShortVague = "short_vague"
)

// PromptBucketAccum accumulates deterministic prompt and rework counts for one style bucket.
type PromptBucketAccum struct {
	Prompts     int `json:"prompts"`
	Corrections int `json:"corrections"`
	Turns       int `json:"turns"`
}

// ToolAccum accumulates call, error, and consecutive failure streak counts for one tool.
type ToolAccum struct {
	Calls     int    `json:"calls"`
	Errors    int    `json:"errors"`
	MaxStreak int    `json:"max_streak,omitempty"`
	Loops     int    `json:"loops,omitempty"`
	TopError  string `json:"top_error,omitempty"`
}

// SessionSummary is the compact, per-session record persisted in the single insights ledger.
type SessionSummary struct {
	SessionID       string                       `json:"session_id"`
	Agent           string                       `json:"agent"`
	Project         string                       `json:"project,omitempty"`
	SourceDeleted   bool                         `json:"source_deleted,omitempty"`
	SourcePath      string                       `json:"source_path"`
	FirstAt         int64                        `json:"first_at"`
	LastAt          int64                        `json:"last_at"`
	PromptCount     int                          `json:"prompt_count"`
	TurnCount       int                          `json:"turn_count"`
	CorrectionCount int                          `json:"correction_count"`
	InputTokens     int64                        `json:"input_tokens,omitempty"`
	CachedTokens    int64                        `json:"cached_tokens,omitempty"`
	OutputTokens    int64                        `json:"output_tokens,omitempty"`
	HourBins        map[string]int               `json:"hour_bins,omitempty"` // "<weekday 0=Mon..6=Sun>:<hour 0..23>" -> prompt count
	Buckets         map[string]PromptBucketAccum `json:"buckets,omitempty"`
	Skills          map[string]int               `json:"skills,omitempty"`
	Tools           map[string]ToolAccum         `json:"tools,omitempty"`
	FrictionScore   int                          `json:"friction_score,omitempty"`
	FrictionReasons []string                     `json:"friction_reasons,omitempty"`
}

// carryState preserves cross-chunk incremental parsing context so splitting any
// JSONL stream at arbitrary byte offsets yields identical summaries to a full pass.
type carryState struct {
	HasAssistant  bool              `json:"has_assistant,omitempty"`
	LastBucket    string            `json:"last_bucket,omitempty"`
	PendingTools  map[string]string `json:"pending_tools,omitempty"` // call_id -> normalized tool name
	ToolStreaks   map[string]int    `json:"tool_streaks,omitempty"`  // tool name -> current consecutive error count
	LoopCounted   map[string]bool   `json:"loop_counted,omitempty"`  // tool name -> already counted current >=3 streak
	LastCumIn     int64             `json:"last_cum_in,omitempty"`
	LastCumCached int64             `json:"last_cum_cached,omitempty"`
	LastCumOut    int64             `json:"last_cum_out,omitempty"`
	Subagent      bool              `json:"subagent,omitempty"`
	AgyBatch      []pendingStep     `json:"agy_batch,omitempty"`
}

// fileEntry tracks one source transcript file's incremental watermark and summary.
type fileEntry struct {
	Extractor int            `json:"extractor,omitempty"`
	Path      string         `json:"path"`
	Agent     string         `json:"agent"`
	Size      int64          `json:"size"`
	Mtime     int64          `json:"mtime"`
	Offset    int64          `json:"offset"`
	Summary   SessionSummary `json:"summary"`
	Carry     carryState     `json:"carry"`
}

// Index is the single-ledger store persisted at state.StorePath("insights", "index.json").
type Index struct {
	Version    int                  `json:"version"`
	LastSyncAt int64                `json:"last_sync_at"`
	Files      map[string]fileEntry `json:"files"`
}

// Root identifies one agent transcript directory and glob pattern to scan.
type Root struct {
	Agent string
	Dir   string
	Glob  string
}

// SyncOptions configures an incremental Sync pass.
type SyncOptions struct {
	Now          time.Time
	Roots        []Root
	MachineHeads map[string]bool
	Budget       time.Duration // optional soft wall-clock cap for background ticks (0 = unlimited)
	IncludeDSH   bool
}

// SyncResult reports what an incremental Sync pass did.
type SyncResult struct {
	SyncedAt     int64 `json:"synced_at"`
	FilesScanned int   `json:"files_scanned"`
	BytesRead    int64 `json:"bytes_read"`
	TotalFiles   int   `json:"total_files"`
	PrunedFiles  int   `json:"pruned_files"`
	BudgetHit    bool  `json:"budget_hit"`
}

// QueryOptions filters an insights report or session list.
type QueryOptions struct {
	Now             time.Time
	Days            int    // 0 = all time; default 30 when negative
	Agent           string // empty = all agents
	Project         string // empty = all projects
	InstalledSkills []string
	HomeDir         string
	FrictionOnly    bool
	Limit           int
}

// Report is the aggregated deterministic payload returned by `gtmux insights --json`
// and `GET /api/insights`.
type Report struct {
	GeneratedAt     int64             `json:"generated_at"`
	Days            int               `json:"days"`
	FilterAgent     string            `json:"filter_agent,omitempty"`
	FilterProject   string            `json:"filter_project,omitempty"`
	AvailableAgents []string          `json:"available_agents"`
	AvailableProjs  []string          `json:"available_projects"`
	Index           IndexMeta         `json:"index"`
	Summary         Summary           `json:"summary"`
	Heatmap         Heatmap           `json:"heatmap"`
	Agents          []AgentShare      `json:"agents"`
	Projects        []ProjectShare    `json:"projects"`
	PromptBuckets   []PromptBucket    `json:"prompt_buckets"`
	PromptFinding   string            `json:"prompt_finding,omitempty"`
	Skills          []SkillStat       `json:"skills"`
	DormantSkills   []DormantSkill    `json:"dormant_skills"`
	InstalledCount  int               `json:"installed_skills_count"`
	Tools           []ToolStat        `json:"tools"`
	Friction        []FrictionSession `json:"friction_sessions"`
	LatestReview    *ReviewReport     `json:"latest_review,omitempty"`
}

// ReviewItem is one evidence-backed finding in the Coaching Review Strengths or Improvements column.
type ReviewItem struct {
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Evidence string `json:"evidence,omitempty"`
	Metric   string `json:"metric,omitempty"`
	Severity string `json:"severity,omitempty"` // "positive" | "medium" | "high"
}

// ReviewRecommendation is one actionable suggestion that can be captured into KB or discussed with HQ.
type ReviewRecommendation struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Topic     string `json:"topic"`
	Lesson    string `json:"lesson"`
	Kind      string `json:"kind"` // "kb_rule" | "skill_prune" | "workflow_fix"
	Evidence  string `json:"evidence,omitempty"`
	SavedToKB bool   `json:"saved_to_kb,omitempty"`
}

// ReviewReport is the persisted opt-in periodic deep coaching review.
type ReviewReport struct {
	Version         int                    `json:"version"`
	ID              string                 `json:"id"`
	GeneratedAt     int64                  `json:"generated_at"`
	Days            int                    `json:"days"`
	Agent           string                 `json:"agent,omitempty"`
	Project         string                 `json:"project,omitempty"`
	Engine          string                 `json:"engine"`
	SampledSessions int                    `json:"sampled_sessions"`
	RedactedHits    int                    `json:"redacted_hits"`
	Headline        string                 `json:"headline"`
	Strengths       []ReviewItem           `json:"strengths"`
	Improvements    []ReviewItem           `json:"improvements"`
	Recommendations []ReviewRecommendation `json:"recommendations"`
}

// RedactedSessionSample is a compact, secret-masked session digest prepared for coaching synthesis.
type RedactedSessionSample struct {
	SessionID       string   `json:"session_id"`
	Agent           string   `json:"agent"`
	Project         string   `json:"project,omitempty"`
	Category        string   `json:"category"` // "high_friction" | "high_efficiency"
	Prompts         int      `json:"prompts"`
	Turns           int      `json:"turns"`
	Corrections     int      `json:"corrections"`
	FrictionScore   int      `json:"friction_score"`
	FrictionReasons []string `json:"friction_reasons,omitempty"`
	TopToolErrors   []string `json:"top_tool_errors,omitempty"`
}

// RedactedSamplePack holds sanitized session digests and aggregate context for review synthesis.
type RedactedSamplePack struct {
	GeneratedAt  int64                   `json:"generated_at"`
	Days         int                     `json:"days"`
	Agent        string                  `json:"agent,omitempty"`
	Project      string                  `json:"project,omitempty"`
	RedactedHits int                     `json:"redacted_hits"`
	Report       Report                  `json:"report"`
	Samples      []RedactedSessionSample `json:"samples"`
}

// ReviewOptions configures an opt-in GenerateReview run.
type ReviewOptions struct {
	Now             time.Time
	Days            int
	Agent           string
	Project         string
	MaxSamples      int
	InstalledSkills []string
	HomeDir         string
	// Runner optionally enriches the review from an already-redacted sample pack.
	// If nil or returning an error, GenerateReview falls back to deterministic synthesis.
	Runner func(pack RedactedSamplePack) (ReviewReport, error)
}

// IndexMeta describes the local incremental index health.
type IndexMeta struct {
	LastSyncAt   int64 `json:"last_sync_at"`
	TrackedFiles int   `json:"tracked_files"`
	IndexBytes   int64 `json:"index_bytes"`
}

// Summary holds the top KPI strip metrics.
type Summary struct {
	Sessions          int     `json:"sessions"`
	Prompts           int     `json:"prompts"`
	Turns             int     `json:"turns"`
	AvgTurns          float64 `json:"avg_turns"`
	InputTokens       int64   `json:"input_tokens"`
	CachedTokens      int64   `json:"cached_tokens"`
	OutputTokens      int64   `json:"output_tokens"`
	TotalTokens       int64   `json:"total_tokens"`
	CacheHitRate      float64 `json:"cache_hit_rate"`
	CorrectionCount   int     `json:"correction_count"`
	CorrectionRate    float64 `json:"correction_rate"`
	HighFrictionCount int     `json:"high_friction_count"`
	HighFrictionRate  float64 `json:"high_friction_rate"`
}

// Heatmap holds the 7x24 (Mon=0..Sun=6, Hour=0..23) real user prompt matrix.
type Heatmap struct {
	Grid          [7][24]int `json:"grid"`
	MaxCell       int        `json:"max_cell"`
	PeakHourStart int        `json:"peak_hour_start"`
	PeakHourEnd   int        `json:"peak_hour_end"`
	LateNightPct  float64    `json:"late_night_pct"` // hours 23, 0, 1, 2, 3
	WeekendPct    float64    `json:"weekend_pct"`    // Sat, Sun
}

// AgentShare summarizes prompts/sessions/rework per agent.
type AgentShare struct {
	Agent          string  `json:"agent"`
	Sessions       int     `json:"sessions"`
	Prompts        int     `json:"prompts"`
	Share          float64 `json:"share"`
	CorrectionRate float64 `json:"correction_rate"`
	TotalTokens    int64   `json:"total_tokens"`
}

// ProjectShare summarizes prompts/sessions per normalized project.
type ProjectShare struct {
	Project        string  `json:"project"`
	Sessions       int     `json:"sessions"`
	Prompts        int     `json:"prompts"`
	Share          float64 `json:"share"`
	CorrectionRate float64 `json:"correction_rate"`
}

// PromptBucket reports rework rate and average turns for one deterministic prompt style.
type PromptBucket struct {
	ID             string  `json:"id"`
	Prompts        int     `json:"prompts"`
	Corrections    int     `json:"corrections"`
	CorrectionRate float64 `json:"correction_rate"`
	AvgTurns       float64 `json:"avg_turns"`
}

// SkillStat reports invocations of one Skill or slash command.
type SkillStat struct {
	Name        string  `json:"name"`
	Invocations int     `json:"invocations"`
	Sessions    int     `json:"sessions"`
	Share       float64 `json:"share"`
}

// DormantSkill reports an installed Skill with zero invocations in the selected window.
type DormantSkill struct {
	Name string `json:"name"`
}

// ToolStat reports call count, failure rate, consecutive failure loops, and top error for one tool.
type ToolStat struct {
	MaxStreak        int     `json:"max_streak,omitempty"`
	AffectedSessions int     `json:"affected_sessions,omitempty"`
	Tool             string  `json:"tool"`
	Calls            int     `json:"calls"`
	Errors           int     `json:"errors"`
	FailureRate      float64 `json:"failure_rate"`
	Loops            int     `json:"loops"`
	TopError         string  `json:"top_error,omitempty"`
}

// FrictionSession describes one high-friction or drillable session.
type FrictionSession struct {
	summaryIndex    int
	FailingTools    []ToolStat `json:"failing_tools,omitempty"`
	SessionID       string     `json:"session_id"`
	Agent           string     `json:"agent"`
	Project         string     `json:"project,omitempty"`
	LastAt          int64      `json:"last_at"`
	Prompts         int        `json:"prompts"`
	Turns           int        `json:"turns"`
	Corrections     int        `json:"corrections"`
	CorrectionRate  float64    `json:"correction_rate"`
	ToolErrors      int        `json:"tool_errors"`
	ToolLoops       int        `json:"tool_loops"`
	FrictionScore   int        `json:"friction_score"`
	FrictionReasons []string   `json:"friction_reasons"`
	SourceDeleted   bool       `json:"source_deleted,omitempty"`
	SourcePath      string     `json:"source_path,omitempty"`
}

// SessionsResponse is the payload returned by `GET /api/insights/sessions` and
// `gtmux insights --sessions --json`.
type SessionsResponse struct {
	GeneratedAt int64             `json:"generated_at"`
	Days        int               `json:"days"`
	Total       int               `json:"total"`
	Sessions    []FrictionSession `json:"sessions"`
}
