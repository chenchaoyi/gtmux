import {sendFailureCode, type SendFailureCode} from './sendFailureCode';
import {RestoreError, parseRestoreJob, parseRestoreSnapshot, type RestoreJob, type RestoreSnapshot} from './restore';
import {withSendDeadline, type SendDelivery} from './sendDeadline';
import type {
  HQCalibrationOmissionRequest,
  HQCalibrationOmissionResponse,
  HQCalibrationOverrideRequest,
  HQCalibrationSnapshot,
  HQWorkspace,
  HQMatterDetail,
  HQProposalActRequest,
  HQProposalActResponse,
  HQProposalsResponse,
} from './hqWorkspace';
import {DocumentError, documentReference} from '../documents/references';
import type {DocumentRequest} from '../documents/nativePreview';
import {WebPreviewError, parseLocalhostPreviewURL} from '../preview/localhostUrl';
import type {WebPreviewRequest} from '../preview/nativeWebPreview';
import type {ParticipantProfile, ConversationObservation} from './types';
import type {AccessPage, AccessFilter} from './accessHistory';
import type {
  InsightsKBCaptureRequest,
  InsightsKBCaptureResponse,
  InsightsQuery,
  InsightsReport,
  InsightsReviewReport,
  InsightsReviewRequest,
  InsightsSessionsResponse,
} from './insights';
export type {
  InsightsAgentShare,
  InsightsDormantSkill,
  InsightsFrictionSession,
  InsightsHeatmap,
  InsightsIndexMeta,
  InsightsKBCaptureRequest,
  InsightsKBCaptureResponse,
  InsightsProjectShare,
  InsightsPromptBucket,
  InsightsQuery,
  InsightsReport,
  InsightsReviewItem,
  InsightsReviewRecommendation,
  InsightsReviewReport,
  InsightsReviewRequest,
  InsightsSessionsResponse,
  InsightsSkillStat,
  InsightsSummary,
  InsightsToolStat,
} from './insights';
import {parseInputCapabilities, type InputCapabilities, type InputContext, type TerminalKeyEvent} from './terminalKeys';
// GtmuxClient — every /api/* call sends `Authorization: Bearer <token>`.
// Mirrors api/contract.md. `focus` selects a pane; `send` types into one (a WRITE
// gated only by the bearer token).

import {AppState, Platform} from 'react-native';
import {Agent, PaneResponse, PaneRow, ReplyOption, PaneInteraction, ServerMode, TermTheme, toAgent, HostAnswer, HostInfo, SessionFollowSettings} from './types';
import {SessionReset} from '../ui/chatWindow';
import {Debug} from '../debug';
import {noteServerDate} from './clock';
import {ApiWatch, Diag, apiWatch} from '../diag';
import {abortAtDeadline, requestAbortKind, requestTimeoutMs} from './requestAbort';
import {type BackgroundTask, isTaskStatus} from './backgroundTasks';

// clientTag is the device's self-reported platform, sent on every request as
// `X-Gtmux-Client` so the Mac's paired-device roster can show "iOS 17.5" instead of a
// bare "iPhone". Shared with the SSE stream (api/events).
export function clientTag(): string {
  if (Platform.OS === 'ios') return `${Platform.constants.interfaceIdiom === 'pad' ? 'iPadOS' : 'iOS'} ${Platform.Version}`;
  if (Platform.OS === 'android') return `Android ${Platform.Version}`;
  return '';
}

// MacRoute is the Direct server a Mac is on right now, named as a place. The phone shows
// it and never changes it: moving cuts the very connection the phone would ask through,
// and the case where it is wanted (the server is down, you are away) is the case where the
// phone cannot reach the Mac to ask at all. See openspec/changes/direct-server-choice.
export interface MacRoute {
  id: string;
  en: string;
  zh: string;
}

export interface RemoteServerInfo {
  id: string;
  name: string;
  url: string;
  alts?: string[];
}

export interface RemotesListResponse {
  local: {name: string; host?: string};
  remotes: RemoteServerInfo[];
}

// MacRouteOption is one Direct route as the owner's phone meets it: a place, the address
// this Mac has on it (so the phone can time it itself), and whether it is the one in use.
export interface MacRouteOption {
  id: string;
  name: string;
  en: string;
  zh: string;
  url: string;
  current: boolean;
}

export interface SessionCreated {
  session: string; pane_id: string; window: string; pane: string; loc: string;
}
export class SessionCreateError extends Error {
  constructor(public status: number, public code: string) { super(`sessions: ${code} (HTTP ${status})`); }
}

export interface SendPayload {
	key_event?: TerminalKeyEvent;
	input_context?: InputContext;
	action?: {id: string; revision: string};
  text?: string;
  key?: string;
  enter?: boolean;
  // A client idempotency token, reused across a Retry of the SAME send, so an ambiguous
  // network failure can be retried without double-sending — the server no-ops a send_id
  // that already landed (send-idempotent-receipt). Only the server's verified text+Enter
  // path uses it.
  send_id?: string;
  // Optional waiting-prompt digest carried from a notification quick-reply; when
  // set, the server refuses with 409 Conflict if the prompt has changed.
  prompt_id?: string;
  // Optional composer surface mode ("chat", "terminal", "command") so terminal-view
  // slash commands execute via keystrokes rather than chat prompts.
  mode?: 'chat' | 'terminal' | 'command';
}

export interface PaneCommand {
  id: string;
  kind: 'control' | 'tui' | 'custom' | string;
  action?: string;
  slash: string;
  title: string;
  title_zh?: string;
  description: string;
  description_zh?: string;
  input_hint?: string;
  input_hint_zh?: string;
  requires_confirm?: boolean;
  interactive_tui?: boolean;
  source: 'builtin' | 'project' | 'user' | string;
  arguments?: string;
}

export interface PaneSkill {
  slug: string;
  name: string;
  description: string;
  argument_hint?: string;
  source: 'project' | 'user' | string;
  disable_model_invocation?: boolean;
}

export interface PaneCommandCatalog {
  agent: string;
  cwd?: string;
  skill_prefix: string;
  commands: PaneCommand[];
  skills: PaneSkill[];
}

export interface CommandPayload {
  kind: 'control' | 'tui' | 'custom' | 'command' | 'skill';
  action?: string;
  slash?: string;
  arguments?: string;
  interactive_tui?: boolean;
  skills?: string[];
  prompt?: string;
  send_id?: string;
}

// ShareCapability mirrors GET /api/share — the CALLER's own scope. `all:true` ⇒ a
// full caller (owner: master token or paired device) that sees + types everywhere.
// Otherwise it's a GUEST, scoped to `view_panes` (viewable) and `panes` (typable).
export interface ShareCapability {
  input: boolean; // may this caller type at all
  all?: boolean; // owner: any pane (view + input)
  stale?: boolean; // guest grants need the owner's re-authorization after a tmux restart
  panes: string[]; // guest: input-allowed panes
  view_panes: string[]; // guest: view-allowed panes
}

// ShareConfig mirrors GET /api/share/config — the HOST's consent state (owner-only,
// owner-remote-admin): the typing master switch + the global view/input allowlists.
export interface ShareConfig {
  enabled: boolean;
  panes: string[]; // global INPUT allowlist
  view_panes: string[]; // global VIEW allowlist
  /**
   * The grants were made against a DIFFERENT tmux server, so every request through a
   * share link is being REFUSED until the owner re-grants. The server has always
   * enforced this; it just never told the owner, so a link looked fine while nothing
   * worked through it.
   */
  stale?: boolean;
}

// GuestLink is a `scope:"guest"` roster entry (a share link) with its per-link scope.
export interface GuestLink {
  id: string;
  label: string;
  enrolledAt: number;
  viewPanes: string[];
  inputPanes: string[];
  expiresAt: number;
  /** Who used it, and from where. Absent until someone has — which is the answer. */
  lastSeen?: number;
  platform?: string;
  lastIP?: string;
}

// PairedDevice is a `scope:"device"` roster entry (a paired phone/browser/terminal),
// shown READ-ONLY on the phone — revoking a device stays a Mac-only operation.
export interface PairedDevice {
  nameIsCustom?: boolean;
  id: string;
  name: string;
  enrolledAt: number;
  lastSeen?: number;
  /** Where the device last connected from — shown plainly on both surfaces. */
  lastIP?: string;
  platform?: string; // "iOS 17.5" / "Safari · macOS" — what the device is
}

// DigestRow mirrors internal/radar DigestRow (GET /api/digest) — the fleet's
// cognitive digest for the gtmux HQ command center.
export interface DigestRow {
  pane_id?: string;
  loc?: string;
  agent: string;
  source: string;
  status: string; // working | waiting | idle | running
  kind?: string; // waiting only: permission | plan | question
  role?: string; // "supervisor"
  project?: string;
  branch?: string;
  goal?: string;
  last?: string;
  ask?: string;
  error?: string;
  bg?: string;
  since?: number;
  tok?: number;
  ctx?: number;
  rate?: number;
  usage_warn?: string;
  // The fleet-level judgment, present ONLY on the supervisor row. Decided in the core so
  // every surface reads one conclusion — this page and the menu bar used to derive it
  // separately and disagreed (a red machine read "all normal" here). Optional: an older
  // core sends nothing and the local fallback still answers.
  verdict?: HQVerdict;
}

// HQVerdict mirrors internal/radar HQVerdict. It carries no rendered sentence on
// purpose: the wording is localized per surface, so only the JUDGMENT travels.
export interface HQVerdict {
  // Priority-ordered, and the order is the contract — do not re-derive it:
  // hq_call > needs_you > resource > working > normal.
  state: 'hq_call' | 'needs_you' | 'resource' | 'working' | 'normal';
  waiting: number; // worker sessions blocked on you (the supervisor is never counted)
  first?: string; // the worker that has waited longest
  workers: number; // how many worker sessions exist at all
}

// The knowledge base (hq-knowledge-on-phone). The index carries identity and state for
// every live entry but NO bodies — several hundred entries' bodies are megabytes over a
// tunnel — so a body is fetched per entry when a finger lands on one.
export interface KnowledgeEntry {
  id: string;
  /** Opaque read revision for manual landing; older servers may omit it. */
  revision?: string;
  topic: string;
  title: string;
  at: number;
  seq?: number;
  pane?: string;
  task?: string;
  capture?: string;
  legacy?: boolean;
  promoted_at?: number;
  promote_why?: string;
  promote_target?: string;
  landed_at?: number;
  landed_ref?: string;
  /** The three axes (hq-knowledge-engine): what it is, where it came from and how often,
   *  who must know it. `kind_assumed` marks a kind the migration guessed; `issue_url` is
   *  the everyone audience's exit on a pending promotion. */
  kind?: string;
  kind_assumed?: boolean;
  provenance?: string;
  hits?: number;
  audience?: string;
  audience_repo?: string;
  status?: string;
  issue_url?: string;
  /** Only on the detail read. */
  body?: string;
  /** Language (kb-bilingual): the entry's own, whether it was inferred, and the other
   *  language's half when HQ wrote one (`alt_body` only on the detail read). Absent on an
   *  older serve: the source, untagged. */
  lang?: string;
  lang_assumed?: boolean;
  alt_lang?: string;
  alt_title?: string;
  alt_body?: string;
  /** The commander's own detail (kb-sensitive-entries): stays on the Mac, shown with a lock. */
  sensitive?: boolean;
  /** True when the entry body is encrypted on disk. */
  encrypted?: boolean;
  /** True when the encrypted entry could not be decrypted because the vault key is unavailable. */
  vault_locked?: boolean;
  /** Optional topic/category tags. */
  tags?: string[];
  /** Plaintext preview snippet on index rows (empty for sensitive entries). */
  snippet?: string;
  alt_snippet?: string;
  /** Incoming link count on index rows. */
  backlink_count?: number;
  /** True when the entry declares a runnable tool recipe (never set on sensitive rows). */
  has_tool?: boolean;
  /** Detail-only incoming and outgoing wikilinks. */
  backlinks?: KnowledgeBacklink[];
  links?: KnowledgeBacklink[];
  /** Structured memory metadata when present. */
  memory?: KnowledgeMemory;
}

export interface KnowledgeBacklink {
  id: string;
  topic: string;
  title: string;
  alt_title?: string;
  lang?: string;
  alt_lang?: string;
}

export interface KnowledgeMemory {
  scope?: string;
  project?: string;
  actions?: string[];
  exceptions?: string[];
  confidence?: string;
}

export interface KnowledgeHealth {
  carriers?: Array<{
    agent: string;
    label?: string;
    path?: string;
    state?: string;
  }>;
  budgets?: {
    local_md_bytes?: number;
    machine_md_bytes?: number;
    limit_bytes: number;
    rows?: Array<{
      name: string;
      path?: string;
      bytes: number;
      limit_bytes: number;
      over_limit?: boolean;
    }>;
  };
  lint?: {
    counts?: Record<string, number>;
    escalation_due?: Array<{
      id: string;
      topic: string;
      title: string;
      alt_lang?: string;
      alt_title?: string;
      hits?: number;
      audience?: string;
    }>;
  };
  vault?: {
    initialized?: boolean;
    key_reachable?: boolean;
    backend?: string;
    public_key?: string;
    public_key_fingerprint?: string;
    sensitive_total?: number;
    sensitive_encrypted?: number;
    sensitive_plaintext?: number;
    last_backup_at?: number;
    last_backup_method?: string;
  };
}

export interface KnowledgeTopic {
  name: string;
  count: number;
  desc?: string;
  builtin?: boolean;
}

/** How much is outstanding, and how old the oldest of it is. */
export interface KnowledgeQueue {
  pending: number;
  oldest_sec?: number;
}

export interface KnowledgeCandidateItem {
  key: string;
  topic: string;
  lesson: string;
  source?: string;
  pane?: string;
  at: number;
}

export interface KnowledgeIndex {
  entries: KnowledgeEntry[];
  topics: KnowledgeTopic[];
  promotions: KnowledgeQueue;
  candidates: KnowledgeQueue;
  candidate_items?: KnowledgeCandidateItem[];
}

export interface KnowledgeReviseRequest {
  id: string;
  base_revision: string;
  title: string;
  body: string;
  alt_lang?: string;
  alt_title?: string;
  alt_body?: string;
  why?: string;
}

export interface KnowledgeRevisionRow {
  revision: string;
  id: string;
  at: number;
  op: string;
  title: string;
  body?: string;
  why?: string;
  origin?: string;
  sensitive?: boolean;
  encrypted?: boolean;
  current?: boolean;
}

export interface KnowledgeHistoryPayload {
  id: string;
  revisions: KnowledgeRevisionRow[];
}

