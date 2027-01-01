// Session Insights API shapes mirroring internal/insights/types.go
// (GET /api/insights, GET /api/insights/sessions, POST /api/insights/review,
// and POST /api/insights/kb).

export interface InsightsIndexMeta {
  last_sync_at: number;
  tracked_files: number;
  index_bytes: number;
}

export interface InsightsSummary {
  sessions: number;
  prompts: number;
  turns: number;
  avg_turns: number;
  input_tokens: number;
  cached_tokens: number;
  output_tokens: number;
  total_tokens: number;
  cache_hit_rate: number;
  correction_count: number;
  correction_rate: number;
  high_friction_count: number;
  high_friction_rate: number;
}

export interface InsightsHeatmap {
  /** 7 rows (Mon=0..Sun=6) x 24 columns (Hour=0..23) of real user prompt counts. */
  grid: number[][];
  max_cell: number;
  peak_hour_start: number;
  peak_hour_end: number;
  late_night_pct: number;
  weekend_pct: number;
}

export interface InsightsAgentShare {
  agent: string;
  sessions: number;
  prompts: number;
  share: number;
  correction_rate: number;
  total_tokens: number;
}

export interface InsightsProjectShare {
  project: string;
  sessions: number;
  prompts: number;
  share: number;
  correction_rate: number;
}

export interface InsightsPromptBucket {
  id: 'grounded' | 'structured' | 'medium' | 'short_vague' | string;
  prompts: number;
  corrections: number;
  correction_rate: number;
  avg_turns: number;
}

export interface InsightsSkillStat {
  name: string;
  invocations: number;
  sessions: number;
  share: number;
}

export interface InsightsDormantSkill {
  name: string;
}

export interface InsightsToolStat {
  max_streak?: number;
  affected_sessions?: number;
  tool: string;
  calls: number;
  errors: number;
  failure_rate: number;
  loops: number;
  top_error?: string;
}

export interface InsightsFrictionSession {
  failing_tools?: InsightsToolStat[];
  session_id: string;
  source_deleted?: boolean;
  agent: string;
  project?: string;
  last_at: number;
  prompts: number;
  turns: number;
  corrections: number;
  correction_rate: number;
  tool_errors: number;
  tool_loops: number;
  friction_score: number;
  friction_reasons: string[];
  source_path?: string;
}

export interface InsightsReviewItem {
  title: string;
  detail: string;
  evidence?: string;
  metric?: string;
  severity?: 'positive' | 'medium' | 'high' | string;
}

export interface InsightsReviewRecommendation {
  id: string;
  title: string;
  topic: string;
  lesson: string;
  kind: 'kb_rule' | 'skill_prune' | 'workflow_fix' | string;
  evidence?: string;
  saved_to_kb?: boolean;
}

export interface InsightsReviewReport {
  version: number;
  id: string;
  generated_at: number;
  days: number;
  agent?: string;
  project?: string;
  engine: string;
  sampled_sessions: number;
  redacted_hits: number;
  headline: string;
  strengths: InsightsReviewItem[];
  improvements: InsightsReviewItem[];
  recommendations: InsightsReviewRecommendation[];
}

export interface InsightsReviewRequest {
  /** Time window in days (0 = all time, default 30). */
  days?: number;
  agent?: string;
  project?: string;
}

export interface InsightsKBCaptureRequest {
  topic: string;
  lesson: string;
  review_id?: string;
  recommendation_id?: string;
}

export interface InsightsKBCaptureResponse {
  ok: boolean;
  saved_to_kb?: boolean;
  marked?: boolean;
  topic?: string;
  key?: string;
}

export interface InsightsReport {
  generated_at: number;
  days: number;
  filter_agent?: string;
  filter_project?: string;
  available_agents: string[];
  available_projects: string[];
  index: InsightsIndexMeta;
  summary: InsightsSummary;
  heatmap: InsightsHeatmap;
  agents: InsightsAgentShare[];
  projects: InsightsProjectShare[];
  prompt_buckets: InsightsPromptBucket[];
  prompt_finding?: string;
  skills: InsightsSkillStat[];
  dormant_skills: InsightsDormantSkill[];
  installed_skills_count: number;
  tools: InsightsToolStat[];
  friction_sessions: InsightsFrictionSession[];
  latest_review?: InsightsReviewReport;
}

export interface InsightsSessionsResponse {
  generated_at: number;
  days: number;
  total: number;
  sessions: InsightsFrictionSession[];
}

export interface InsightsQuery {
  /** Time window in days (0 = all time, default 30). */
  days?: number;
  agent?: string;
  project?: string;
  refresh?: boolean;
}
