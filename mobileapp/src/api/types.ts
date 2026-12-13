// Mirrors macapp/Sources/GtmuxBar/AgentStore.swift's `Agent` (and the
// `agentJSON` shape in internal/radar/agents.go) — the one cross-surface contract.
// Tolerate missing fields: default status "running", source "tmux".

export type StatusName = 'waiting' | 'working' | 'idle' | 'running';
// Section grouping key: the four statuses plus the non-tmux ("Elsewhere") category.
// 'errored' is a SECTION but not a status: the agent is idle, and its turn ended on a
// failure. It gets its own bucket because "finished" and "stopped on an error" call for
// different things from the reader, and burying the second among the first is how a
// session that needs a human sat under a green ✓.
export type SectionKey = StatusName | 'native' | 'watched' | 'errored' | 'needs_review' | 'desktop';

export interface SessionFollowSettings {
  hq: boolean; notify: boolean; knowledge: boolean; revision: number;
  follow_since?: number; knowledge_since?: number;
}
export const isDesktopSession = (a: Agent): boolean => a.source === 'native' && (a.current_client === 'unconfirmed' || a.client === 'chatgpt_desktop');
export const canReadConversation = (a: Agent): boolean => a.source === 'native' && (a.can_read_conversation ?? (!a.current_client && a.client === 'chatgpt_desktop'));
export const statusOnlyDesktop = (a: Agent): boolean => isDesktopSession(a) && !a.follow?.hq;
export const isAdoptable = (a?: Agent | null): boolean =>
  !!a && a.source === 'native' && !!a.adoptable && a.agent.toLowerCase() !== 'codex';

export interface LaunchHost { name: string; kind: 'app' | 'process'; observed_at: number }
export function parseLaunchHost(raw: unknown): LaunchHost | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const h = raw as Partial<LaunchHost>;
  if (typeof h.name !== 'string' || !h.name || [...h.name].length > 80 || (h.kind !== 'app' && h.kind !== 'process') || !Number.isSafeInteger(h.observed_at) || h.observed_at! <= 0) return undefined;
  return {name: h.name, kind: h.kind, observed_at: h.observed_at!};
}
// The timestamp describes a past hook observation, not the currently attached client.
export const nativeEvidenceLabel = (a: Agent, lang: 'en' | 'zh' = 'en'): string => {
  if (a.observed_conversation) return lang === 'zh' ? '会话关联待确认 · 历史只读' : 'Association pending · history read only';
  const h = parseLaunchHost(a.launch_host), parts: string[] = [];
  if (h) parts.push(lang === 'zh' ? `启动宿主：${h.name} · 记录于 ${new Date(h.observed_at * 1000).toLocaleString(lang)}` : `Launch host: ${h.name} · observed ${new Date(h.observed_at * 1000).toLocaleString(lang)}`);
  if (a.current_client === 'unconfirmed') parts.push(lang === 'zh' ? '当前输入客户端未确认' : 'Current input client unconfirmed');
  return parts.join(' · ');
};

export interface ConversationObservation { session_id: string; home_id: string; state: 'last-known' | 'recovered' }
export function parseConversationObservation(raw: any): ConversationObservation | undefined {
  return raw && typeof raw.session_id === 'string' && raw.session_id.length > 0 && raw.session_id.length <= 256 && typeof raw.home_id === 'string' && raw.home_id.length > 0 && (raw.state === 'last-known' || raw.state === 'recovered')
    ? {session_id: raw.session_id, home_id: raw.home_id, state: raw.state} : undefined;
}
export interface Agent {
  pane_id: string;
  session: string;
  window: string;
  pane: string;
  loc: string;
  agent: string;
  status: StatusName;
  task: string;
  latest: boolean;
  activity: boolean;
  source: string; // "tmux" | "native"
  // "supervisor" marks the hq (中控) session — its own HQ card, never a section row.
  role?: string;
  project?: string;
  branch?: string; // git branch of the pane's cwd (radar++)
  terminal?: string;
  follow?: SessionFollowSettings;
  home_id?: string;
  creation_client?: string;
  observed_conversation?: ConversationObservation;
  current_client?: string;
  launch_host?: LaunchHost;
  can_read_conversation?: boolean;
  client?: string; // native Codex origin: chatgpt_desktop | terminal
  // native only: the agent's conversation id (what `gtmux adopt` takes, and the row's
  // identity), and the core's verdict that adopt would take the session now (idle,
  // resumable, conversation on disk, not a ChatGPT desktop thread). Absent = it would not.
  session_id?: string;
  adoptable?: boolean;
  tab?: string;
  activity_at?: number;
  since?: number;
  since_uncertain?: boolean;
  icon?: string;
  // errored-idle modifier: this idle session ended on an API/tool error. Surfaces
  // mark it with an amber ⚠ (NOT red — red is waiting). false/absent = finished ok.
  error?: boolean;
  error_text?: string;
  // background-running modifier: this idle session's turn ended with background
  // work still in flight. Marked with an amber ⧗ (NOT red). false/absent = done.
  bg?: boolean;
  bg_count?: number;
  bg_text?: string;
  bg_items?: BackgroundItem[];
  queued_prompts?: string[];
  // watched (tiered-pane-control): a user-promoted PLAIN pane, not an agent — no
  // agent status. Absent/false for agent rows.
  watched?: boolean;
  // Human-side cross-surface review/unread state (session-review-flag).
  needs_review?: boolean;
  review_source?: 'auto' | 'manual';
  review_at?: number;
}

