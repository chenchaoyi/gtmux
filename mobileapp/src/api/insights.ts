// Session Insights API shapes mirroring internal/insights/types.go
// (GET /api/insights and GET /api/insights/sessions).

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
  tool: string;
  calls: number;
  errors: number;
  failure_rate: number;
  loops: number;
  top_error?: string;
}

export interface InsightsFrictionSession {
  session_id: string;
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