export type KnowledgeReviseResult =
  | {ok: true; proposal_id?: string; pending_carriers?: string[]}
  | {ok: false; error: string; conflict?: boolean};

/** Knowledge mutations routed through POST /api/hq/knowledge/act. */
export type KnowledgeAct =
  | {op: 'land'; id: string; ref: string; revision: string}
  | {op: 'retire'; id: string; why: string}
  /** gtmux writes a pending promotion where its audience reads, then lands it. */
  | {op: 'carry'; id: string}
  | {op: 'withdraw'; id: string; why: string}
  /** Promote an entry into a standing rule (optionally carrying immediately). */
  | {op: 'promote'; id: string; audience: 'hq' | 'machine' | 'repo' | 'everyone'; repo?: string; why: string; carry_now?: boolean}
  /** Dismiss a pending captured candidate by capture key. */
  | {op: 'dismiss'; id: string; why: string}
  /** Confirm a hypothesis entry. */
  | {op: 'confirm'; id: string}
  /** Refresh managed local agent rule files. */
  | {op: 'sync'};

// Structured executive board types mirroring internal/hq/boardparse.go (GET /api/hq/board).
export interface BoardFreshness {
  updated_at: number;
  age_sec: number;
  stale: boolean;
  bytes: number;
  lines: number;
  oversize: boolean;
}

export interface BoardFleetSummary {
  total_live: number;
  waiting: number;
  working: number;
  errored: number;
  idle: number;
  shell: number;
  tracked_panes: number;
  decisions: number;
  open_proposals: number;
  active_matters: number;
  resource_tier?: string;
  resource_summary?: string;
  hq_verdict?: string;
  drift_untracked: number;
  drift_gone: number;
}

export interface BoardDecision {
  id: string;
  number: number;
  group?: string;
  headline: string;
  detail?: string;
  has_suggestion?: boolean;
  matter_id?: string;
}

export interface BoardPaneItem {
  id: string;
  pane_id?: string;
  pane_ids?: string[];
  loc?: string;
  doing: string;
  dispatched_by?: string;
  priority?: string;
  state?: string;
  headline: string;
  your_call?: string;
  lesson?: string;
  live_present: boolean;
  live_status?: string;
  live_agent?: string;
  live_role?: string;
  live_since_sec?: number;
  live_error?: string;
  category: 'attention' | 'active' | 'supervisor' | 'idle' | 'gone' | 'shell' | 'reaped' | string;
  is_reaped?: boolean;
}

export interface BoardUntrackedPane {
  pane_id: string;
  loc?: string;
  agent?: string;
  status?: string;
  role?: string;
  task?: string;
  since_sec?: number;
}

export interface BoardHandoffEntry {
  id: string;
  time?: string;
  headline: string;
  body?: string;
  panes?: string[];
}

export interface BoardHandoffGroup {
  id: string;
  date?: string;
  title: string;
  entries: BoardHandoffEntry[];
  body?: string;
}

export interface BoardStandingItem {
  id: string;
  label: string;
  body: string;
}

export interface BoardExtraSection {
  id: string;
  level: number;
  title: string;
  body: string;
}

export interface BoardStructured {
  version: number;
  freshness: BoardFreshness;
  fleet: BoardFleetSummary;
  decisions: BoardDecision[];
  panes: BoardPaneItem[];
  reaped?: BoardPaneItem[];
  untracked_panes?: BoardUntrackedPane[];
  handoffs: BoardHandoffGroup[];
  standing: BoardStandingItem[];
  extra_sections?: BoardExtraSection[];
}

// HQBoard mirrors GET /api/hq/board (hq-command-page) — the supervisor's situation
// board, the synthesis it maintains by hand so its picture of the fleet survives a
// context reset. `exists:false` is an ordinary answer, not an error: plenty of
// supervisors have never written one.
export interface HQBoard {
  exists: boolean;
  updated_at?: number; // unix secs the board was last written
  text?: string;
  structured?: BoardStructured;
}

function asObj(v: unknown): Record<string, unknown> | null {
  return v !== null && typeof v === 'object' && !Array.isArray(v)
    ? (v as Record<string, unknown>)
    : null;
}

function normalizeBoardPaneItem(raw: unknown): BoardPaneItem | null {
  const o = asObj(raw);
  if (!o) return null;
  const item = {...(o as unknown as BoardPaneItem)};
  if ('pane_ids' in o) {
    item.pane_ids = Array.isArray(o.pane_ids)
      ? o.pane_ids.filter((x): x is string => typeof x === 'string')
      : undefined;
  }
  item.id = typeof o.id === 'string' ? o.id : '';
  item.doing = typeof o.doing === 'string' ? o.doing : '';
  item.headline = typeof o.headline === 'string' ? o.headline : '';
  item.live_present = Boolean(o.live_present);
  item.category = typeof o.category === 'string' ? o.category : 'idle';
  return item;
}

function uniqueBoardId(seen: Map<string, number>, base: string, fallbackPrefix: string): string {
  const key = base || fallbackPrefix;
  const n = (seen.get(key) ?? 0) + 1;
  seen.set(key, n);
  return n === 1 ? key : `${key}-${n}`;
}

function normalizeBoardHandoffGroup(
  raw: unknown,
  groupSeen: Map<string, number>,
): BoardHandoffGroup | null {
  const o = asObj(raw);
  if (!o) return null;
  const entrySeen = new Map<string, number>();
  const entries: BoardHandoffEntry[] = Array.isArray(o.entries)
    ? o.entries
        .map((entryRaw, idx) => {
          const eo = asObj(entryRaw);
          if (!eo) return null;
          const entry = {...(eo as unknown as BoardHandoffEntry)};
          entry.id = uniqueBoardId(
            entrySeen,
            typeof eo.id === 'string' ? eo.id : '',
            `he-${idx}`,
          );
          entry.headline = typeof eo.headline === 'string' ? eo.headline : '';
          if ('panes' in eo) {
            entry.panes = Array.isArray(eo.panes)
              ? eo.panes.filter((x): x is string => typeof x === 'string')
              : undefined;
          }
          return entry;
        })
        .filter((x): x is BoardHandoffEntry => x !== null)
    : [];
  return {
    ...(o as unknown as BoardHandoffGroup),
    id: uniqueBoardId(groupSeen, typeof o.id === 'string' ? o.id : '', 'ho'),
    title: typeof o.title === 'string' ? o.title : '',
    entries,
  };
}

/**
 * Coerces nullable array/object fields in `BoardStructured` so older Go servers emitting
 * JSON `null` slices (e.g. prose-only `handoffs[].entries: null`) never crash consumers.
 */
export function normalizeBoardStructured(raw: unknown): BoardStructured | undefined {
  const s = asObj(raw);
  if (!s) return undefined;
  const fr = asObj(s.freshness);
  const fl = asObj(s.fleet);
  const num = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : 0);
  const freshness: BoardFreshness = {
    updated_at: num(fr?.updated_at),
    age_sec: num(fr?.age_sec),
    stale: Boolean(fr?.stale),
    bytes: num(fr?.bytes),
    lines: num(fr?.lines),
    oversize: Boolean(fr?.oversize),
  };
  const fleet: BoardFleetSummary = {
    total_live: num(fl?.total_live),
    waiting: num(fl?.waiting),
    working: num(fl?.working),
    errored: num(fl?.errored),
    idle: num(fl?.idle),
    shell: num(fl?.shell),
    tracked_panes: num(fl?.tracked_panes),
    decisions: num(fl?.decisions),
    open_proposals: num(fl?.open_proposals),
    active_matters: num(fl?.active_matters),
    ...(typeof fl?.resource_tier === 'string' ? {resource_tier: fl.resource_tier} : {}),
    ...(typeof fl?.resource_summary === 'string' ? {resource_summary: fl.resource_summary} : {}),
    ...(typeof fl?.hq_verdict === 'string' ? {hq_verdict: fl.hq_verdict} : {}),
    drift_untracked: num(fl?.drift_untracked),
    drift_gone: num(fl?.drift_gone),
  };
  const decisions: BoardDecision[] = Array.isArray(s.decisions)
    ? s.decisions.filter((x): x is BoardDecision => asObj(x) !== null)
    : [];
  const panes: BoardPaneItem[] = Array.isArray(s.panes)
    ? s.panes.map(normalizeBoardPaneItem).filter((x): x is BoardPaneItem => x !== null)
    : [];
  const reaped = Array.isArray(s.reaped)
    ? s.reaped.map(normalizeBoardPaneItem).filter((x): x is BoardPaneItem => x !== null)
    : undefined;
  const untracked_panes = Array.isArray(s.untracked_panes)
    ? s.untracked_panes.filter((x): x is BoardUntrackedPane => asObj(x) !== null)
    : undefined;
  const groupSeen = new Map<string, number>();
  const handoffs: BoardHandoffGroup[] = Array.isArray(s.handoffs)
    ? s.handoffs
        .map(g => normalizeBoardHandoffGroup(g, groupSeen))
        .filter((x): x is BoardHandoffGroup => x !== null)
    : [];
  const standing: BoardStandingItem[] = Array.isArray(s.standing)
    ? s.standing.filter((x): x is BoardStandingItem => asObj(x) !== null)
    : [];
  const extra_sections = Array.isArray(s.extra_sections)
    ? s.extra_sections.filter((x): x is BoardExtraSection => asObj(x) !== null)
    : undefined;

  return {
    version: typeof s.version === 'number' ? s.version : 1,
    freshness,
    fleet,
    decisions,
    panes,
    ...(reaped !== undefined ? {reaped} : {}),
    ...(untracked_panes !== undefined ? {untracked_panes} : {}),
    handoffs,
    standing,
    ...(extra_sections !== undefined ? {extra_sections} : {}),
  };
}

export function normalizeHQBoard(raw: unknown): HQBoard {
  const o = asObj(raw);
  if (!o) return {exists: false};
  const structured = normalizeBoardStructured(o.structured);
  return {
    exists: Boolean(o.exists),
    ...(typeof o.updated_at === 'number' ? {updated_at: o.updated_at} : {}),
    ...(typeof o.text === 'string' ? {text: o.text} : {}),
    ...(structured ? {structured} : {}),
  };
}

// HQEvent mirrors one internal/events Record from GET /api/hq/events — the
// severity-tagged fleet ledger. The radar shows the present instant; this is history.
export interface HQEvent {
  ts: number;
  seq?: number;
  event: string; // Stop | Waiting | UserPromptSubmit | SessionStart | …
  state?: string;
  pane?: string;
  loc?: string;
  session?: string;
  agent?: string;
  kind?: string; // waiting kind: permission | plan | question
  summary?: string;
  class?: string;
  origin?: string;
  severity?: string; // routine | notable | important
}

// UsageReport mirrors internal/radar UsageReport (GET /api/usage); the limits/resource
// sub-shapes come from internal/limits + internal/resource.
export interface UsageWindow {
  observed_at?: number;
  stale?: boolean;
  label: string;
  pct_used: number;
  reset_at: string;
  /**
   * The window's identity as data (serve ≥ 1.0.25): hour | session | day | week | month
   * | week-all | week-model, with `model` for week-model ("Fable"). The phone words it in
   * its own language; the label is the agent's own English and the fallback.
   */
  kind?: string;
  model?: string;
  /**
   * How the window stands against its line, decided by the core (serve ≥ 1.0.30): `warn`
   * for a weekly window at or past the warn threshold, `full` at 100%, absent otherwise.
   * The bar's colour follows it; the phone never judges a percentage for itself.
   */
  tier?: 'warn' | 'full';
  /** Whose plan this window belongs to. Absent from a serve older than 0.93. */
  agent?: string;
  /** Plan tier read from the same agent record as the window; absent if unavailable. */
  plan_type?: string;
  /**
   * That agent's display label ("Codex"). Absent from a serve older than 1.0.11.
   *
   * The phone used to learn every agent's spelling from SESSION rows, which works right
   * up until an agent has a plan and no live session — then its group read as the
   * lowercase registry key next to "Claude Code", and the icon lookup asked with that
   * key and got a 404.
   */
  agent_name?: string;
  /** Epoch reset, when the source gives one. */
  reset_unix?: number;
}

/**
 * An agent whose plan the Mac could NOT read, and why.
 *
 * An agent that reports its plan through its own session log goes quiet on its own once
 * it is not used: the last reading's windows roll over and every row for it disappears,
 * which reads as the app having broken rather than as a gap. `reason` is a key the app
 * turns into a sentence ("rolled-over"). Absent from a serve older than 1.0.3.
 */
export interface UnknownPlan {
  agent: string;
  /** Display label, as for a window. Absent from a serve older than 1.0.11. */
  agent_name?: string;
  reason: string;
}
export interface ResourceAgentUse {
  rss_mb: number;
  cpu: number;
  /** Number of attributed processes inside the pane subtree. */
  procs?: number;
  /** Executable basename of the highest-RSS process inside the pane subtree. */
  top_cmd?: string;
  /** RSS in MB of the highest-RSS process inside the pane subtree. */
  top_rss_mb?: number;
}
export interface ResourceSample {
  at: number;
  mem_free_pct: number;
  disk_use_pct: number;
  load_ratio: number;
}
export interface ResourceReport {
  machine?: {
    disk_free_gb?: number;
    disk_use_pct?: number;
    mem_free_pct?: number;
    mem_tier?: string;
    load_ratio?: number;
    ncpu?: number;
    warn?: string;
    tier?: 'amber' | 'red';
    battery?: {percent?: number; on_ac?: boolean; time_left?: string; state?: string; present?: boolean};
    /** The warn as a key (serve ≥ 1.0.25): disk-low, disk-critical, memory-warn, …; the phone words it. */
    warn_key?: string;
  };
  /** Per-pane attributed process footprint keyed by tmux pane id (%12). */
  agents?: Record<string, ResourceAgentUse>;
  orphans?: {pid: number; rss_mb: number; cpu?: number; comm: string; kind?: string; hint?: string}[];
  /** Bounded in-memory host trend points in chronological order. */
  history?: ResourceSample[];
}
/**
 * One live session's accounting, as `/api/usage` actually sends it.
 *
 * This used to declare four of these fields, so every consumer that wanted a session's
 * LOCATION cast its way in (`(s as {loc?: string}).loc`) — a type that quietly disagreed
 * with the wire, and the reason the demo's usage rows could ship with no title at all.
 */
export interface UsageSession {
  in?: number;
  source?: string;
  session_id?: string;
  home_id?: string;
  title?: string;
  agent_key: string;
  tok: number;
  rate: number;
  usage_warn?: string;
  /** The tmux pane this session runs in; absent for a native (non-tmux) session. */
  pane_id?: string;
  /** Where it is, as the radar spells it ("api:0.0"). */
  loc?: string;
  /** The agent's display name ("Claude Code"), beside its registry key. */
  agent?: string;
  /** Live context as a fraction of the window, 0 when the log carried none. */
  ctx?: number;
}