// PaneRow mirrors `gtmux panes --json` (GET /api/panes) — EVERY tmux pane, tiered
// agent/plain (tiered-pane-control). The superset of Agent used by the pane browser
// and the Detail neighbor strip; focus/send/attach work on any of them.
export interface BackgroundItem {
  kind?: 'subagent' | 'task';
  label: string;
  detail?: string;
}

function parseBgItems(raw: unknown): BackgroundItem[] | undefined {
  if (!Array.isArray(raw) || raw.length === 0) return undefined;
  const out: BackgroundItem[] = [];
  for (const entry of raw) {
    if (!entry || typeof entry !== 'object') continue;
    const rec = entry as Record<string, unknown>;
    const label = typeof rec.label === 'string' ? rec.label.trim() : '';
    const detail = typeof rec.detail === 'string' ? rec.detail.trim() : '';
    if (!label && !detail) continue;
    const kind = rec.kind === 'subagent' ? 'subagent' : rec.kind === 'task' ? 'task' : undefined;
    out.push({kind, label: label || detail, detail: detail || undefined});
  }
  return out.length > 0 ? out : undefined;
}

export interface PaneRow {
  pane_id: string;
  loc: string;
  session: string;
  window: string;
  pane: string;
  cwd?: string;
  command: string;
  title?: string;
  active?: boolean;
  in_mode?: boolean;
  // The window's STABLE id and its (drifting) name — tmux-id-surface. The window INDEX
  // cannot identify a window: on a real fleet most windows sit at index 0.
  win_id?: string;
  win_name?: string;
  tier: 'agent' | 'plain';
  role?: string; // inherited from the radar; never guessed from session names
  agent?: string;
  icon?: string; // official-icon hint for an agent pane → the browser avatar (empty for plain)
  // Git identity of the pane's cwd, on EVERY tier. `branch` is how a surface knows the
  // pane has a repo at all — the Diff control is offered only then.
  project?: string;
  branch?: string;
}

// paneRowToAgent adapts a PaneRow into an Agent so a plain (non-agent) pane can open
// in the same DetailView (its live screen + input). A plain pane has no agent status,
// so status stays 'running' (the neutral bucket); the label is its title or command.
/** Verified pane identity, with radar fallback for cores that predate PaneRow.role. */
export function isHQPane(row: PaneRow, joined?: Agent): boolean {
  return row.tier === 'agent' && (row.role ?? joined?.role) === 'supervisor';
}

/** Expand only the legacy default name; grouping and focus retain the raw session. */
export function paneSessionTitle(session: string, hq: boolean): string {
  return hq && session.trim().toLowerCase() === 'hq' ? 'Gtmux HQ' : session;
}

/**
 * paneLabel names a PLAIN pane — a shell, an editor, a log tail — for a surface that has
 * one line to say what it is.
 *
 * The neighbour strip used to print `command`, so three sibling shells all read "bash".
 * That is TRUE and it identifies nothing: the reader is choosing between panes, and the
 * one thing the label must do is tell them apart.
 *
 * The order is "what does this say that the previous did not":
 *   1. `title` — a pane someone deliberately titled. The core already drops a title that
 *      is merely the hostname (radar.meaningfulTitle), so a surviving one was meant.
 *   2. `win_name` — the tmux window's name, unless tmux auto-renamed it to the command,
 *      which would land us back on "bash".
 *   3. `project` — the repo it sits in. Stable across its subdirectories, and it is how
 *      people actually refer to a shell ("the gtmux one").
 *   4. the last path segment of `cwd` — for a pane outside any repo.
 *   5. `command` — still true, and still the last resort.
 */
