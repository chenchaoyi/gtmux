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
export type HQProposalCategory =
  | 'neglect'
  | 'momentum'
  | 'hygiene'
  | 'autonomy_upgrade';
export type HQProposalAutonomyLevel = 'L1' | 'L2' | 'L3' | 'L4';
export type HQProposalReversibility = 'reversible' | 'irreversible';
export type HQProposalHarmTier = 'low' | 'medium' | 'high';
export type HQProposalStatus =
  | 'open'
  | 'approved'
  | 'deferred'
  | 'dismissed'
  | 'always_allowed'
  | 'expired';
export type HQProposalAction = 'approve' | 'defer' | 'dismiss' | 'always';
export interface HQProposal {
  id: string;
  category: HQProposalCategory;
  project?: string;
  matter_id?: string;
  summary: string;
  why_now: string;
  evidence_refs?: string[];
  proposed_action: string;
  autonomy_level: HQProposalAutonomyLevel;
  reversibility: HQProposalReversibility;
  harm_tier?: HQProposalHarmTier;
  status: HQProposalStatus;
  created_at: number;
  expires_at?: number;
  decided_at?: number;
  decision_reason?: string;
  defer_until?: number;
  advice_id?: string;
}
export interface HQAboutStats {
  about: string;
  given: number;
  taken: number;
  declined: number;
  moot: number;
  open: number;
  omissions?: number;
  highHarmOmissions?: number;
  harmPrevented?: number;
  harmMissed?: number;
  harmWeightedRate?: number;
  takenRate?: number;
  shortTakenRate?: number;
  longTakenRate?: number;
  hasRate?: boolean;
  shouldThrottle?: boolean;
  eligibleForL3?: boolean;
  throttleRecovered?: boolean;
  holdState?: string;
  holdReason?: string;
  userOverride?: '' | 'normal' | 'quiet';
  userOverrideReason?: string;
  effectiveMode?: 'normal' | 'throttled' | 'quiet' | 'l3_ready';
}
export type HQCalibrationOverrideMode = 'auto' | 'normal' | 'quiet';
export interface HQCalibrationTally {
  sinceSec?: number;
  given: number;
  taken: number;
  declined: number;
  moot: number;
  open: number;
  omissions?: number;
}
export interface HQCalibrationFeedbackItem {
  id: string;
  at: number;
  what: string;
  why?: string;
  about?: string;
  harmTier?: HQProposalHarmTier | string;
  outcome?: 'taken' | 'declined' | 'moot' | 'omission' | string;
  words?: string;
  markedAt?: number;
}
export interface HQCalibrationCategoryOverride {
  about: string;
  mode: 'normal' | 'quiet';
  updated_at: number;
  reason?: string;
}
export interface HQCalibrationSnapshot {
  window_days: number;
  tally: HQCalibrationTally;
  categories: HQAboutStats[];
  recent_feedback: HQCalibrationFeedbackItem[];
  overrides?: Record<string, HQCalibrationCategoryOverride>;
  expired_stale?: number;
}
export interface HQCalibrationOverrideRequest {
  about: string;
  mode: HQCalibrationOverrideMode;
  reason?: string;
}
export interface HQCalibrationOmissionRequest {
  what: string;
  why?: string;
  about?: string;
  harm?: HQProposalHarmTier;
}
export interface HQCalibrationOmissionResponse {
  id: string;
  snapshot: HQCalibrationSnapshot;
}
export interface HQOverviewDecisions {
  blocking_count: number;
  suggestions_count: number;
  total_count: number;
}
export interface HQPresenceSnapshot {
  state?: string;
  updated_at?: number;
  state_since?: number;
}
export interface HQProposalsResponse {
  proposals: HQProposal[];
  advice_stats?: HQAboutStats[];
  presence?: HQPresenceSnapshot;
}
export interface HQProposalActRequest {
  id: string;
  action: HQProposalAction;
  reason?: string;
  defer_sec?: number;
}
export interface HQProposalActResponse {
  proposal: HQProposal;
  preference_id?: string;
}
export function canAlwaysAllowProposal(
  proposal: Pick<HQProposal, 'reversibility' | 'autonomy_level'>,
): boolean {
  return (
    proposal.reversibility === 'reversible' &&
    (proposal.autonomy_level === 'L1' || proposal.autonomy_level === 'L2')
  );
}
export interface HQWorkspaceOverview {
  generated_at: number;
  since: number;
  human_input?: HQOverviewItem[];
  awaiting_hq?: HQOverviewItem[];
  needs_input: HQOverviewItem[];
  following: HQOverviewItem[];
  on_hold?: HQOverviewItem[];
  proposals?: HQProposal[];
  decisions?: HQOverviewDecisions;
  recent: {
    matter_id: string;
    kind: string;
    state?: MatterState;
    at: number;
    seq: number;
  }[];
  recent_total: number;
}
export interface HQWorkspace {
  schema: 1;
  revision: number;
  matters: HQMatter[];
  conversations?: (HQConversation & {status?: string; since?: number})[];
  overview: HQWorkspaceOverview;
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