/** One local day of tokens across every agent (usage-daily-totals). */
export interface UsageDay {
  date: string;
  out: number;
  in: number;
  by_agent?: Record<string, {out: number; in: number}>;
}

export interface UsageAgentHistory {
  agent_key: string;
  agent_name?: string;
  today_out: number;
  /** Host-local today and the preceding six dates; legacy wire name. */
  week_out: number;
  today_in?: number;
  week_in?: number;
}

/** Tokens by day: the last seven local days oldest first, and the two sums. */
/** One day with output, the unit of the activity series (serve ≥ 1.0.26). */
export interface UsageDayOut {
  date: string;
  out: number;
  by_agent?: Record<string, number>;
}

/** The ledger's whole window at a glance: every day with output and the year's figures. */
export interface UsageActivity {
  /** The first day the ledger knows, so "all" names its window. */
  since: string;
  series: UsageDayOut[];
  all_out: number;
  peak_out: number;
  peak_date?: string;
  streak: number;
  best_streak: number;
  active_days: number;
  days_known: number;
}

export interface UsageHistory {
  days?: UsageDay[];
  /** Absent from a serve older than 1.0.26, and from a ledger that knows no day. */
  activity?: UsageActivity;
  today_out?: number;
  /** Host-local today and the preceding six dates; legacy wire name. */
  week_out?: number;
  today_in?: number;
  week_in?: number;
  by_agent?: UsageAgentHistory[];
  scanned_at?: number;
}

export interface UsageBalance {
  agent: string; agent_name: string; account_id: string; observed_at: number;
  wallets: {currency: string; amount: string; kind: 'recharge' | 'bonus'}[];
}
export interface UsageSource {
  agent: string; name: string; installed: boolean; tokens: boolean;
  account: 'quota' | 'balance' | 'unsupported'; status?: string;
}
export interface UsageReport {
  sources?: UsageSource[];
  /** Absent from a serve older than 1.0.23. */
  history?: UsageHistory;
  sessions?: UsageSession[];
  types?: {agent_key: string; sessions: number; tok: number; rate: number; usage_warn?: string}[];
  limits?: {windows?: UsageWindow[]; warn?: string; at?: number; unknown?: UnknownPlan[]; balances?: UsageBalance[]; dsh_account_status?: string};
  resource?: ResourceReport;
}

// A chat-history turn (GET /api/transcript): one user instruction, the agent's
// final text reply, and the intermediate tool calls folded into collapsible steps.
export interface TranscriptToolCall {
  provider?: string; name?: string; status?: string; duration_ms?: number;
  has_arguments?: boolean; has_result?: boolean; ref?: string; loaded?: boolean;
  arguments?: string; result?: string; redacted?: boolean;
}
export interface TranscriptStep {
  call?: TranscriptToolCall;
  kind: string; // "tool"
  title: string; // tool name (Edit, Bash, exec…)
  detail?: string; // short arg summary (path / command head)
  operation?: string;
  action?: string;
  subject_count?: number;
  input?: string; // selected original input; preserves whitespace
  input_kind?: string;
  workdir?: string;
  details_truncated?: boolean;
  input_ref?: string;
}
// One chronological piece of a reply: an assistant text bubble + the tool steps
// that ran after it. The chat renders each as its own speech bubble so interleaved
// process (steps between texts) reads clearly.
export interface TranscriptSegment {
  text?: string;
  steps?: TranscriptStep[];
  /** Recorded harness input; trace only. Guest readers do not receive this field. */
  context?: TranscriptContext;
}
export interface TranscriptContext {
  title: string;
  text: string;
  source: string;
  time?: string;
  truncated?: boolean;
  before_prompt?: boolean;
}
/**
 * Who put this prompt in the pane, when it was not the person reading (who-sent-this-turn).
 * Absent on every turn the reader wrote themselves — typed, from the phone, from the
 * browser — which is nearly all of them, and those keep the reader's own avatar.
 */
export interface TranscriptSender {
  kind: 'hq' | 'agent' | 'system';
  label: string; // "HQ", "gtmux", or the sending session's name
  agent?: string; // the sender's agent, for its icon
  pane?: string; // the sending pane, when it has one
}

const GTMUX_COORD_ENVELOPE_PREFIXES = [
  '[gtmux HQ inbox notice ',
  '[gtmux HQ coordination]',
  '[gtmux HQ reply to agent request ',
  '[gtmux agent note]',
  '[gtmux goal-step ',
  '[gtmux relay ',
];
const SESSION_BINDING_LINE_RE = /^\[gtmux session binding\] [0-9a-f]{32}$/;

/**
 * Reports whether a turn prompt is a gtmux system-injected wake/control/coordination
 * signal rather than human-authored text or a real `[gtmux workspace message ...]` turn.
 */