export function paneLabel(r: PaneRow): string {
  const cmd = (r.command || '').trim();
  // A title that is a whole PATH is not a name. Many shells set the pane title to the
  // cwd, sometimes colon-prefixed (":/Users/…"), and printing that in a chip says less
  // than the folder's own name — which the rules below produce anyway. The Mac's browser
  // has skipped path titles since it shipped; this is the same rule, and the two
  // surfaces now call a pane the same thing (macapp PaneLabels.plain).
  const title = (r.title || '').replace(/^:+/, '').trim();
  if (title && title !== cmd && !title.startsWith('/') && !title.startsWith('~')) return title;
  const win = (r.win_name || '').trim();
  if (win && win !== cmd) return win;
  const project = (r.project || '').trim();
  if (project) return project;
  const cwd = (r.cwd || '').replace(/\/+$/, '');
  const leaf = cwd.slice(cwd.lastIndexOf('/') + 1);
  if (leaf) return leaf;
  return cmd || r.pane_id;
}

export function paneRowToAgent(r: PaneRow): Agent {
  return {
    pane_id: r.pane_id,
    session: r.session,
    window: r.window,
    pane: r.pane,
    loc: r.loc,
    agent: r.tier === 'agent' ? r.agent || '' : '',
    status: 'running',
    task: isHQPane(r) ? 'Gtmux HQ' : r.title || r.command,
    latest: false,
    activity: false,
    source: 'tmux',
    role: r.tier === 'agent' ? r.role : undefined,
    // `project` here is the pane's CWD, which is what the browser row displays — not the
    // repo name the radar puts in the same field. `branch` IS the git one, on every tier,
    // and is how a surface knows the pane even has a repo.
    project: r.cwd,
    branch: r.branch || undefined,
    // an agent pane shows its OFFICIAL icon (via /api/icon) like the radar; a plain
    // pane has none → AgentAvatar falls back to the $_ monogram.
    icon: r.tier === 'agent' ? r.icon : undefined,
  };
}

// Decode one agent from raw JSON, applying the same defaults as the Swift decoder.
export function toAgent(raw: any): Agent {
  const s = (k: string) => (typeof raw?.[k] === 'string' ? raw[k] : '');
  const b = (k: string) => raw?.[k] === true;
  const n = (k: string) => (typeof raw?.[k] === 'number' ? raw[k] : undefined);
  const status = (raw?.status as StatusName) || 'running';
  return {
    pane_id: s('pane_id'),
    session: s('session'),
    window: s('window'),
    pane: s('pane'),
    loc: s('loc'),
    agent: s('agent'),
    status,
    task: s('task'),
    latest: b('latest'),
    activity: b('activity'),
    source: s('source') || 'tmux',
    role: s('role') || undefined,
    project: s('project') || undefined,
    branch: s('branch') || undefined,
    terminal: s('terminal') || undefined,
    client: s('client') || undefined,
    launch_host: parseLaunchHost(raw?.launch_host),
    observed_conversation: parseConversationObservation(raw?.observed_conversation), home_id: s('home_id') || undefined, creation_client: s('creation_client') || undefined, current_client: s('current_client') || undefined,
    can_read_conversation: typeof raw?.can_read_conversation === 'boolean' ? raw.can_read_conversation : undefined,
    follow: raw?.follow && typeof raw.follow.revision === 'number' ? {hq: raw.follow.hq === true, notify: raw.follow.notify === true, knowledge: raw.follow.knowledge === true, revision: raw.follow.revision} : undefined,
    session_id: s('session_id') || undefined,
    adoptable: b('adoptable') || undefined,
    tab: s('tab') || undefined,
    activity_at: n('activity_at'),
    since: n('since'),
    since_uncertain: b('since_uncertain') || undefined,
    icon: s('icon') || undefined,
    error: b('error') || undefined,
    error_text: s('error_text') || undefined,
    bg: b('bg') || undefined,
    bg_count: n('bg_count'),
    bg_text: s('bg_text') || undefined,
    bg_items: parseBgItems(raw?.bg_items),
    queued_prompts: Array.isArray(raw?.queued_prompts)
      ? raw.queued_prompts.filter((x: unknown): x is string => typeof x === 'string' && x.trim() !== '')
      : undefined,
    // watched (tiered-pane-control): a user-pinned PLAIN pane — decoded so it lands in
    // the "Watched / 关注" section, NOT the RUNNING bucket (its "" status defaults to
    // 'running'). Without this the section fix never fires.
    watched: b('watched') || undefined,
    needs_review: b('needs_review') || undefined,
    review_source: raw?.review_source === 'auto' || raw?.review_source === 'manual' ? raw.review_source : undefined,
    review_at: n('review_at'),
  };
}

