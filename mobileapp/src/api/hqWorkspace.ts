import type { TranscriptTurn } from './client';

export type MatterState = 'open' | 'needs-input' | 'completed' | 'closed';
export interface HQConversation {
  agent: string;
  home_id?: string;
  session_id: string;
  name: string;
  pane?: string;
  loc?: string;
}
export interface HQAssociation {
  id: string;
  conversation: HQConversation;
  role: 'execution' | 'reference';
  from: number;
  until?: number;
  removed_at?: number;
}
export interface HQHumanInput {
  id: string;
  kind: 'decision' | 'manual' | 'information';
  prompt: string;
  why: string;
  impact: string;
  choices?: string[];
  answer_id?: string;
  at: number;
}
export interface HQGoalHold {
  kind: 'external' | 'paused' | 'refused' | string;
  source_ref?: string;
  condition?: string;
  next_check?: number;
  since?: number;
  extensions?: number;
}
export interface HQResponsibility {
  hold?: HQGoalHold;
}
export interface HQMatter {
  user_input?: HQHumanInput;
  responsibility?: HQResponsibility;
  id: string;
  title: string;
  state: MatterState;
  assessment?: string;
  updated_at: number;
  revision: number;
  participants: HQAssociation[];
  merged_into?: string;
}
export interface HQPreview {
  message_id?: string;
  kind: string;
  body: string;
  at?: number;
  truncated?: boolean;
}
export interface HQOverviewItem {
  matter_id: string;
  preview?: HQPreview;
}
export interface HQWorkspace {
  schema: 1;
  revision: number;
  matters: HQMatter[];
  conversations?: (HQConversation & {status?: string; since?: number})[];
  overview: {
    generated_at: number;
    since: number;
    human_input?: HQOverviewItem[];
    awaiting_hq?: HQOverviewItem[];
    needs_input: HQOverviewItem[];
    following: HQOverviewItem[];
    on_hold?: HQOverviewItem[];
    recent: {
      matter_id: string;
      kind: string;
      state?: MatterState;
      at: number;
      seq: number;
    }[];
    recent_total: number;
  };
}
export interface HQGoalStatus {
  followup_id: string;
  state: string;
  reason: string;
  observation_id?: string;
  next_check?: number;
  closure_audit?: boolean;
}
export interface HQMatterBriefing {
  health: 'active' | 'quiet' | 'stale' | 'needs-input' | 'held' | 'terminal' | string;
  stale?: boolean;
  last_activity_at?: number;
  idle_seconds?: number;
  active_session_count: number;
  working_session_count: number;
  waiting_session_count: number;
  live_sessions_known: boolean;
  human_action_needed: boolean;
  summary?: string;
  summary_kind?: string;
  summary_at?: number;
  next_step?: string;
  hold_kind?: string;
  hold_extensions?: number;
  closure_audit?: boolean;
}
export interface HQMatterProjection {
  assessment?: HQPreview;
  latest_receipt?: HQPreview;
  next_responsibility: HQGoalStatus;
  briefing?: HQMatterBriefing;
}
export type DecisionStatus = 'active' | 'answered' | 'withdrawn' | 'superseded';
export interface HQMatterMessage {
  id: string;
  seq: number;
  speaker: 'user' | 'hq';
  kind: string;
  body: string;
  at: number;
  reply_to?: string;
  delivery?: string;
  reply?: TranscriptTurn;
  target?: HQConversation;
  decision_status?: DecisionStatus;
  resolved_by?: string;
  resolved_at?: number;
}
export interface HQMatterDetail {
  schema: 1;
  matter: HQMatter;
  projection?: HQMatterProjection;
  messages: HQMatterMessage[];
  message_earlier_available: boolean;
  earlier_before?: number;
  warnings: string[];
}