export function isSystemWakePrompt(prompt?: string, from?: TranscriptSender): boolean {
  if (from?.kind === 'system') return true;
  if (from) return false;
  let raw = (prompt || '').replace(/<\/?pasted_content(?:\s+id="[^"]*")?\s*>/g, '').trim();
  if (!raw || raw.startsWith('[gtmux workspace message ')) return false;
  raw = raw
    .replace(/<(system-reminder|task-notification)\b[^>]*>[\s\S]*?<\/(system-reminder|task-notification)>/g, '')
    .replace(/<(system-reminder|task-notification)\b[^>]*>[\s\S]*/g, '')
    .trim();
  if (!raw || raw.startsWith('[gtmux workspace message ')) return false;
  if (GTMUX_COORD_ENVELOPE_PREFIXES.some(p => raw.startsWith(p))) return true;
  let matched = false;
  let inQuote = false;
  for (const line of raw.split('\n')) {
    const t = line.trim();
    if (!t || SESSION_BINDING_LINE_RE.test(t)) continue;
    if (inQuote) {
      if ((t.match(/"/g) || []).length % 2 === 1) inQuote = false;
      continue;
    }
    if (GTMUX_COORD_ENVELOPE_PREFIXES.some(p => t.startsWith(p))) return true;
    const isWake =
      t.startsWith('[CONTROL gtmux:') ||
      t.startsWith('[SYSTEM NOTIFICATION') ||
      t.startsWith('[gtmux]') ||
      t.startsWith('» ') ||
      (t.startsWith('»') && t.includes('gtmux·'));
    if (isWake) {
      matched = true;
      inQuote = (t.match(/"/g) || []).length % 2 === 1;
      continue;
    }
    return false;
  }
  return matched;
}
export interface TranscriptTurn {
  turn_ordinal?: number;
  history_before?: string;
  record_id?: string; // opaque source-position identity, not a send target
  session_id?: string; // source conversation, including stitched history
  kind?: 'command' | string; // "command" for local slash commands parsed from logs
  prompt: string;
  agent?: string; // agent that owned this turn's session, even across HQ handoffs
  from?: TranscriptSender;
  response: string; // joined segment texts (fallback / web sig)
  segments?: TranscriptSegment[];
  time?: string; // prompt's RFC3339 timestamp (agent log) — for the chat time label
  /**
   * Set on the first turn of a session when the server stitched an earlier session in
   * front of it (hq-console-history): this turn began a new conversation, and the turns
   * before it in the array are the session that came before. The view draws the seam.
   */
  session_break?: {kind: 'clear' | 'new' | ''; at?: number};
}

// definitelyNone: statuses that ARE an answer, "nothing here for you": the serve has no
// such endpoint (404, an older serve), or refuses this caller (401, 403, a guest or a
// revoked device). Anything else that is not 2xx says nothing about the content.
const definitelyNone = (r: Response) => r.status === 404 || r.status === 403 || r.status === 401;

// unreadAnswer is a response's JSON, or a throw when there is no answer to read: a
// non-2xx status, or a 2xx whose body is not JSON (a proxy's error page). For a read
// whose EMPTY answer removes something from the screen, "no answer" must not look like
// "nothing there" (F11).
async function unreadAnswer(r: Response, what: string): Promise<unknown> {
  if (!r.ok) throw new Error(`${what}: HTTP ${r.status}`);
  try {
    return await r.json();
  } catch {
    throw new Error(`${what}: the answer is not JSON`);
  }
}

// tfetch is fetch plus two records: a failed request goes to the diagnostics buffer (by
// source and route, never the token or the body), and with Debug.logNet every request goes to the
// UI-test debug log (method · path · status · ms).
async function tfetch(url: string, init?: RequestInit): Promise<Response> {
  const method = (init?.method || 'GET').toUpperCase();
  // The diagnostics buffer keeps failed requests (and the first success after them), by
  // origin and route: no userinfo, query or body. See src/diag.
  const route = ApiWatch.route(method, url);
  const origin = ApiWatch.origin(url);
  const t0 = Date.now();
  let backgrounded = AppState?.currentState === 'background' || AppState?.currentState === 'inactive';
  const appStateSub = typeof AppState?.addEventListener === 'function'
    ? AppState.addEventListener('change', next => {
        if (next !== 'active') backgrounded = true;
      })
    : undefined;
  let r: Response;
  try {
    r = await fetch(url, init);
  } catch (e: any) {
    appStateSub?.remove();
    const elapsed = Date.now() - t0;
    const abort = requestAbortKind(init?.signal);
    if (abort !== 'cancelled') {
      const timeoutMs = abort === 'timeout' ? requestTimeoutMs(init?.signal) : undefined;
      const suspended = abort === 'timeout' && backgrounded;
      apiWatch.failed(
        route,
        {
          error: String(e?.message || e),
          reason: suspended ? 'suspended' : (abort ?? 'network'),
          ...(timeoutMs !== undefined ? {timeoutMs} : {}),
        },
        elapsed,
        origin,
      );
    }
    if (Debug.logNet) {
      const path = url.replace(/^https?:\/\/[^/]+/, '').replace(/([?&](?:token|id)=)[^&]*/g, '$1…');
      Debug.record({event: 'net', method, path, error: String(e?.message || e), ms: elapsed});
    }
    throw e;
  }
  appStateSub?.remove();
  noteServerDate(r.headers.get('date')); // keep the server's clock in view (api/clock)
  if (r.ok || (r.status === 304 && (method === 'GET' || method === 'HEAD'))) apiWatch.ok(route, origin);
  else apiWatch.failed(route, {status: r.status}, Date.now() - t0, origin);
  if (Debug.logNet) {
    const path = url.replace(/^https?:\/\/[^/]+/, '').replace(/([?&](?:token|id)=)[^&]*/g, '$1…');
    Debug.record({event: 'net', method, path, status: r.status, ms: Date.now() - t0});
  }
  return r;
}

// ApiError carries the HTTP status so callers can tell an AUTH rejection (401/403 —
// the token was revoked or is wrong → re-pair) from a plain network/offline failure.
export class ApiError extends Error {
  constructor(public status: number, where: string) {
    super(`${where}: HTTP ${status}`);
    this.name = 'ApiError';
  }
  get isAuth(): boolean {
    return this.status === 401 || this.status === 403;
  }
}

/** A pane read explicitly lost authority or its resource disappeared. */
export type PaneReadProblem = 'denied' | 'missing';
export function paneReadProblem(error: unknown): PaneReadProblem | undefined {
  if (!(error instanceof ApiError)) return undefined;
  if (error.isAuth) return 'denied';
  if (error.status === 404) return 'missing';
  return undefined;
}

export class UsageNetworkError extends Error {
  constructor() {
    super('usage request could not reach the server');
    this.name = 'UsageNetworkError';
  }
}

export class UsageResponseError extends Error {
  constructor() {
    super('usage response is not a report');
    this.name = 'UsageResponseError';
  }
}

// isAuthError reports whether a caught error is an auth rejection (revoked/wrong token).
export function isAuthError(e: unknown): boolean {
  return e instanceof ApiError && e.isAuth;
}

/** What a send did, including the server's own words when it refused. */
export type SendResult =
  | {ok: true; pane: PaneResponse | null; delivery?: SendDelivery; command?: string; output?: string}
  | {ok: false; status: number; reason: string; code?: SendFailureCode};

export type SendStatusResult = {
  status: 'confirmed' | 'in_flight' | 'unknown';
  delivery?: SendDelivery;
};

// How long an upload may go quiet before it is given up on. While the body is going out
// the phone gets a progress event every few KB, so twenty seconds of silence means the
// connection is gone. Once the body is out there are no more events — the Mac is reading
// and saving it — so that phase gets its own, longer window.
export const UPLOAD_STALL_MS = 20_000;
export const UPLOAD_ANSWER_MS = 60_000;

// uploadStalled says whether an upload has stopped moving. Split out so the windows can
// be tested without a socket.
export function uploadStalled(now: number, lastMove: number, bodySent: boolean): boolean {
  return now - lastMove > (bodySent ? UPLOAD_ANSWER_MS : UPLOAD_STALL_MS);
}

// Why an upload failed, when it did. `too-large` is the one worth telling apart: the file
// will not fit however many times it is retried, and the fix is a smaller file, not
// another tap. A 413 is the server or whatever proxies for it saying so.
export type UploadFailure = 'too-large' | 'failed';
export type UploadResult = {path: string} | {error: UploadFailure};
export type UploadState = {
  phase: 'preparing' | 'uploading' | 'processing' | 'complete';
  fraction?: number;
  loaded?: number;
  total?: number;
};
export type UploadStateCallback = (state: UploadState) => void;
// Optional phase observation travels with the existing progress callback, preserving
// callers that accept only byte fractions and the upload method's argument order.
export type UploadProgressCallback = ((fraction: number) => void) & {onState?: UploadStateCallback};

// uploadFailureFor maps a status onto the reason shown to the person.
export function uploadFailureFor(status: number): UploadFailure {
  return status === 413 ? 'too-large' : 'failed';
}

export class ConversationReadError extends ApiError {
  constructor(status: number, public association = false) { super(status, 'transcript'); }
}

export class DesktopTranscriptError extends Error {
  constructor(public status: number) { super(`desktop transcript: ${status}`); }
}

function parseInsightsReview(raw: unknown): InsightsReviewReport | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const r = raw as Partial<InsightsReviewReport>;
  if (typeof r.id !== 'string' || !r.id) return undefined;
  return {
    version: typeof r.version === 'number' ? r.version : 1,
    id: r.id,
    generated_at: typeof r.generated_at === 'number' ? r.generated_at : 0,
    days: typeof r.days === 'number' ? r.days : 30,
    ...(typeof r.agent === 'string' && r.agent ? {agent: r.agent} : {}),
    ...(typeof r.project === 'string' && r.project ? {project: r.project} : {}),
    engine: typeof r.engine === 'string' && r.engine ? r.engine : 'deterministic',
    sampled_sessions: typeof r.sampled_sessions === 'number' ? r.sampled_sessions : 0,
    redacted_hits: typeof r.redacted_hits === 'number' ? r.redacted_hits : 0,
    headline: typeof r.headline === 'string' ? r.headline : '',
    strengths: Array.isArray(r.strengths) ? r.strengths : [],
    improvements: Array.isArray(r.improvements) ? r.improvements : [],
    recommendations: Array.isArray(r.recommendations) ? r.recommendations : [],
  };
}

export interface SnoozePushResult {
  ok: boolean;
  status: number;
  snoozeUntil?: number;
  matched?: number;
  unsupported?: boolean;
}

export class GtmuxClient {
  constructor(
    public base: string,
    private token: string,
  ) {}

  private h(): Record<string, string> {
    return {Authorization: `Bearer ${this.token}`, 'X-Gtmux-Client': clientTag()};
  }

  documentRequest(reference: string, session: string, home: string, lang: string): DocumentRequest {
    const target = documentReference(reference);
    if (!target || !session) throw new DocumentError('unpublished');
    return {resolveURL: `${this.base}/api/artifacts/resolve`, headers: this.h(), reference: target.reference,
      session_id: session, home_id: home, name: target.name, lang};
  }

  webPreviewRequest(rawURL: string, lang: string): WebPreviewRequest {
    const target = parseLocalhostPreviewURL(rawURL);
    if (!target) throw new WebPreviewError('invalid');
    const baseMatch = /^https?:\/\/[^/?#]+([^?#]*)/i.exec(this.base);
    const basePath = (baseMatch?.[1] ?? '').replace(/\/+$/, '');
    if (basePath && (!basePath.startsWith('/') || basePath.startsWith('//') || basePath.includes('..') || basePath.includes('\\'))) {
      throw new WebPreviewError('unsupported_route');
    }
    return {
      sessionURL: `${this.base}/api/preview/sessions`,
      baseURL: this.base,
      ...(basePath ? {basePath} : {}),
      headers: this.h(),
      url: target.url,
      title: target.hostPort,
      lang,
    };
  }

  // Unauthenticated reachability check.
  async health(): Promise<boolean> {
    try {
      const r = await tfetch(`${this.base}/api/health`);
      return r.ok;
    } catch {
      return false;
    }
  }

  // The Direct routes this Mac may take, and which one carries it. OWNER only: a guest
  // connection is refused, and its UI never offers this. Each route carries its address,
  // because the round trip that matters is the one THIS device measures — a user on the
  // other side of the world is asking what their own connection costs, and the Mac's
  // figure answers a different question.
  // tasks is what HQ dispatched and whether it is still running (chat-background-tasks).
  // Owner-only at the server: a guest connection gets a 403, which reads here as an empty
  // list, and the caller renders nothing — the same as having no work in flight.
  async tasks(signal?: AbortSignal): Promise<BackgroundTask[]> {
    try {
      const r = await tfetch(`${this.base}/api/tasks`, {headers: this.h(), ...(signal ? {signal} : {})});
      if (!r.ok) return [];
      const raw = await r.json();
      const list = Array.isArray(raw?.tasks) ? raw.tasks : [];
      return list
        .filter((x: any) => x && typeof x.id === 'string')
        .map((x: any) => ({
          id: x.id,
          goal: typeof x.goal === 'string' ? x.goal : '',
          agent: typeof x.agent === 'string' ? x.agent : '',
          pane: typeof x.pane === 'string' ? x.pane : '',
          status: isTaskStatus(x.status) ? x.status : 'gone',
          since: typeof x.since === 'number' ? x.since : 0,
        }));
    } catch {
      return [];
    }
  }

  async sessionFollow(id: string, homeID?: string): Promise<SessionFollowSettings> {
    const r = await tfetch(`${this.base}/api/session-follow?session_id=${encodeURIComponent(id)}${homeID ? `&home_id=${encodeURIComponent(homeID)}` : ''}`, {headers: this.h()});
    if (!r.ok) throw new ApiError(r.status, 'session-follow');
    return r.json();
  }

  async saveSessionFollow(id: string, settings: SessionFollowSettings, homeID?: string): Promise<SessionFollowSettings> {
    const r = await tfetch(`${this.base}/api/session-follow`, {
      method: 'POST', headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify({session_id: id, settings, ...(homeID ? {home_id: homeID} : {})}),
    });
    if (!r.ok) throw new ApiError(r.status, 'session-follow');
    return r.json();
  }

  async routes(): Promise<MacRouteOption[]> {
    const r = await tfetch(`${this.base}/api/routes`, {headers: this.h()});
    if (!r.ok) throw new ApiError(r.status, 'routes');
    const raw = await r.json();
    if (!Array.isArray(raw?.routes)) throw new Error('Invalid route response');
    return raw.routes
      .filter((x: any) => x && typeof x.id === 'string' && typeof x.url === 'string')
      .map((x: any) => ({
        id: x.id,
        name: typeof x.name === 'string' ? x.name : x.id,
        en: typeof x.en === 'string' ? x.en : '',
        zh: typeof x.zh === 'string' ? x.zh : '',
        url: x.url,
        current: !!x.current,
      }));
  }

  /** Move this Mac to another route. Throws on refusal, so the UI can say which. */
  async moveRoute(id: string): Promise<void> {
    const r = await tfetch(`${this.base}/api/routes`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify({route: id}),
    });
    if (!r.ok) throw new ApiError(r.status, 'routes');
  }

  // Where else this Mac answers (its port on each Direct server it may use, the one in use
  // first) and WHICH server carries it now, as a place in both languages. Empty on
  // anything unexpected — an older Mac has no such endpoint, and a phone that cannot learn
  // the list simply keeps the address it has.
  async addresses(): Promise<{addresses: string[]; server?: MacRoute}> {
    try {
      const r = await tfetch(`${this.base}/api/addresses`, {headers: this.h()});
      if (!r.ok) return {addresses: []};
      const raw = await r.json();
      const list = Array.isArray(raw?.addresses) ? raw.addresses : [];
      const addresses = list.filter((a: unknown) => typeof a === 'string');
      const s = raw?.server;
      const server =
        s && typeof s.id === 'string' && s.id
          ? {id: s.id, en: typeof s.en === 'string' ? s.en : '', zh: typeof s.zh === 'string' ? s.zh : ''}
          : undefined;
      return {addresses, server};
    } catch {
      return {addresses: []};
    }
  }

  async participantProfile(target: {id?: string; session_id?: string; home_id?: string; at?: string}, signal?: AbortSignal): Promise<ParticipantProfile> {
    const query = Object.entries(target).filter(([, v]) => v).map(([k, v]) => `${k}=${encodeURIComponent(v!)}`).join('&');
    const r = await tfetch(`${this.base}/api/participant-profile?${query}`, {headers: this.h(), signal});
    if (!r.ok) throw new ApiError(r.status, 'participant-profile');
    const value = await r.json();
    if (typeof value?.agent !== 'string' || typeof value?.name !== 'string' || !Array.isArray(value?.facts)) throw new Error('Invalid participant profile');
    return {...value, facts: value.facts.slice(0, 32).filter((f: any) => typeof f?.key === 'string' && typeof f?.value === 'string' && typeof f?.source === 'string'),
      execution_chain: Array.isArray(value.execution_chain) ? value.execution_chain.slice(0, 8).filter((p: any) => typeof p?.name === 'string').map((p: any) => ({name: p.name, path: typeof p.path === 'string' ? p.path : undefined, arguments: Array.isArray(p.arguments) ? p.arguments.filter((a: unknown) => typeof a === 'string').slice(0, 16) : []})) : [],
    };
  }

  async agents(signal?: AbortSignal): Promise<Agent[]> {
    const r = await tfetch(`${this.base}/api/agents`, {headers: this.h(), ...(signal ? {signal} : {})});
    if (!r.ok) throw new ApiError(r.status, 'agents');
    const raw = await r.json();
    if (!Array.isArray(raw)) throw new Error('agents response is not a list');
    return raw.map(toAgent);
  }

  // panes reads EVERY tmux pane (GET /api/panes, tiered-pane-control) — the superset
  // of agents, for the pane browser + the Detail neighbor strip. It throws when it could
  // not read the list (ApiError on a non-OK, an older server's 503 included; an Error on a
  // body that is not a list), so a caller can tell a failed read from a Mac with no tmux
  // panes. It used to return [] for both, and the browser said "No tmux panes" on a
  // failed read (%12, 2026-10-06). Both callers catch it.
  async panes(signal?: AbortSignal): Promise<PaneRow[]> {
    const r = await tfetch(`${this.base}/api/panes`, {headers: this.h(), ...(signal ? {signal} : {})});
    if (!r.ok) throw new ApiError(r.status, 'panes');
    const raw = await r.json().catch(() => null);
    if (!Array.isArray(raw)) throw new Error('panes: the answer is not a list');
    return raw as PaneRow[];
  }

  // share reads the caller's own scope (GET /api/share): `all:true` ⇒ owner (full),
  // else a guest scoped to view_panes/panes. Used to decide guest-vs-owner UI. Throws
  // ApiError on a non-OK (an auth rejection surfaces like any other authed call).
  async share(): Promise<ShareCapability> {
    const r = await tfetch(`${this.base}/api/share`, {headers: this.h()});
    if (!r.ok) throw new ApiError(r.status, 'share');
    const j = await r.json().catch(() => null);
    return {
      input: !!j?.input,
      all: !!j?.all,
      stale: !!j?.stale,
      panes: Array.isArray(j?.panes) ? j.panes : [],
      view_panes: Array.isArray(j?.view_panes) ? j.view_panes : [],
    };
  }

  // id is a pane id like "%12"; encodeURIComponent turns "%" into "%25".
  async pane(id: string, signal?: AbortSignal): Promise<PaneResponse> {
    const r = await tfetch(
      `${this.base}/api/pane?id=${encodeURIComponent(id)}`,
      {headers: this.h(), ...(signal ? {signal} : {})},
    );
    if (!r.ok) throw new ApiError(r.status, 'pane');
    return r.json();
  }

  async inputCapabilities(id: string, version?: number, boot?: string): Promise<InputCapabilities | null> {
    const r = await tfetch(`${this.base}/api/input-capabilities?id=${encodeURIComponent(id)}${version ? `&catalog_version=${version}&catalog_boot=${encodeURIComponent(boot ?? "")}` : ''}`, {headers: this.h()});
    if (r.status === 404 || r.status === 503) return null;
    if (!r.ok) throw new ApiError(r.status, 'input-capabilities');
    return parseInputCapabilities(await r.json());
  }

  async restorePreview(): Promise<RestoreSnapshot> {
    const r = await tfetch(`${this.base}/api/restore`, {headers: this.h()});
    if (!r.ok) throw new RestoreError(r.status === 404 || r.status === 501 ? 'unsupported' : r.status === 403 ? 'owner_only' : 'unavailable', r.status);
    return parseRestoreSnapshot(await r.json());
  }

  async restoreStatus(id: string): Promise<RestoreJob> {
    const r = await tfetch(`${this.base}/api/restore/job?id=${encodeURIComponent(id)}`, {headers: this.h()});
    if (!r.ok) throw new RestoreError(r.status === 404 ? 'not_found' : 'unavailable', r.status);
    const job = parseRestoreJob(await r.json());
    if (job.id !== id) throw new RestoreError('invalid_response');
    return job;
  }

  async restoreStart(id: string, revision: string): Promise<RestoreJob> {
    const controller = new AbortController();
    const timeout = setTimeout(() => abortAtDeadline(controller, 15000), 15000);
    try {
      const r = await tfetch(`${this.base}/api/restore`, {method: 'POST', signal: controller.signal, headers: {...this.h(), 'Content-Type': 'application/json'}, body: JSON.stringify({request_id: id, revision})});
      const j = await r.json().catch(() => null);
      if (!r.ok) throw new RestoreError(j?.code || 'unavailable', r.status);
      const job = parseRestoreJob(j);
      if (job.id !== id || job.revision !== revision) throw new RestoreError('uncertain');
      return job;
    } catch (e) {if (e instanceof RestoreError) throw e; throw new RestoreError('uncertain');}
    finally {clearTimeout(timeout);}
  }

  // Explicit retries reuse requestID. No automatic network retry of a mutation.
  async createSession(name: string, requestID: string): Promise<SessionCreated> {
    const controller = new AbortController();
    const timeout = setTimeout(() => abortAtDeadline(controller, 15000), 15000);
    let r: Response;
    let j: any;
    try {
      r = await tfetch(`${this.base}/api/sessions`, {method: 'POST', signal: controller.signal, headers: {...this.h(), 'Content-Type': 'application/json'}, body: JSON.stringify({name, request_id: requestID})});
      j = await r.json().catch(() => null);
    } catch { throw new SessionCreateError(0, 'uncertain'); }
    finally { clearTimeout(timeout); }
    if (!r.ok) {
      const code = r.status === 404 || r.status === 405 || r.status === 501 ? 'unsupported' : r.status === 401 ? 'unauthorized' : r.status === 403 ? 'owner_only' : j?.code || 'create_failed';
      throw new SessionCreateError(r.status, code);
    }
    if (!j || typeof j.session !== 'string' || !j.session || typeof j.pane_id !== 'string' || !/^%\d+$/.test(j.pane_id) || typeof j.loc !== 'string' || typeof j.window !== 'string' || typeof j.pane !== 'string') {
      throw new SessionCreateError(0, 'uncertain');
    }
    return j as SessionCreated;
  }

  async focus(id: string): Promise<boolean> {
    const r = await tfetch(`${this.base}/api/focus?id=${encodeURIComponent(id)}`, {
      method: 'POST',
      headers: this.h(),
    });
    return r.ok;
  }

  // setReviewFlag mutates host-persisted human review/unread flags (`POST /api/review-flag`).
  // Older servers return 404/405; returns false cleanly without throwing unhandled errors.
  async setReviewFlag(
    pane: string | null,
    action: 'mark' | 'clear' | 'auto_clear' | 'clear_all',
  ): Promise<boolean> {
    try {
      const body: Record<string, string> = {action};
      if (pane) body.pane = pane;
      const r = await tfetch(`${this.base}/api/review-flag`, {
        method: 'POST',
        headers: {...this.h(), 'Content-Type': 'application/json'},
        body: JSON.stringify(body),
      });
      if (r.status === 404 || r.status === 405) return false;
      return r.ok;
    } catch {
      return false;
    }
  }

  // options returns a waiting pane's interactive 1/2/3 choice block (parsed by the
  // SAME Go parser the menu-bar uses), for the approval card. [] when none parse.
  async options(id: string, signal?: AbortSignal): Promise<ReplyOption[]> {
    const r = await tfetch(`${this.base}/api/options?id=${encodeURIComponent(id)}`, {
      headers: this.h(), ...(signal ? {signal} : {}),
    });
    if (!r.ok) return [];
    const j = await r.json().catch(() => null);
    return Array.isArray(j?.options) ? j.options : [];
  }

  async interaction(id: string, signal?: AbortSignal): Promise<PaneInteraction> {
    const r = await tfetch(`${this.base}/api/interaction?id=${encodeURIComponent(id)}`, {headers: this.h(), ...(signal ? {signal} : {})});
    if (r.status === 404 || r.status === 501) {
      const error = await r.json().catch(() => null);
      if (error?.error === 'pane not found') throw new Error('Pane not found');
      return {text: '', options: await this.options(id, signal), awaiting_reply: false, truncated: false, unavailable: true};
    }
    if (!r.ok) throw new Error('Current prompt unavailable');
    const j = await r.json();
    if (typeof j?.text !== 'string' || !Array.isArray(j.options) || !j.options.every((o: ReplyOption) => Number.isInteger(o?.n) && o.n >= 1 && o.n <= 9 && typeof o.label === 'string') || typeof j.awaiting_reply !== 'boolean' || typeof j.truncated !== 'boolean') throw new Error('Invalid current prompt');
    return j as PaneInteraction;
  }

  // enrollMint mints a short-lived single-use pairing code (for handing this paired
  // server off to a computer browser via `${base}/#c=<code>`). null on failure.
  async enrollMint(): Promise<string | null> {
    const r = await tfetch(`${this.base}/api/enroll/mint`, {method: 'POST', headers: this.h()});
    if (!r.ok) return null;
    const j = await r.json().catch(() => null);
    return typeof j?.enrollCode === 'string' ? j.enrollCode : null;
  }

  // theme returns the host terminal's resolved appearance (colors + font) so the
  // pane mirror matches the user's real terminal. null on failure.
  async theme(): Promise<TermTheme | null> {
    try {
      const r = await tfetch(`${this.base}/api/theme`, {headers: this.h()});
      if (!r.ok) return null;
      return r.json().catch(() => null);
    } catch {
      return null;
    }
  }

  // diff fetches a unified `git diff` of the pane's cwd ("what the agent changed").
  // Empty string when the cwd isn't a git repo.
  async diff(id: string): Promise<string> {
    const r = await tfetch(`${this.base}/api/diff?id=${encodeURIComponent(id)}`, {headers: this.h()});
    if (!r.ok) throw new Error(`diff: HTTP ${r.status}`);
    const j = await r.json();
    return typeof j?.diff === 'string' ? j.diff : '';
  }

  // transcript fetches the pane's parsed chat history (prompt → collapsed steps →
  // final response). Empty when the pane has no resumable session / no agent log.
  //
  // `dropped` is how many OLDER turns the server left out to keep the payload within a
  // size the phone can hold (transcript-render-bounds) — it rides a response HEADER, so
  // the body stays the plain turn array. Surfaced so the view can say the history is
  // truncated instead of showing part of a conversation as the whole one.
  //
  // `reset` rides headers the same way, and says the opposite thing: nothing was dropped,
  // the conversation was STARTED OVER (`/clear`, `/new`, `gtmux hq --rotate`) and what
  // came before it is in a session log this endpoint never reads. Without it a cleared
  // history is indistinguishable from a broken one.
  // `etag` makes this a conditional request. The chat view polls while it is open — a
  // pane whose status is stuck can never refresh any other way, which is how a reader
  // was left looking at five-hour-old history — and re-sending half a megabyte of
  // unchanged turns every few seconds is a cost the phone pays on cellular. Passing the
  // validator back turns the unchanged case into a 304 with no body, reported as
  // `unchanged: true` so the caller keeps what it already has.
  async transcript(
    id: string,
    etag?: string,
    /** How many earlier sessions to stitch in front of the current one (HQ only). */
    earlier = 0,
    signal?: AbortSignal,
    recent = false,
    observation = false,
  ): Promise<{turns: TranscriptTurn[]; dropped: number; reset?: SessionReset; etag?: string; unchanged?: boolean; earlierAvailable?: boolean; readOnlyHistory?: boolean}> {
    const headers = etag ? {...this.h(), 'If-None-Match': etag} : this.h();
    const q = (earlier > 0 ? `&earlier=${earlier}` : '') + (recent ? '&recent=1' : '');
    const r = await tfetch(`${this.base}/api/transcript?id=${encodeURIComponent(id)}${q}&context=1${observation ? '&observation=1' : ''}`, {headers, ...(signal ? {signal} : {})});
    // The chain's "one more exists" fact rides every response, the 304 included, so a
    // quiet conversation never loses its way back.
    const readOnlyHistory = r.headers?.get?.('X-Gtmux-Conversation-State') === 'last-known';
    const earlierAvailable = r.headers?.get?.('X-Gtmux-Earlier-Available') === '1';
    if (r.status === 304) return {turns: [], dropped: 0, etag, unchanged: true, readOnlyHistory, ...(earlierAvailable ? {earlierAvailable} : {})};
    if (r.status === 409 || r.status === 503) {
      const failure = await r.json().catch(() => null);
      throw new ConversationReadError(r.status, r.status === 409 && failure?.code === 'conversation-unassociated');
    }
    if (r.status >= 500 || r.status === 401 || r.status === 403) throw new ApiError(r.status, 'transcript');
    if (!r.ok) return {turns: [], dropped: 0};
    const j = await r.json().catch(() => null);
    if (!Array.isArray(j)) return {turns: [], dropped: 0};
    const dropped = parseInt(r.headers?.get?.('X-Gtmux-Turns-Dropped') ?? '', 10);
    const kind = r.headers?.get?.('X-Gtmux-Session-Reset') ?? '';
    const resetID = r.headers?.get?.('X-Gtmux-Session-Reset-ID');
    // The clock is optional: a kind with no usable timestamp is still worth saying, so
    // `at` falls back to 0 and the view drops the time from the phrase rather than the
    // phrase itself.
    const at = parseInt(r.headers?.get?.('X-Gtmux-Session-Reset-At') ?? '', 10);
    return {
      turns: Array.isArray(j) ? j : [],
      readOnlyHistory,
      dropped: Number.isFinite(dropped) && dropped > 0 ? dropped : 0,
      reset: kind === 'clear' || kind === 'new' ? {kind, at: Number.isFinite(at) && at > 0 ? at : 0, ...(resetID ? {id: resetID} : {})} : undefined,
      etag: r.headers?.get?.('ETag') ?? undefined,
      ...(earlierAvailable ? {earlierAvailable} : {}),
    };
  }

  async traceHistory(agent: {pane_id?: string; session_id?: string; home_id?: string; observed_conversation?: ConversationObservation}, before: string, signal?: AbortSignal): Promise<TranscriptTurn[]> {
    const path = agent.pane_id?.startsWith('%')
      ? `/api/transcript?id=${encodeURIComponent(agent.pane_id)}`
      : `/api/session/transcript?session_id=${encodeURIComponent(agent.session_id || '')}&home_id=${encodeURIComponent(agent.home_id || '')}`;
    const r = await tfetch(`${this.base}${path}&context=1&before=${encodeURIComponent(before)}${agent.observed_conversation && agent.pane_id?.startsWith('%') ? '&observation=1' : ''}`, {headers: this.h(), signal});
    if (!r.ok || r.headers?.get?.('X-Gtmux-History-Page') !== '1') throw new ApiError(r.status, 'trace-history');
    const turns = await r.json();
    if (!Array.isArray(turns) || !turns.length) throw new Error('Empty history page');
    return turns;
  }

  async toolInput(session: string, home: string, ref: string, signal?: AbortSignal): Promise<TranscriptStep> {
    const r = await tfetch(`${this.base}/api/tool-input?session_id=${encodeURIComponent(session)}&home_id=${encodeURIComponent(home)}&ref=${encodeURIComponent(ref)}`, {headers: this.h(), signal});
    if (!r.ok) throw new ApiError(r.status, 'tool-input');
    const value = await r.json();
    if (value && value.input === undefined) value.input = '';
    if (!value || typeof value.input !== 'string' || value.input_ref !== ref || value.details_truncated) throw new Error('Incomplete tool input');
    return value;
  }

  async desktopTranscript(id: string, etag?: string, signal?: AbortSignal, homeID?: string): Promise<{turns: TranscriptTurn[]; dropped: number; etag?: string; unchanged?: boolean}> {
    const headers = etag ? {...this.h(), 'If-None-Match': etag} : this.h();
    const r = await tfetch(`${this.base}/api/session/transcript?session_id=${encodeURIComponent(id)}${homeID ? `&home_id=${encodeURIComponent(homeID)}` : ''}&context=1`, {headers, signal});
    if (r.status === 304) return {turns: [], dropped: 0, etag, unchanged: true};
    if (!r.ok) throw new DesktopTranscriptError(r.status);
    const turns = await r.json();
    if (!Array.isArray(turns)) throw new DesktopTranscriptError(500);
    const dropped = Number(r.headers?.get?.('X-Gtmux-Turns-Dropped') ?? 0);
    return {turns, dropped: Number.isFinite(dropped) && dropped > 0 ? dropped : 0, etag: r.headers?.get?.('ETag') ?? undefined};
  }

  // digest: the fleet's cognitive digest (GET /api/digest) — one row per agent
  // with goal/last/ask + state, the gtmux HQ command center's situational-
  // awareness source. Transient failures throw so callers retain their snapshot.
  // serverMode: read the lid-closed keep-awake state (owner scope only; a guest
  // token gets 403 and sees nothing, by design — this is a machine-level control).
  async serverMode(signal?: AbortSignal): Promise<ServerMode | null> {
    const r = await tfetch(`${this.base}/api/awake`, {headers: this.h(), signal});
    if (!r.ok) return null;
    return (await r.json().catch(() => null)) as ServerMode | null;
  }

  async remotes(signal?: AbortSignal): Promise<RemotesListResponse | null> {
    const r = await tfetch(`${this.base}/api/remotes`, {headers: this.h(), signal});
    if (!r.ok) return null;
    return (await r.json().catch(() => null)) as RemotesListResponse | null;
  }

  async mintRemoteEnrollCode(
    remoteId: string,
    signal?: AbortSignal,
  ): Promise<{enrollCode: string; expiresInSec?: number} | null> {
    const r = await tfetch(`${this.base}/api/remote/${encodeURIComponent(remoteId)}/api/enroll/mint`, {
      method: 'POST',
      headers: this.h(),
      signal,
    });
    if (!r.ok) return null;
    const j = (await r.json().catch(() => null)) as {enrollCode?: string; expiresInSec?: number} | null;
    if (!j || typeof j.enrollCode !== 'string' || !j.enrollCode) return null;
    return {enrollCode: j.enrollCode, expiresInSec: j.expiresInSec};
  }

  // serverModeOff: kept as a capability, deliberately NOT wired to any UI (2026-07-31).
  // Turning it off remotely raises nothing on the Mac (the server writes an
  // unprivileged stand-down marker; a 200 means the request was written, not that sleep
  // is back). The phone's job here is to SHOW the state: turning it back ON needs an
  // authorization typed at the Mac, and a switch that could only turn it off was judged
  // worse than none (MOBILE §18). The method stays because "de-escalation is always
  // possible from anywhere" is a safety invariant, and a future surface may need it.
  async serverModeOff(): Promise<boolean> {
    const r = await tfetch(`${this.base}/api/awake`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify({on: false}),
    });
    return r.ok;
  }

  async digest(signal?: AbortSignal): Promise<DigestRow[]> {
    const r = await tfetch(`${this.base}/api/digest`, {headers: this.h(), ...(signal ? {signal} : {})});
    if (r.status >= 500) throw new ApiError(r.status, 'digest');
    if (!r.ok) return [];
    const j = await r.json().catch(() => null);
    return Array.isArray(j) ? j : [];
  }

  // A 404/501 list means an older server; transport/auth failures never mean an empty workspace.
  async hqWorkspace(signal?: AbortSignal): Promise<HQWorkspace | null> {
    const r = await tfetch(`${this.base}/api/hq/workspace`, {headers: this.h(), ...(signal ? {signal} : {})});
    if (r.status === 404 || r.status === 501) return null;
    if (!r.ok) throw new ApiError(r.status, 'hq/workspace');
    const j = await unreadAnswer(r, 'hq/workspace') as HQWorkspace | null;
    if (j?.schema !== 1 || !Array.isArray(j.matters) || !j.overview || !Array.isArray(j.overview.needs_input) || !Array.isArray(j.overview.following) || !Array.isArray(j.overview.recent)) throw new Error('Invalid HQ workspace');
    return j;
  }

  async hqMatter(id: string, before = 0, signal?: AbortSignal): Promise<HQMatterDetail> {
    const q = `matter=${encodeURIComponent(id)}` + (before ? `&before=${before}` : '');
    const r = await tfetch(`${this.base}/api/hq/workspace?${q}`, {headers: this.h(), ...(signal ? {signal} : {})});
    if (!r.ok) throw new ApiError(r.status, 'hq/workspace');
    const j = await unreadAnswer(r, 'hq/workspace') as HQMatterDetail | null;
    if (j?.schema !== 1 || j.matter?.id !== id || !Array.isArray(j.messages)) throw new Error('Invalid HQ matter');
    return j;
  }

  async hqProposals(all = false, signal?: AbortSignal): Promise<HQProposalsResponse> {
    const q = all ? '?all=1' : '';
    const r = await tfetch(`${this.base}/api/hq/proposals${q}`, {headers: this.h(), ...(signal ? {signal} : {})});
    if (definitelyNone(r)) return {proposals: []};
    const j = await unreadAnswer(r, 'hq/proposals');
    if (!j || typeof j !== 'object') return {proposals: []};
    const p = j as Partial<HQProposalsResponse>;
    return {
      proposals: Array.isArray(p.proposals) ? p.proposals : [],
      ...(Array.isArray(p.advice_stats) ? {advice_stats: p.advice_stats} : {}),
      ...(p.presence && typeof p.presence === 'object' ? {presence: p.presence} : {}),
    };
  }

  async hqProposalAct(req: HQProposalActRequest, signal?: AbortSignal): Promise<HQProposalActResponse> {
    const r = await tfetch(`${this.base}/api/hq/proposals/act`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify(req),
      ...(signal ? {signal} : {}),
    });
    if (!r.ok) throw new ApiError(r.status, 'hq/proposals/act');
    const j = await unreadAnswer(r, 'hq/proposals/act') as HQProposalActResponse | null;
    if (!j || typeof j !== 'object' || !j.proposal) throw new Error('Invalid HQ proposal action response');
    return j;
  }

  private normalizeCalibrationSnapshot(raw: unknown): HQCalibrationSnapshot {
    const obj = raw && typeof raw === 'object' ? (raw as Partial<HQCalibrationSnapshot>) : {};
    const tally = obj.tally && typeof obj.tally === 'object' ? obj.tally : undefined;
    return {
      window_days: typeof obj.window_days === 'number' && obj.window_days > 0 ? obj.window_days : 30,
      tally: {
        ...(typeof tally?.sinceSec === 'number' ? {sinceSec: tally.sinceSec} : {}),
        given: typeof tally?.given === 'number' ? tally.given : 0,
        taken: typeof tally?.taken === 'number' ? tally.taken : 0,
        declined: typeof tally?.declined === 'number' ? tally.declined : 0,
        moot: typeof tally?.moot === 'number' ? tally.moot : 0,
        open: typeof tally?.open === 'number' ? tally.open : 0,
        ...(typeof tally?.omissions === 'number' ? {omissions: tally.omissions} : {}),
      },
      categories: Array.isArray(obj.categories) ? obj.categories : [],
      recent_feedback: Array.isArray(obj.recent_feedback) ? obj.recent_feedback : [],
      ...(obj.overrides && typeof obj.overrides === 'object' ? {overrides: obj.overrides} : {}),
      ...(typeof obj.expired_stale === 'number' ? {expired_stale: obj.expired_stale} : {}),
    };
  }

  async hqCalibration(signal?: AbortSignal): Promise<HQCalibrationSnapshot> {
    const r = await tfetch(`${this.base}/api/hq/calibration`, {headers: this.h(), ...(signal ? {signal} : {})});
    if (!r.ok) throw new ApiError(r.status, 'hq/calibration');
    const j = await unreadAnswer(r, 'hq/calibration');
    return this.normalizeCalibrationSnapshot(j);
  }

  async hqCalibrationOverride(
    req: HQCalibrationOverrideRequest,
    signal?: AbortSignal,
  ): Promise<HQCalibrationSnapshot> {
    const r = await tfetch(`${this.base}/api/hq/calibration/override`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify(req),
      ...(signal ? {signal} : {}),
    });
    if (!r.ok) throw new ApiError(r.status, 'hq/calibration/override');
    const j = await unreadAnswer(r, 'hq/calibration/override');
    return this.normalizeCalibrationSnapshot(j);
  }

  async hqCalibrationOmission(
    req: HQCalibrationOmissionRequest,
    signal?: AbortSignal,
  ): Promise<HQCalibrationOmissionResponse> {
    const r = await tfetch(`${this.base}/api/hq/calibration/omission`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify(req),
      ...(signal ? {signal} : {}),
    });
    if (!r.ok) throw new ApiError(r.status, 'hq/calibration/omission');
    const j = await unreadAnswer(r, 'hq/calibration/omission') as Partial<HQCalibrationOmissionResponse> | null;
    if (!j || typeof j !== 'object' || typeof j.id !== 'string') {
      throw new Error('Invalid HQ calibration omission response');
    }
    return {
      id: j.id,
      snapshot: this.normalizeCalibrationSnapshot(j.snapshot),
    };
  }

  // hqBoard: the supervisor's own situation board (GET /api/hq/board). A board that
  // does not exist, a serve too old to have the endpoint (404), or a refusal (401/403)
  // is {exists: false}.
  // Any other failure THROWS (unreadAnswer): it says nothing about the board, and
  // reading it as "no board" made the HQ page drop its entry on every 502 or restart
  // (%6, F11, 2026-10-06). The page's catch keeps what it last read.
  async hqBoard(signal?: AbortSignal): Promise<HQBoard> {
    const r = await tfetch(`${this.base}/api/hq/board`, {headers: this.h(), ...(signal ? {signal} : {})});
    if (definitelyNone(r)) return {exists: false};
    const j = await unreadAnswer(r, 'hq/board');
    return normalizeHQBoard(j);
  }

  // hqEvents: the fleet's recent history at a severity floor (GET /api/hq/events),
  // newest first. Transient failures throw; an unreachable ledger is not an empty one.
  //
  // `acts` asks for just what the SUPERVISION did. The core applies it BEFORE the cap,
  // which is the whole point: on a real machine 200 records span under four hours and
  // carry a handful of acts, because wake deliveries dominate the feed. A core that
  // predates the parameter ignores it and returns the mixed feed, which is why the
  // caller still filters (hqActsModel.isSupervisorAct) rather than trusting the narrowing.
  async hqEvents(severity = 'notable', limit = 40, acts = false, signal?: AbortSignal): Promise<HQEvent[]> {
    const q = `severity=${encodeURIComponent(severity)}&limit=${limit}` + (acts ? '&acts=1' : '');
    const r = await tfetch(`${this.base}/api/hq/events?${q}`, {headers: this.h(), ...(signal ? {signal} : {})});
    if (r.status >= 500) throw new ApiError(r.status, 'hqEvents');
    if (!r.ok) return [];
    const j = await r.json().catch(() => null);
    return Array.isArray(j) ? j : [];
  }

  // hqKnowledge: the knowledge index (GET /api/hq/knowledge). An older serve (404) or a
  // refusal (401/403, a guest) reads as an EMPTY base, the same shape a Mac with no HQ home returns. Any other
  // failure throws (see hqBoard): an empty base drops the HQ page's entry, and a 502
  // is not evidence that the base is empty.
  private kbCache?: {etag: string; value: KnowledgeIndex};

  async hqKnowledge(signal?: AbortSignal): Promise<KnowledgeIndex> {
    const empty: KnowledgeIndex = {entries: [], topics: [], promotions: {pending: 0}, candidates: {pending: 0}};
    const headers = this.kbCache ? {...this.h(), 'If-None-Match': this.kbCache.etag} : this.h();
    const r = await tfetch(`${this.base}/api/hq/knowledge`, {headers, ...(signal ? {signal} : {})});
    if (r.status === 304 && this.kbCache) return this.kbCache.value;
    if (definitelyNone(r)) {
      this.kbCache = undefined;
      return empty;
    }
    const j = await unreadAnswer(r, 'hq/knowledge');
    if (!j || typeof j !== 'object') return empty;
    const k = j as Partial<KnowledgeIndex>;
    const value: KnowledgeIndex = {
      entries: Array.isArray(k.entries) ? k.entries : [],
      topics: Array.isArray(k.topics) ? k.topics : [],
      promotions: k.promotions ?? {pending: 0},
      candidates: k.candidates ?? {pending: 0},
      ...(Array.isArray(k.candidate_items) ? {candidate_items: k.candidate_items} : {}),
    };
    const etag = r.headers?.get?.('ETag') || r.headers?.get?.('etag') || '';
    if (etag) this.kbCache = {etag, value};
    return value;
  }

  // hqKnowledgeSearch queries GET /api/hq/knowledge?q=... so full-text body matches
  // supplement instant client-side index filtering.
  async hqKnowledgeSearch(q: string, signal?: AbortSignal): Promise<KnowledgeEntry[]> {
    const trimmed = q.trim();
    if (!trimmed) return [];
    const r = await tfetch(`${this.base}/api/hq/knowledge?q=${encodeURIComponent(trimmed)}`, {
      headers: this.h(),
      ...(signal ? {signal} : {}),
    });
    if (definitelyNone(r)) return [];
    const j = await unreadAnswer(r, 'hq/knowledge?q');
    if (!j || typeof j !== 'object') return [];
    const k = j as Partial<KnowledgeIndex>;
    return Array.isArray(k.entries) ? k.entries : [];
  }

  // hqKnowledgeEntry: one entry with its body. null when it is gone (retired entries
  // leave the live set by design) or unreachable. Pass {reveal: false} to fetch a masked
  // sensitive record without decrypting on the server, then {reveal: true} on explicit reveal.
  async hqKnowledgeEntry(id: string, signal?: AbortSignal, opts?: {reveal?: boolean}): Promise<KnowledgeEntry | null> {
    const revealQuery = opts?.reveal === false ? '&reveal=0' : opts?.reveal === true ? '&reveal=1' : '';
    const r = await tfetch(`${this.base}/api/hq/knowledge/entry?id=${encodeURIComponent(id)}${revealQuery}`, {headers: this.h(), ...(signal ? {signal} : {})});
    if (!r.ok) return null;
    const j = await r.json().catch(() => null);
    return j && typeof j === 'object' ? (j as KnowledgeEntry) : null;
  }

  // hqKnowledgeHealth: owner-only carrier sync, rule budgets, lint summary, and vault status.
  async hqKnowledgeHealth(signal?: AbortSignal): Promise<KnowledgeHealth | null> {
    const r = await tfetch(`${this.base}/api/hq/knowledge/health`, {headers: this.h(), ...(signal ? {signal} : {})});
    if (!r.ok) return null;
    const j = await r.json().catch(() => null);
    return j && typeof j === 'object' ? (j as KnowledgeHealth) : null;
  }

  // hqKnowledgeAct: closed governance verbs on /api/hq/knowledge/act. Returns the server's
  // own refusal text on failure so callers see why a ledger rule refused the mutation.
  async hqKnowledgeAct(act: KnowledgeAct): Promise<{ok: true} | {ok: false; error: string}> {
    const r = await tfetch(`${this.base}/api/hq/knowledge/act`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify(act),
    });
    if (r.ok) return {ok: true};
    const j = await r.json().catch(() => null);
    const msg = j && typeof j === 'object' && typeof (j as {error?: string}).error === 'string'
      ? (j as {error: string}).error
      : `request failed (${r.status})`;
    return {ok: false, error: msg};
  }

  // hqKnowledgeCapture: queues a concise lesson note via POST /api/hq/knowledge/capture.
  async hqKnowledgeCapture(topic: string, lesson: string): Promise<{ok: true; key?: string; topic?: string} | {ok: false; error: string}> {
    const r = await tfetch(`${this.base}/api/hq/knowledge/capture`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify({topic, lesson}),
    });
    const j = await r.json().catch(() => null);
    if (r.ok) {
      const obj = j && typeof j === 'object'
        ? (j as {key?: string; topic?: string; candidate?: {key?: string; topic?: string}})
        : {};
      const cand = obj.candidate && typeof obj.candidate === 'object' ? obj.candidate : obj;
      return {ok: true, key: cand.key, topic: cand.topic};
    }
    const msg = j && typeof j === 'object' && typeof (j as {error?: string}).error === 'string'
      ? (j as {error: string}).error
      : `request failed (${r.status})`;
    return {ok: false, error: msg};
  }

  // hqKnowledgeRevise: optimistic CAS in-place edit via POST /api/hq/knowledge/revise.
  async hqKnowledgeRevise(req: KnowledgeReviseRequest): Promise<KnowledgeReviseResult> {
    const r = await tfetch(`${this.base}/api/hq/knowledge/revise`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify(req),
    });
    const j = await r.json().catch(() => null);
    if (r.ok) {
      const obj = j && typeof j === 'object' ? (j as {proposal_id?: string; pending_carriers?: string[]}) : {};
      return {ok: true, proposal_id: obj.proposal_id, pending_carriers: obj.pending_carriers};
    }
    const msg = j && typeof j === 'object' && typeof (j as {error?: string}).error === 'string'
      ? (j as {error: string}).error
      : `request failed (${r.status})`;
    return {ok: false, error: msg, conflict: r.status === 409};
  }

  // hqKnowledgeHistory: read-only revision lineage via GET /api/hq/knowledge/history.
  async hqKnowledgeHistory(id: string, signal?: AbortSignal, opts?: {reveal?: boolean}): Promise<KnowledgeRevisionRow[]> {
    const revealQuery = opts?.reveal ? '&reveal=1' : '&reveal=0';
    const r = await tfetch(`${this.base}/api/hq/knowledge/history?id=${encodeURIComponent(id)}${revealQuery}`, {
      headers: this.h(),
      ...(signal ? {signal} : {}),
    });
    if (!r.ok) return [];
    const j = await r.json().catch(() => null);
    if (j && typeof j === 'object' && Array.isArray((j as KnowledgeHistoryPayload).revisions)) {
      return (j as KnowledgeHistoryPayload).revisions;
    }
    return [];
  }

  // host: what this Mac is (GET /api/host, owner-only) for the server details. It says
  // WHY there is nothing to show, since the screen says it to the reader: an older gtmux
  // without the endpoint (404), a share link (403), a credential the Mac no longer accepts
  // (401: pair again), or no answer at all.
  async host(): Promise<HostAnswer> {
    try {
      const r = await tfetch(`${this.base}/api/host`, {headers: this.h()});
      if (r.status === 404) return {ok: false, why: 'old'};
      if (r.status === 401) return {ok: false, why: 'auth'};
      if (r.status === 403) return {ok: false, why: 'guest'};
      const j = await unreadAnswer(r, 'host');
      if (!j || typeof j !== 'object' || typeof (j as HostInfo).hostname !== 'string') return {ok: false, why: 'unreachable'};
      return {ok: true, info: j as HostInfo};
    } catch {
      return {ok: false, why: 'unreachable'};
    }
  }

  // usage: token accounting + real subscription-window limits (GET /api/usage) —
  // HQ shows the week/plan % in its status strip. null when the serve has no such
  // endpoint (404); failures and refusals throw so callers retain the last good
  // reading instead of showing an empty or zero report.
  async usage(signal?: AbortSignal): Promise<UsageReport | null> {
    let r: Response;
    try {
      r = await tfetch(`${this.base}/api/usage`, {headers: this.h(), ...(signal ? {signal} : {})});
    } catch {
      throw new UsageNetworkError();
    }
    if (r.status === 404) return null;
    if (!r.ok) throw new ApiError(r.status, 'usage');
    const answer = await r.json().catch(() => null);
    // Older/fake servers can return a thin limits/resource report. Go also
    // marshals nil slices as null. Reject an unrelated or malformed body, but
    // do not turn a valid partial report into a failed read.
    if (!answer || typeof answer !== 'object' ||
      !('sessions' in answer || 'types' in answer || 'limits' in answer || 'resource' in answer || 'history' in answer) ||
      ((answer as UsageReport).sessions != null && !Array.isArray((answer as UsageReport).sessions)) ||
      ((answer as UsageReport).types != null && !Array.isArray((answer as UsageReport).types))) throw new UsageResponseError();
    return answer as UsageReport;
  }

  // insights: deterministic multi-agent session analytics (GET /api/insights).
  // Owner-only on the server (guests receive 403; older servers return 404 or 503).
  async insights(query?: InsightsQuery, signal?: AbortSignal): Promise<InsightsReport> {
    const params: string[] = [];
    if (query?.days !== undefined) params.push(`days=${encodeURIComponent(String(query.days))}`);
    if (query?.agent) params.push(`agent=${encodeURIComponent(query.agent)}`);
    if (query?.project) params.push(`project=${encodeURIComponent(query.project)}`);
    if (query?.refresh) params.push('refresh=1');
    const qs = params.length > 0 ? `?${params.join('&')}` : '';
    const r = await tfetch(`${this.base}/api/insights${qs}`, {
      headers: this.h(),
      ...(signal ? {signal} : {}),
    });
    if (!r.ok) throw new ApiError(r.status, 'insights');
    const j = await unreadAnswer(r, 'insights');
    if (!j || typeof j !== 'object' || !('summary' in j)) {
      throw new Error('Invalid insights report');
    }
    const raw = j as Partial<InsightsReport>;
    const rawHeat = raw.heatmap;
    const grid = Array.isArray(rawHeat?.grid)
      ? rawHeat.grid.map(row => (Array.isArray(row) ? row : []))
      : [];
    const latestReview = parseInsightsReview(raw.latest_review);
    return {
      generated_at: typeof raw.generated_at === 'number' ? raw.generated_at : 0,
      days: typeof raw.days === 'number' ? raw.days : (query?.days ?? 30),
      ...(raw.filter_agent ? {filter_agent: raw.filter_agent} : {}),
      ...(raw.filter_project ? {filter_project: raw.filter_project} : {}),
      available_agents: Array.isArray(raw.available_agents) ? raw.available_agents : [],
      available_projects: Array.isArray(raw.available_projects) ? raw.available_projects : [],
      index: raw.index ?? {last_sync_at: 0, tracked_files: 0, index_bytes: 0},
      summary: raw.summary!,
      heatmap: {
        grid,
        max_cell: rawHeat?.max_cell ?? 0,
        peak_hour_start: rawHeat?.peak_hour_start ?? 0,
        peak_hour_end: rawHeat?.peak_hour_end ?? 0,
        late_night_pct: rawHeat?.late_night_pct ?? 0,
        weekend_pct: rawHeat?.weekend_pct ?? 0,
      },
      agents: Array.isArray(raw.agents) ? raw.agents : [],
      projects: Array.isArray(raw.projects) ? raw.projects : [],
      prompt_buckets: Array.isArray(raw.prompt_buckets) ? raw.prompt_buckets : [],
      ...(raw.prompt_finding ? {prompt_finding: raw.prompt_finding} : {}),
      skills: Array.isArray(raw.skills) ? raw.skills : [],
      dormant_skills: Array.isArray(raw.dormant_skills) ? raw.dormant_skills : [],
      installed_skills_count: typeof raw.installed_skills_count === 'number' ? raw.installed_skills_count : 0,
      tools: Array.isArray(raw.tools) ? raw.tools : [],
      friction_sessions: Array.isArray(raw.friction_sessions)
        ? raw.friction_sessions.map(s => ({
            ...s,
            friction_reasons: Array.isArray(s.friction_reasons) ? s.friction_reasons : [],
          }))
        : [],
      ...(latestReview ? {latest_review: latestReview} : {}),
    };
  }

  // generateInsightsReview triggers an opt-in redacted deep coaching review
  // (POST /api/insights/review). Owner-only on the server.
  async generateInsightsReview(
    opts?: InsightsReviewRequest,
    signal?: AbortSignal,
  ): Promise<InsightsReviewReport> {
    const body: InsightsReviewRequest = {};
    if (opts?.days !== undefined) body.days = opts.days;
    if (opts?.agent) body.agent = opts.agent;
    if (opts?.project) body.project = opts.project;
    const r = await tfetch(`${this.base}/api/insights/review`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify(body),
      ...(signal ? {signal} : {}),
    });
    if (!r.ok) throw new ApiError(r.status, 'insights/review');
    const j = await unreadAnswer(r, 'insights/review');
    const parsed = parseInsightsReview(j);
    if (!parsed) throw new Error('Invalid insights review report');
    return parsed;
  }

  // saveInsightsRecommendationToKB captures a coaching recommendation into the
  // HQ knowledge base and persists its saved state (POST /api/insights/kb).
  async saveInsightsRecommendationToKB(
    payload: InsightsKBCaptureRequest,
    signal?: AbortSignal,
  ): Promise<InsightsKBCaptureResponse> {
    const r = await tfetch(`${this.base}/api/insights/kb`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify({
        topic: payload.topic,
        lesson: payload.lesson,
        ...(payload.review_id ? {review_id: payload.review_id} : {}),
        ...(payload.recommendation_id ? {recommendation_id: payload.recommendation_id} : {}),
      }),
      ...(signal ? {signal} : {}),
    });
    if (!r.ok) throw new ApiError(r.status, 'insights/kb');
    const j = await unreadAnswer(r, 'insights/kb');
    if (!j || typeof j !== 'object') {
      throw new Error('Invalid insights KB capture response');
    }
    const raw = j as Partial<InsightsKBCaptureResponse>;
    return {
      ok: raw.ok !== false,
      saved_to_kb: raw.saved_to_kb ?? true,
      marked: !!raw.marked,
      ...(typeof raw.topic === 'string' ? {topic: raw.topic} : {}),
      ...(typeof raw.key === 'string' ? {key: raw.key} : {}),
    };
  }

  // insightsSessions: drillable session list sorted by friction score (GET /api/insights/sessions).
  async insightsSessions(
    query?: InsightsQuery & {frictionOnly?: boolean; limit?: number},
    signal?: AbortSignal,
  ): Promise<InsightsSessionsResponse> {
    const params: string[] = [];
    if (query?.days !== undefined) params.push(`days=${encodeURIComponent(String(query.days))}`);
    if (query?.agent) params.push(`agent=${encodeURIComponent(query.agent)}`);
    if (query?.project) params.push(`project=${encodeURIComponent(query.project)}`);
    if (query?.frictionOnly) params.push('friction_only=1');
    if (query?.limit !== undefined) params.push(`limit=${encodeURIComponent(String(query.limit))}`);
    const qs = params.length > 0 ? `?${params.join('&')}` : '';
    const r = await tfetch(`${this.base}/api/insights/sessions${qs}`, {
      headers: this.h(),
      ...(signal ? {signal} : {}),
    });
    if (!r.ok) throw new ApiError(r.status, 'insights/sessions');
    const j = await unreadAnswer(r, 'insights/sessions');
    if (!j || typeof j !== 'object') {
      throw new Error('Invalid insights sessions response');
    }
    const raw = j as Partial<InsightsSessionsResponse>;
    return {
      generated_at: typeof raw.generated_at === 'number' ? raw.generated_at : 0,
      days: typeof raw.days === 'number' ? raw.days : (query?.days ?? 30),
      total: typeof raw.total === 'number' ? raw.total : 0,
      sessions: Array.isArray(raw.sessions)
        ? raw.sessions.map(s => ({
            ...s,
            friction_reasons: Array.isArray(s.friction_reasons) ? s.friction_reasons : [],
          }))
        : [],
    };
  }

  // send types into a pane (a WRITE): a named control key, or literal text (+Enter).
  // Returns the post-send pane snapshot the server captures after a brief settle
  // (text + cursor) so the caller can render the echo in ONE round-trip instead of
  // a separate pane() fetch — the latency win over a remote tunnel. null on failure.
  /**
   * sendResult types into a pane and reports WHY when it does not land.
   *
   * The server's refusals are specific and actionable — `refused-draft` means someone is
   * typing in that pane right now, `no such pane` means the target is gone, `key not
   * allowed` means we asked for something it will never do — and until this existed all
   * three arrived at the caller as the same `null`. The knowledge client added with #889
   * keeps its server's words; this path predates it and dropped them at the boundary,
   * where no amount of UI work downstream can recover them.
   *
   * `send` below still returns the old shape, so no caller changes behaviour today. What
   * the reader is eventually TOLD is a separate question, deliberately left open.
   */
  async sendResult(id: string, payload: SendPayload): Promise<SendResult> {
    return withSendDeadline(async signal => {
      const r = await tfetch(`${this.base}/api/send`, {
        method: 'POST',
        signal,
        headers: {...this.h(), 'Content-Type': 'application/json'},
        body: JSON.stringify({id, ...payload}),
      });
      if (!r.ok) {
        const j = await r.json().catch(() => null);
        const reason =
          j && typeof j === 'object' && typeof (j as {error?: string}).error === 'string'
            ? (j as {error: string}).error
            : `send failed (${r.status})`;
        if (Debug.logNet) Debug.record({event: 'send-refused', id, status: r.status, reason});
        const code = sendFailureCode(j && typeof j === 'object' ? (j as {code?: unknown}).code : undefined);
        return {ok: false, status: r.status, reason, ...(code ? {code} : {})};
      }
      try {
        const pane = (await r.json()) as PaneResponse & {
          delivery?: {state?: unknown; send_id?: unknown; command?: unknown; output?: unknown};
        };
        if (pane?.delivery?.send_id !== undefined && pane.delivery.send_id !== payload.send_id) {
          return {ok: true, pane: null, delivery: undefined};
        }
        const state = pane?.delivery?.state;
        const delivery =
          pane?.delivery?.send_id === payload.send_id &&
          (state === 'queued' || state === 'accepted' || state === 'submitted')
            ? state
            : undefined;
        const command =
          typeof pane?.delivery?.command === 'string' && pane.delivery.command.trim()
            ? pane.delivery.command.trim()
            : undefined;
        const output =
          typeof pane?.delivery?.output === 'string' && pane.delivery.output.trim()
            ? pane.delivery.output.trim()
            : undefined;
        return {
          ok: true,
          pane,
          delivery,
          ...(command ? {command} : {}),
          ...(output ? {output} : {}),
        };
      } catch {
        return {ok: true, pane: {id, text: ''}}; // accepted, no snapshot; caller polls
      }
    });
  }

  /**
   * send is the original shape: the pane snapshot, or null for any failure.
   *
   * Kept as it was on purpose. Every caller reads null as "it did not land", and this
   * change is about not DESTROYING the reason at the boundary — not about changing what
   * anyone shows.
   */
  async send(id: string, payload: SendPayload): Promise<PaneResponse | null> {
    const r = await this.sendResult(id, payload);
    return r.ok ? r.pane : null;
  }

  async paneCommands(id: string): Promise<PaneCommandCatalog | null> {
    try {
      const r = await tfetch(`${this.base}/api/pane/commands?id=${encodeURIComponent(id)}`, {
        headers: this.h(),
      });
      if (!r.ok) return null;
      return (await r.json()) as PaneCommandCatalog;
    } catch {
      return null;
    }
  }

  async runCommandResult(id: string, payload: CommandPayload): Promise<SendResult> {
    return withSendDeadline(async signal => {
      const r = await tfetch(`${this.base}/api/command`, {
        method: 'POST',
        signal,
        headers: {...this.h(), 'Content-Type': 'application/json'},
        body: JSON.stringify({id, ...payload}),
      });
      if (!r.ok) {
        const j = await r.json().catch(() => null);
        const reason =
          j && typeof j === 'object' && typeof (j as {error?: string}).error === 'string'
            ? (j as {error: string}).error
            : `command failed (${r.status})`;
        const code = sendFailureCode(j && typeof j === 'object' ? (j as {code?: unknown}).code : undefined);
        return {ok: false, status: r.status, reason, ...(code ? {code} : {})};
      }
      try {
        const pane = (await r.json()) as PaneResponse & {
          delivery?: {state?: unknown; send_id?: unknown; command?: unknown; output?: unknown};
        };
        if (pane?.delivery?.send_id !== undefined && pane.delivery.send_id !== payload.send_id) {
          return {ok: true, pane: null, delivery: undefined};
        }
        const state = pane?.delivery?.state;
        const delivery =
          pane?.delivery?.send_id === payload.send_id &&
          (state === 'queued' || state === 'accepted' || state === 'submitted')
            ? state
            : undefined;
        const command = typeof pane?.delivery?.command === 'string' && pane.delivery.command.trim() ? pane.delivery.command : undefined;
        const output = typeof pane?.delivery?.output === 'string' && pane.delivery.output.trim() ? pane.delivery.output : undefined;
        return {ok: true, pane, delivery, ...(command ? {command} : {}), ...(output ? {output} : {})};
      } catch {
        return {ok: true, pane: {id, text: ''}};
      }
    });
  }

  // Read-only lookup of a prior send_id's delivery state. Safe to call after
  // ambiguous network/deadline failures without risking a duplicate submission.
  async sendStatus(id: string, sendId: string, signal?: AbortSignal): Promise<SendStatusResult> {
    if (!id || !sendId || signal?.aborted) return {status: 'unknown'};
    const controller = new AbortController();
    const timer = setTimeout(() => abortAtDeadline(controller, 3000), 3000);
    const onAbort = () => controller.abort();
    signal?.addEventListener('abort', onAbort, {once: true});
    try {
      const r = await tfetch(
        `${this.base}/api/send/status?id=${encodeURIComponent(id)}&send_id=${encodeURIComponent(sendId)}`,
        {headers: this.h(), signal: controller.signal},
      );
      if (!r.ok) return {status: 'unknown'};
      const j = (await r.json().catch(() => null)) as {
        status?: unknown;
        send_id?: unknown;
        delivery?: {state?: unknown; send_id?: unknown};
      } | null;
      if (!j || j.send_id !== sendId ||
          (j.delivery?.send_id !== undefined && j.delivery.send_id !== sendId)) return {status: 'unknown'};
      if (j.status === 'confirmed') {
        const st = j.delivery?.state;
        const delivery: SendDelivery | undefined =
          st === 'queued' || st === 'accepted' || st === 'submitted' ? st : undefined;
        return {status: 'confirmed', delivery};
      }
      if (j?.status === 'in_flight') return {status: 'in_flight'};
      return {status: 'unknown'};
    } catch {
      return {status: 'unknown'};
    } finally {
      clearTimeout(timer);
      signal?.removeEventListener('abort', onAbort);
    }
  }

  // upload sends a file to the Mac and returns the saved path (to reference to an
  // agent), or null. Multipart — don't set Content-Type (RN adds the boundary).
  // Uses XMLHttpRequest (not fetch) so `onProgress` can report the upload fraction
  // (0..1) — fetch+FormData exposes NO upload progress in RN, and a large photo needs
  // real feedback. Returns null on any failure (network, non-2xx, bad body) so the
  // caller can keep the attachment staged and offer a retry.
  //
  // It must also RESOLVE, always. An XHR has no timeout unless one is set, and the
  // composer awaits this promise with `sending` true, so one that never settles leaves
  // the send button spinning with no way back. That is what a real upload did: nginx in
  // front of a Direct tunnel caps a body at 1 MB by default, and a big attachment had
  // its connection dropped mid-body, which fires neither onload nor onerror. Two
  // watchdogs close that hole — no progress for UPLOAD_STALL_MS while sending, and no
  // answer for UPLOAD_ANSWER_MS after the body is out.
  upload(
    uri: string,
    name: string,
    type: string,
    onProgress?: UploadProgressCallback,
    pane?: string,
  ): Promise<UploadResult> {
    return new Promise(resolve => {
      const onState = onProgress?.onState;
      const form = new FormData();
      form.append('file', {uri, name, type} as any);
      const xhr = new XMLHttpRequest();
      let settled = false;
      let lastMove = Date.now();
      let bodySent = false;
      let measured: Pick<UploadState, 'fraction' | 'loaded' | 'total'> = {};
      const finish = (v: UploadResult) => {
        if (settled) return;
        settled = true;
        clearInterval(watch);
        if ('path' in v) onState?.({phase: 'complete', fraction: 1});
        resolve(v);
      };
      const watch = setInterval(() => {
        if (uploadStalled(Date.now(), lastMove, bodySent)) {
          try {
            xhr.abort();
          } catch {}
          Diag.act('act.upload', 'uploads', 'failed', 'an upload stopped moving and was given up on',
            {bodySent: String(bodySent)});
          finish({error: 'failed'});
        }
      }, 1000);
      xhr.open('POST', `${this.base}/api/upload${pane ? `?id=${encodeURIComponent(pane)}` : ''}`);
      for (const [k, v] of Object.entries(this.h())) xhr.setRequestHeader(k, v);
      if (xhr.upload) {
        xhr.upload.onprogress = e => {
          if (settled || bodySent) return;
          lastMove = Date.now();
          if (e.lengthComputable && Number.isFinite(e.total) && e.total > 0 && Number.isFinite(e.loaded) && e.loaded >= 0) {
            const fraction = Math.max(measured.fraction ?? 0, Math.min(1, e.loaded / e.total));
            measured = {fraction, loaded: Math.min(e.total, e.loaded), total: e.total};
            onProgress?.(fraction);
          }
          onState?.({...measured, phase: measured.fraction === 1 ? 'processing' : 'uploading'});
        };
        // The body is out; what remains is the Mac reading and saving it, which sends
        // no progress events, so the watchdog switches to its longer window.
        xhr.upload.onload = () => {
          if (settled) return;
          bodySent = true;
          lastMove = Date.now();
          onState?.({...measured, phase: 'processing'});
        };
      }
      xhr.onload = () => {
        try {
          if (xhr.status >= 200 && xhr.status < 300) {
            const j = JSON.parse(xhr.responseText);
            finish(typeof j?.path === 'string' && j.path.trim().length > 0 ? {path: j.path} : {error: 'failed'});
          } else {
            Diag.act('act.upload', 'uploads', 'failed', 'the server refused a file', {status: xhr.status});
            finish({error: uploadFailureFor(xhr.status)});
          }
        } catch {
          finish({error: 'failed'});
        }
      };
      xhr.onerror = () => finish({error: 'failed'});
      xhr.ontimeout = () => finish({error: 'failed'});
      xhr.onabort = () => finish({error: 'failed'});
      onState?.({phase: 'uploading'});
      xhr.send(form);
    });
  }

  // iconUri is an authed <Image> source for an agent's official icon (the Mac's gtmux
  // serves the copy built into the CLI first, else the installed app's). 404 → caller
  // falls back to the monogram.
  iconUri(agentName: string): {uri: string; headers: Record<string, string>} {
    return {uri: `${this.base}/api/icon?agent=${encodeURIComponent(agentName)}`, headers: this.h()};
  }

  // registerPush registers the APNs token + which alert kinds the device wants
  // ([] = all). serve filters per-device, so you can opt out of e.g. "done".
  async registerPush(deviceToken: string, kinds?: string[], env?: string, signal?: AbortSignal): Promise<boolean> {
    Diag.secret(deviceToken);
    const r = await tfetch(`${this.base}/api/push/register`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify({token: deviceToken, platform: Platform.OS === 'android' ? 'android' : 'ios', kinds: kinds ?? [], ...(Platform.OS === 'android' ? {} : {env})}),
      signal,
    });
    // tfetch/ApiWatch owns failed requests and their repeat/recovery history.
    // A second failed action here would bypass its quiet period.
    if (r.ok) Diag.act('act.push.register', 'push', 'ok', 'registered push notifications',
      {server: ApiWatch.server(this.base), status: r.status, env: env ?? '', kinds: (kinds ?? []).join(',')});
    return r.ok;
  }

  // unregisterPush drops this device's tokens on the Mac (removing a server), so it
  // stops pushing to a phone that unpaired it: the APNs token stops alerts + silent
  // badges, and the optional Live Activity token stops lock-screen updates (the Mac
  // also ends that card). Idempotent server-side; best-effort here (the Mac may be
  // offline at removal time).
  async unregisterPush(deviceToken: string, activityToken?: string, signal?: AbortSignal): Promise<boolean> {
    const r = await tfetch(`${this.base}/api/push/unregister`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify({token: deviceToken, activityToken}),
      signal,
    });
    return r.ok;
  }

  // snoozePush asks the Mac to suppress visible alert pushes for durationSec seconds
  // (0 clears snooze) while keeping silent badge sync and Live Activity updates alive.
  // Older servers without /api/push/snooze return 404/405 -> {ok: false, status, unsupported: true}.
  async snoozePush(durationSec: number, token?: string, signal?: AbortSignal): Promise<SnoozePushResult> {
    if (token) Diag.secret(token);
    const body: {duration_sec: number; token?: string} = {duration_sec: durationSec};
    if (token) body.token = token;
    const r = await tfetch(`${this.base}/api/push/snooze`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify(body),
      signal,
    });
    if (r.status === 404 || r.status === 405) {
      return {ok: false, status: r.status, unsupported: true};
    }
    if (!r.ok) {
      return {ok: false, status: r.status};
    }
    const j = await r.json().catch(() => null);
    const snoozeUntil = typeof j?.snooze_until === 'number' ? j.snooze_until : undefined;
    const matched = typeof j?.matched === 'number' ? j.matched : undefined;
    Diag.act('act.push.snooze', 'push', 'ok', 'snoozed push notifications',
      {server: ApiWatch.server(this.base), status: r.status, durationSec, snoozeUntil: snoozeUntil ?? 0});
    return {ok: true, status: r.status, snoozeUntil, matched};
  }

  // registerActivityToken hands the Mac a Live Activity push token so the relay
  // can push-to-update the lock-screen tally even when the app is closed.
  async registerActivityToken(token: string, env?: string): Promise<boolean> {
    const r = await tfetch(`${this.base}/api/push/activity`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify({token, env}),
    });
    return r.ok;
  }

  // registerActivityStartToken hands the Mac an iOS 17.2+ ActivityKit
  // push-to-start token so it can start a Lock Screen card remotely.
  async registerActivityStartToken(token: string, env?: string, signal?: AbortSignal): Promise<boolean> {
    const r = await tfetch(`${this.base}/api/push/activity-start`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify({token, env}),
      signal,
    });
    return r.ok;
  }

  // --- owner-remote-admin: manage THIS Mac's sharing (owner/full callers only;
  // the server 403s a guest). Mirrors the menu-bar Preferences share section. ---

  // shareConfig reads the host's consent + global allowlists (GET /api/share/config).
  async shareConfig(): Promise<ShareConfig> {
    const r = await tfetch(`${this.base}/api/share/config`, {headers: this.h()});
    if (!r.ok) throw new ApiError(r.status, 'share/config');
    const j = await r.json().catch(() => null);
    return {
      enabled: !!j?.enabled,
      panes: Array.isArray(j?.panes) ? j.panes : [],
      view_panes: Array.isArray(j?.view_panes) ? j.view_panes : [],
      stale: !!j?.stale,
    };
  }

  // setShareEnabled flips the typing master switch (POST /api/share/config {enabled}).
  // The share writes below all throw ApiError when the Mac answers with a refusal, and
  // fetch's own error when nothing answered, so the page can say which it was: a bare
  // `false` carried neither, and the page said nothing at all.
  async setShareEnabled(on: boolean): Promise<boolean> {
    const r = await tfetch(`${this.base}/api/share/config`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify({enabled: on}),
    });
    if (!r.ok) throw new ApiError(r.status, 'share/config');
    return true;
  }

  // devices lists the roster (GET /api/devices), split into guest LINKS (manageable)
  // and paired DEVICES (read-only on the phone — revoking a device is Mac-only).
  async accessHistory(before?: string, signal?: AbortSignal, filter: AccessFilter = {}): Promise<AccessPage> {
    const requested: AccessFilter = {...filter, origin: 'external'};
    const parts = before ? [`before=${encodeURIComponent(before)}`] : [];
    for (const [key, value] of Object.entries(requested)) if (value) parts.push(`${key}=${encodeURIComponent(value)}`);
    const query = parts.length ? `?${parts.join('&')}` : '';
    const response = await tfetch(`${this.base}/api/access-history${query}`, {headers: this.h(), signal});
    if (!response.ok) throw new ApiError(response.status, 'access-history');
    const page = await response.json();
    if (!Array.isArray(page?.entries) || typeof page?.retain_days !== 'number') throw new Error('Invalid access history');
    if (Object.entries(requested).some(([key, value]) => value && page.query?.[key] !== value)) throw new ApiError(501, 'access-history-filters');
    if (filter.group_by && !Array.isArray(page.groups)) throw new Error('Invalid access summary');
    if (page.groups !== undefined && (!Array.isArray(page.groups) || page.groups.some((g: any) =>
      !g || typeof g.key !== 'string' || typeof g.actor !== 'string' || typeof g.name !== 'string' || typeof g.scope !== 'string' || typeof g.first_at !== 'string' || typeof g.last_at !== 'string' ||
      ['device_id', 'platform', 'source_ip'].some(k => g[k] !== undefined && typeof g[k] !== 'string') ||
      ['count', 'accepted', 'refused', 'failed'].some(k => !Number.isSafeInteger(g[k]) || g[k] < 0) || g.accepted + g.refused + g.failed > g.count))) throw new Error('Invalid access summary');
    if (page.operations !== undefined && (!Array.isArray(page.operations) || page.operations.some((o: any) => !o || typeof o.value !== 'string' || typeof o.en !== 'string' || typeof o.zh !== 'string'))) throw new Error('Invalid access operations');
    if (page.entries.some((e: any) => e?.origin !== 'external') || (page.groups || []).some((g: any) => g.origin !== 'external')) throw new Error('Invalid external access history');
    return page;
  }

  async devices(): Promise<{guests: GuestLink[]; devices: PairedDevice[]}> {
    const r = await tfetch(`${this.base}/api/devices`, {headers: this.h()});
    if (!r.ok) throw new ApiError(r.status, 'devices');
    const j = await r.json().catch(() => null);
    const raw: any[] = Array.isArray(j?.devices) ? j.devices : [];
    const guests: GuestLink[] = [];
    const devices: PairedDevice[] = [];
    for (const d of raw) {
      if (d?.scope === 'guest') {
        guests.push({
          id: d.id ?? '',
          label: d.name ?? '',
          enrolledAt: d.enrolledAt ?? 0,
          viewPanes: Array.isArray(d.viewPanes) ? d.viewPanes : [],
          inputPanes: Array.isArray(d.inputPanes) ? d.inputPanes : [],
          expiresAt: d.expiresAt ?? 0,
          // Who has walked through this link, and from where — absent until someone has.
          lastSeen: d.lastSeen,
          platform: d.platform,
          lastIP: d.lastIP,
        });
      } else {
        devices.push({id: d.id ?? '', name: d.name ?? '', nameIsCustom: d.nameIsCustom, enrolledAt: d.enrolledAt ?? 0, lastSeen: d.lastSeen, platform: d.platform, lastIP: d.lastIP});
      }
    }
    return {guests, devices};
  }

  // shareNew mints a guest link with an explicit per-link scope (POST /api/share/new).
  // shareNew mints a link and hands back what it takes to deliver it: the id, and the
  // short code that IS the link. Throws ApiError when the Mac refused. `token` covers a Mac
  // on a serve from before codes existed, whose link carries the long form instead.
  async shareNew(
    label: string,
    view: string[],
    input: string[],
  ): Promise<{id: string; code: string; token: string}> {
    const r = await tfetch(`${this.base}/api/share/new`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify({label, view, input}),
    });
    if (!r.ok) throw new ApiError(r.status, 'share/new');
    const j = await r.json().catch(() => null);
    return {
      id: typeof j?.id === 'string' ? j.id : '',
      code: typeof j?.code === 'string' ? j.code : '',
      token: typeof j?.token === 'string' ? j.token : '',
    };
  }

  // shareSet edits ONE link's See/Type (POST /api/share/set); omitted facets untouched.
  async shareSet(id: string, view: string[], input: string[]): Promise<boolean> {
    const r = await tfetch(`${this.base}/api/share/set`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify({id, view, input}),
    });
    if (!r.ok) throw new ApiError(r.status, 'share/set');
    return true;
  }

  // revokeShare kills a guest LINK (POST /api/devices/revoke). An owner may revoke a
  // guest link but NOT a paired device — the server enforces that (decision B).
  async revokeShare(id: string): Promise<boolean> {
    const r = await tfetch(`${this.base}/api/devices/revoke`, {
      method: 'POST',
      headers: {...this.h(), 'Content-Type': 'application/json'},
      body: JSON.stringify({id}),
    });
    if (!r.ok) throw new ApiError(r.status, 'devices/revoke');
    return true;
  }

  // shareLink re-hands an existing link (GET /api/share/link) so the owner can send it
  // again. The caller builds `${base}#code=${code}` — the short form, the one a guest can
  // also be told out loud. `token` is the older 64-character form, kept for a Mac running
  // a serve from before codes existed (`${base}/#g=${token}`). Null if not found.
  async shareLink(id: string): Promise<{code: string; token: string} | null> {
    const r = await tfetch(`${this.base}/api/share/link?id=${encodeURIComponent(id)}`, {headers: this.h()});
    if (!r.ok) return null;
    const j = await r.json().catch(() => null);
    const code = typeof j?.code === 'string' ? j.code : '';
    const token = typeof j?.token === 'string' ? j.token : '';
    return code || token ? {code, token} : null;
  }
}