// A stable identity for list keys (mirrors Agent.id in Swift).
// A native row is its conversation: two sessions of one agent in one project and terminal
// share every other field (%12, 2026-10-06), so its id leads with session_id when known.
export const agentId = (a: Agent): string =>
  a.pane_id ||
  (a.source === 'native' && a.session_id
    ? `native:${a.home_id ? a.home_id + ":" : ""}${a.session_id}`
    : `${a.source}:${a.terminal}:${a.tab}:${a.project}:${a.agent}`);

const isNative = (a: Agent) => a.source === 'native';

// Whether `a` (from the polled list) is the row `b` names: a tmux row by its pane, a
// native one by its conversation id. A native row without one matches nothing, so it never
// takes another session's state.
export const sameAgent = (a: Agent, b: Agent): boolean =>
  isNative(b) ? isNative(a) && !!b.session_id && a.session_id === b.session_id && (a.home_id ?? "") === (b.home_id ?? "") : a.pane_id === b.pane_id;

// Row line 1 (bold): the agent's OWN session/task title, NOT a cwd project.
export const primary = (a: Agent): string => {
  if (a.task) return a.task;
  if (isNative(a)) return a.project || a.terminal || '';
  return a.session || a.loc;
};

// Row line 2 (dim): where it lives — "session · %pane", or the native terminal.
export const secondary = (a: Agent, lang: 'en' | 'zh' = 'en'): string => {
  if (isNative(a)) {
    const host = parseLaunchHost(a.launch_host);
    if (host) return `${a.agent} · ${host.name}`;
    if (a.current_client === 'unconfirmed') return `${a.agent} · ${lang === 'zh' ? '外部会话' : 'External session'}`;
    if (a.client === 'chatgpt_desktop') return `${a.agent} · ${lang === 'zh' ? 'ChatGPT 桌面版' : 'ChatGPT desktop'}`;
    if (a.client === 'terminal') return `${a.agent} · ${a.terminal || (lang === 'zh' ? '终端' : 'terminal')}`;
    return a.terminal || a.agent;
  }
  const base = a.session || a.loc;
  const location = a.pane_id ? `${base} · ${a.pane_id}` : base;
  return a.observed_conversation ? `${location} · ${lang === 'zh' ? '关联待确认' : 'Association pending'}` : location;
};

// The line a native session's Detail shows where the composer would be. It points to
// `gtmux adopt` only when the core says adopt would take the session: a ChatGPT desktop
// thread, an agent that cannot resume, or a session mid-turn would be refused, and the
// hint used to be shown for all of them (%12, 2026-10-06). It says what adopt does: the
// command takes the session id and makes a NEW pane; this view does not become typable.
export const nativeReadOnlyNotice = (a: Agent, lang: 'en' | 'zh' = 'en'): string => {
  if (lang === 'zh') {
    return a.adoptable && a.agent.toLowerCase() !== 'codex'
      ? '这个会话不在 tmux 里，只能看。要输入，先在服务器上用 gtmux adopt 加会话 ID 把它转入 tmux（转入时它得仍是空闲的），再从雷达打开新的 pane。'
      : '这个会话不在 tmux 里，只能看。';
  }
  return a.adoptable && a.agent.toLowerCase() !== 'codex'
    ? 'Not in tmux, so this is read-only. To type to it, move it into tmux on the server with gtmux adopt and its session ID (it must still be idle then), and open the new pane from the radar.'
    : 'Not in tmux, so this is read-only.';
};

export interface Alert {
  pane: string;
  session_id?: string;
  home_id?: string;
  creation_client?: string;
  current_client?: string;
  can_read_conversation?: boolean;
  client?: string;
  kind: 'waiting' | 'done' | 'error';
  agent: string;
  loc: string;
  task: string;
  error_text?: string;
  prompt_id?: string;
}

// One parsed interactive choice from a waiting pane (GET /api/options) — the
// number you'd press (1/2/3) and the agent's own label for it. Approval card.
export interface ReplyOption {
  n: number;
  label: string;
}

export interface PaneInteraction {
  text: string;
  options: ReplyOption[];
  awaiting_reply: boolean;
  truncated: boolean;
  unavailable?: boolean; // older servers: options and legacy keys remain usable
}

export interface PaneResponse {
  id: string;
  text: string;
  cols?: number; // source tmux pane width; absent on older Mac servers
  // the pane's text cursor (the terminal renderer positions it): column x, Up = rows above
  // the last captured line, visible = false in alt-screen TUIs that hide the cursor.
  cursor?: {x: number; up: number; visible: boolean};
}

// The host terminal's resolved appearance (GET /api/theme) — colors + font, so the
// pane mirror matches the user's real terminal. Palette is the 16 ANSI colors.
export interface TermTheme {
  source: string;
  background: string;
  foreground: string;
  cursor: string;
  palette: string[];
  fontFamily: string;
  fontSize: number;
}

// Server mode — the Mac kept running with the lid closed (openspec change server-mode).
//
// The phone is deliberately asymmetric here: it SHOWS this state; its client can ask
// for OFF (serverModeOff, not wired to any UI), but can never turn it ON. Enabling
// needs an administrator authorization typed
// at the Mac, and an unattended machine has nobody to answer it — a wrong remote
// enable would burn a laptop's battery in a bag for days.
//
// Every field Go marks `omitempty` is absent when zero, so it is optional here.
export interface ServerMode {
  // 'unknown': the Mac could not read its own sleep setting. Not a lapse, and not off.
  state: 'on' | 'off' | 'lapsed' | 'unknown';
  tier?: string;
  since?: number;
  power: 'ac' | 'battery';
  battery_pct?: number;
  guard: {installed: boolean; healthy: boolean};
  // The live kernel reading. When state is 'unknown' it could not be taken, and this false
  // is a placeholder, never "sleep is back".
  system_disablesleep: boolean;
  owned_by_gtmux: boolean;
  last_exit?: {at: number; reason: string};
  platform: {ok: boolean; verified: boolean; reason?: string; os_version?: string};
}

// serverModeUnreadable: the Mac could not read its sleep setting while something of
// gtmux's is in place, so it may still be kept awake and nothing can say. With nothing of
// gtmux's there it is not this feature's business.
export function serverModeUnreadable(m: ServerMode): boolean {
  return m.state === 'unknown' && (m.owned_by_gtmux || m.guard.installed);
}

// serverModeNeedsAttention: red is reserved for "a human should look at this" —
// the same discipline the HQ disc uses, where a soft amber must not read as red.
export function serverModeNeedsAttention(m: ServerMode): boolean {
  if (m.state === 'lapsed') return true;
  if (serverModeUnreadable(m)) return true;
  if (m.system_disablesleep && !m.guard.healthy) return true;
  if (m.system_disablesleep && m.power === 'battery' && (m.battery_pct ?? 100) <= 30) return true;
  return false;
}

/**
 * HostInfo is GET /api/host: what a paired Mac is (owner-only). os, arch, cores,
 * gtmux_version and serve_started are always set; any other field may be empty or absent.
 */
export interface HostInfo {
  capabilities?: {desktop_focus: boolean; desktop_notifications: boolean; menu_bar: boolean; lid_control: boolean};
  hostname: string;
  computer_name?: string; // macOS "Computer Name"
  os: string; // "macOS" | "Linux" | GOOS
  os_version?: string;
  os_build?: string;
  arch: string;
  cpu?: string;
  cores: number;
  memory_bytes?: number;
  boot_time?: number; // unix seconds
  tmux?: string;
  gtmux_version: string;
  serve_started: number; // unix seconds
  server_id?: string; // stable non-secret server identity for push & Live Activity routing
}

/**
 * HostAnswer: the details, or why there are none: an older gtmux without the route (old),
 * a share link the Mac refuses (guest, 403), a credential the Mac no longer accepts
 * (auth, 401), or no answer at all (unreachable).
 */
export type HostAnswer = {ok: true; info: HostInfo} | {ok: false; why: 'old' | 'guest' | 'auth' | 'unreachable'};


// Owner-only participant facts. Timestamps are Unix milliseconds; absent facts are unknown.
export interface ProfileFact {key: string; value: string; source: string; observed_at?: number}
export interface ParticipantProfile {
  agent: string; name: string; session_id: string; historical: boolean;
  facts: ProfileFact[]; execution_chain?: {name: string; path?: string; arguments?: string[]}[];
  chain_observed_at?: number; partial?: boolean; unavailable?: boolean;
}
