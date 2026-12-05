// The usage sheet, as DATA.
//
// It exists because the HQ header's redesign compressed three sensor rows into
// one, on the argument that the detail "already lives in the usage view" — and on
// the phone it did not. The radar reads `/api/usage` only to colour the HQ disc,
// so the header's USAGE row was the ONLY place a phone showed any of it. The
// argument was right about the header and wrong about the phone; this is the half
// that was missing.
//
// Its order follows `gtmux usage`, so the CLI and the phone answer the same
// question the same way round:
//
//   1. the PLAN — the one number local estimation cannot give you
//   2. who is BURNING it — per agent, then the sessions themselves
//   3. the MACHINE — the thing that stops all of it at once
//
// Sessions are ranked by trouble, not by size: a warned session is what you opened
// this sheet for, and a big idle one is just history.

import {ResourceReport, UsageActivity, UsageHistory, UsageReport, UsageWindow} from '../api/client';
import {ERRORED_COLOR, StatusColor} from '../ui/theme';

export interface AgentTotal {
  agent: string;
  sessions: number;
  tok: number;
  rate: number;
  warn?: string;
}

export interface SessionRow {
  key?: string;
  paneId: string;
  loc: string;
  agent: string;
  tok: number;
  /** Live context as a fraction, 0 when the log carried none. */
  ctx: number;
  rate: number;
  warn?: string;
}

export interface UsageView {
  windows: UsageWindow[];
  totals: AgentTotal[];
  sessions: SessionRow[];
  machine: ResourceReport['machine'] | null;
}

/**
 * rankSessions puts the sessions in the order a reader needs them: anything the
 * core has warned about first, then by how fast it is burning, then by how full
 * its context is. Ties break on the pane id so two reads of an unchanged fleet are
 * identical rather than reshuffled.
 */
export function rankSessions(rows: SessionRow[]): SessionRow[] {
  return [...rows].sort((a, b) => {
    const w = Number(!!b.warn) - Number(!!a.warn);
    if (w) return w;
    if (b.rate !== a.rate) return b.rate - a.rate;
    if (b.ctx !== a.ctx) return b.ctx - a.ctx;
    return (a.key || a.paneId).localeCompare(b.key || b.paneId);
  });
}

/** buildUsageView turns the endpoint's report into what the sheet renders. */
export function buildUsageView(u: UsageReport | null): UsageView {
  const sessions: SessionRow[] = (u?.sessions ?? []).map(s => ({
    key: s.pane_id || `${s.agent_key}:${s.home_id ?? ''}:${s.session_id ?? s.loc ?? ''}`,
    paneId: s.pane_id ?? '',
    loc: s.loc || s.title || s.agent || s.agent_key,
    agent: s.agent ?? s.agent_key ?? '',
    tok: s.tok ?? 0,
    ctx: s.ctx ?? 0,
    rate: s.rate ?? 0,
    warn: s.usage_warn,
  }));
  return {
    windows: u?.limits?.windows ?? [],
    totals: (u?.types ?? []).map(t => ({
      agent: t.agent_key,
      sessions: t.sessions,
      tok: t.tok,
      rate: t.rate,
      warn: t.usage_warn,
    })),
    sessions: rankSessions(sessions),
    machine: u?.resource?.machine ?? null,
  };
}

/**
 * agentNames maps a registry key to the display name, learned from the session
 * rows rather than a table: each carries both, so "claude" becomes "Claude Code"
 * without this file having to know that. An unknown key keeps its own spelling —
 * inventing a capitalisation for an agent gtmux has not met would be worse.
 */
export function agentNames(u: UsageReport | null): Record<string, string> {
  const out: Record<string, string> = {};
  for (const src of u?.sources ?? []) {
    if (src.agent && src.name) out[src.agent] = src.name;
  }
  for (const w of u?.limits?.windows ?? []) {
    if (w.agent && w.agent_name) out[w.agent] = w.agent_name;
  }
  for (const b of u?.limits?.balances ?? []) {
    if (b.agent && b.agent_name) out[b.agent] = b.agent_name;
  }
  for (const gap of u?.limits?.unknown ?? []) {
    if (gap.agent && gap.agent_name) out[gap.agent] = gap.agent_name;
  }
  for (const h of u?.history?.by_agent ?? []) {
    if (h.agent_key && h.agent_name) out[h.agent_key] = h.agent_name;
  }
  for (const s of u?.sessions ?? []) {
    const key = s.agent_key;
    const label = s.agent;
    if (key && label) out[key] = label;
  }
  return out;
}

/** One agent's plan: the windows that belong to it, named without its prefix. */
export interface PlanGroup {
  agent: string;
  name: string;
  windows: {stale?: boolean; observedAt?: number; planType?: string; name: string; kind?: string; pct: number; resetAt: string; resetUnix?: number; tier?: 'warn' | 'full'}[];
  /**
   * Set when this agent's plan could not be read at all, carrying the Mac's reason key.
   *
   * The group still appears, with its name and icon and no numbers. An agent that
   * reports through its own session log goes quiet the moment it is not used — the last
   * reading's windows roll over and every row for it vanishes, which reads as the app
   * having broken. A group that says why is the difference.
   */
  unreadable?: string;
}

/** The sentence for a reason key. Unknown keys still say something: silence is the bug. */
export function unreadableReason(reason: string, name: string, zh: boolean): string {
  if (reason === 'rolled-over') {
    return zh
      ? `上次报告的窗口已经过去。${name} 把额度写在会话日志里，跑一轮就能重新读到。`
      : `The window it last reported has ended. ${name} writes its plan into a session log, so one turn brings the figure back.`;
  }
  return zh ? '现在读不到额度。' : 'Its plan is not readable right now.';
}

/**
 * planByAgent groups the windows under the agent whose plan they are.
 *
 * The flat list repeated the agent on every row — "claude session", "claude week
 * (all models)", "claude week (fable)" — in the registry's lowercase key, next to
 * session rows that spell the same agent "Claude Code". Grouping says it once, in
 * the name the rest of the app uses, and lets each window be called what it
 * actually is.
 *
 * Order is the report's, not sorted: it arrives plan by plan already.
 */
export function planByAgent(u: UsageReport | null, zh = false): PlanGroup[] {
  const names = agentNames(u);
  const out: PlanGroup[] = [];
  const at = new Map<string, number>();
  for (const w of u?.limits?.windows ?? []) {
    const agent = w.agent ?? '';
    const prefix = agent ? agent + ' ' : '';
    const bare = prefix && w.label.startsWith(prefix) ? w.label.slice(prefix.length) : w.label;
    const name = windowName({kind: w.kind, model: w.model, label: bare}, zh);
    const key = agent || w.label;
    let i = at.get(key);
    if (i === undefined) {
      i = out.length;
      at.set(key, i);
      // The SERVER's spelling first: it reads the agent registry, which is where an
      // agent's name is declared. `names` is the fallback for an older serve, learned
      // from session rows — and it is exactly what fails for an agent that has a plan
      // and no live session (Codex read "codex" beside "Claude Code", 2026-09-10).
      out.push({agent, name: w.agent_name || names[agent] || agent, windows: []});
    }
    out[i].windows.push({stale: w.stale, observedAt: w.observed_at, planType:w.plan_type, name, kind: w.kind, pct: w.pct_used, resetAt: resetLabel(w.reset_at, w.reset_unix, zh), resetUnix: w.reset_unix, tier: w.tier});
  }
  // Agents the Mac could not read a plan for, appended as their own groups. Never
  // merged into one that has windows: an agent is either readable or it is not.
  for (const gap of u?.limits?.unknown ?? []) {
    if (at.has(gap.agent)) continue;
    out.push({
      agent: gap.agent,
      name: gap.agent_name || names[gap.agent] || gap.agent,
      windows: [],
      unreadable: gap.reason,
    });
  }
  return out;
}

/** Keep historical readings inspectable without presenting them as current capacity. */
export function quotaGroups(groups: PlanGroup[]) {
  const withWindows = (stale: boolean) => groups.flatMap(g => {
    const windows = g.windows.filter(w => (w.stale === true) === stale);
    return windows.length ? [{...g, windows}] : [];
  });
  return {
    current: withWindows(false),
    historical: withWindows(true),
    unavailable: groups.filter(g => g.unreadable),
  };
}

/** A lone ordinary reading already has a row; alerts still deserve the lead. */
export function showQuotaLead(windows: UsageWindow[]): boolean {
  const current = windows.filter(w => w.stale !== true);
  return current.length > 1 || current.some(w => w.tier === 'warn' || w.tier === 'full' || w.pct_used >= 100);
}

/**
 * compactTok is the token count as a reader wants it: 2.9M, 830k, 412.
 *
 * Exact digits are noise at this magnitude — nobody acts on the difference between
 * 2,851,826 and 2.9M — and a column of full numbers is unreadable at a glance,
 * which is the only way this sheet is read.
 */
export function compactTok(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000) return `${Math.round(n / 1000)}k`;
  return String(n);
}

/** sessionCount reads as English or Chinese, and counts one session as one. */
export function sessionCount(n: number, zh: boolean): string {
  if (zh) return `${n} 个会话`;
  return `${n} session${n === 1 ? '' : 's'}`;
}

/** machineLines is the machine, one labelled fact per line, absent when unknown. */
export function machineLines(
  m: ResourceReport['machine'] | null,
  zh: boolean,
): {label: string; value: string; warn?: boolean}[] {
  if (!m) return [];
  const out: {label: string; value: string; warn?: boolean}[] = [];
  if (m.disk_free_gb != null) {
    out.push({
      label: zh ? '磁盘' : 'disk',
      value: `${m.disk_free_gb}GB ${zh ? '可用' : 'free'}${m.disk_use_pct != null ? ` · ${m.disk_use_pct}%` : ''}`,
      // Only the core's own tier decides the colour. A figure that looks low to a
      // reader is not a warning; the core is what knows where the line is.
      warn: m.tier === 'amber' || m.tier === 'red',
    });
  }
  if (m.mem_free_pct != null) {
    const memTierText = zh && m.mem_tier
      ? ({normal: '正常', warn: '偏紧', critical: '告急'}[m.mem_tier] ?? m.mem_tier)
      : m.mem_tier;
    out.push({
      label: zh ? '内存' : 'memory',
      value: `${m.mem_free_pct}% ${zh ? '空闲' : 'free'}${memTierText ? ` · ${memTierText}` : ''}`,
    });
  }
  if (m.load_ratio != null && m.ncpu != null) {
    out.push({
      label: zh ? '负载' : 'load',
      value: `${m.load_ratio.toFixed(2)}× ${m.ncpu} ${zh ? '核' : 'cores'}`,
    });
  }
  return out;
}

export type MachineProcessSort = 'rss' | 'cpu';

export interface MachineConditionBanner {
  tone: 'plain' | 'amber' | 'red';
  text: string;
}

export interface MachineProcessRow {
  pane: string;
  title: string;
  subtitle: string;
  agent: string;
  icon: string;
  rssMB: number;
  formattedRSS: string;
  cpu: number;
  procs: number;
  topCmd: string;
  topRSSMB: number;
  procSummary: string;
  rssShare: number;
  cpuShare: number;
  isIdleShell: boolean;
}

export interface MachineProcessView {
  activeRows: MachineProcessRow[];
  idleShellRows: MachineProcessRow[];
  totalRSSMB: number;
  formattedTotalRSS: string;
  totalCPU: number;
}

export interface MachineOrphanRow {
  pid: number;
  rssMB: number;
  formattedRSS: string;
  comm: string;
  kindLabel: string;
  description: string;
  command: string;
}

/** formatResourceMem shows GB at >= 1024 MB so large agent trees stay scannable. */
export function formatResourceMem(mb: number): string {
  const safe = Math.max(0, Math.round(mb));
  if (safe >= 1024) return `${(safe / 1024).toFixed(1)} GB`;
  return `${safe} MB`;
}

/**
 * machineConditions summarizes all active host pressure conditions (memory, disk, load,
 * battery) in one banner so secondary issues are never hidden behind a single warn_key.
 */
export function machineConditions(
  m: ResourceReport['machine'] | null | undefined,
  zh: boolean,
): MachineConditionBanner | null {
  if (!m) return null;
  const issues: string[] = [];
  let severity: 'plain' | 'amber' | 'red' = 'plain';
  const bump = (next: 'amber' | 'red') => {
    if (next === 'red' || severity === 'plain') severity = next;
  };

  if (m.mem_tier === 'critical') {
    issues.push(zh ? `内存告急（剩 ${m.mem_free_pct ?? 0}%）` : `Memory critical (${m.mem_free_pct ?? 0}% free)`);
    bump('red');
  } else if (m.mem_tier === 'warn') {
    issues.push(zh ? `内存偏紧（剩 ${m.mem_free_pct ?? 0}%）` : `Memory tight (${m.mem_free_pct ?? 0}% free)`);
    bump('amber');
  }

  if (m.warn_key === 'disk-critical' || (m.disk_use_pct ?? 0) >= 95) {
    const free = m.disk_free_gb != null ? `${m.disk_free_gb} GB` : '';
    issues.push(zh ? `磁盘告急${free ? `（剩 ${free}）` : ''}` : `Disk critical${free ? ` (${free} free)` : ''}`);
    bump('red');
  } else if (m.warn_key === 'disk-low' || (m.disk_use_pct ?? 0) >= 90) {
    const free = m.disk_free_gb != null ? `${m.disk_free_gb} GB` : '';
    issues.push(zh ? `磁盘快满${free ? `（剩 ${free}）` : ''}` : `Disk low${free ? ` (${free} free)` : ''}`);
    bump('amber');
  }

  if (m.warn_key === 'load-high' || (m.load_ratio ?? 0) >= 2.0) {
    const lr = m.load_ratio != null ? `${m.load_ratio.toFixed(1)}×` : '';
    issues.push(zh ? `负载偏高${lr ? `（${lr}）` : ''}` : `High load${lr ? ` (${lr})` : ''}`);
    bump('amber');
  }

  if (
    m.warn_key === 'battery-critical' ||
    m.warn_key === 'battery-low' ||
    (m.battery?.present && !m.battery.on_ac && m.battery.percent != null && m.battery.percent <= 20)
  ) {
    const pct = m.battery?.percent ?? 0;
    const red = m.warn_key === 'battery-critical' || pct <= 10;
    issues.push(zh ? `电量${red ? '告急' : '偏低'}（${pct}%）` : `Battery ${red ? 'critical' : 'low'} (${pct}%)`);
    bump(red ? 'red' : 'amber');
  }

  if (issues.length > 0) {
    return {tone: severity, text: issues.join(' · ')};
  }
  const fallback = machineWarn(m, zh);
  if (fallback) {
    return {tone: m.tier === 'red' ? 'red' : 'amber', text: fallback};
  }
  return {
    tone: 'plain',
    text: zh ? '机器各项指标正常' : 'All host metrics normal',
  };
}

/**
 * machineProcesses projects resource.agents into sorted active and idle-shell rows
 * enriched with pane metadata and subprocess drilldown summaries.
 */
export function machineProcesses(
  resource: ResourceReport | null | undefined,
  agents: {pane_id?: string; title?: string; project?: string; session?: string; loc?: string; agent?: string; icon?: string; cwd?: string}[] = [],
  sortBy: MachineProcessSort = 'rss',
  zh = false,
): MachineProcessView {
  const map = resource?.agents;
  if (!map) {
    return {activeRows: [], idleShellRows: [], totalRSSMB: 0, formattedTotalRSS: '0 MB', totalCPU: 0};
  }
  const byPane = new Map<string, (typeof agents)[number]>();
  for (const a of agents) {
    if (a.pane_id) byPane.set(a.pane_id, a);
  }
  const entries = Object.entries(map);
  const totalRSSMB = entries.reduce((sum, [, u]) => sum + Math.max(0, u.rss_mb || 0), 0);
  const totalCPU = entries.reduce((sum, [, u]) => sum + Math.max(0, u.cpu || 0), 0);

  const rows: MachineProcessRow[] = entries.map(([pane, u]) => {
    const meta = byPane.get(pane);
    const rssMB = Math.max(0, Math.round(u.rss_mb || 0));
    const cpu = Math.max(0, u.cpu || 0);
    const procs = Math.max(0, Math.round(u.procs || 0));
    const topCmd = (u.top_cmd || '').trim();
    const topRSSMB = Math.max(0, Math.round(u.top_rss_mb || 0));
    const title = (meta?.title || meta?.project || meta?.session || meta?.loc || pane).trim() || pane;
    const subtitleParts: string[] = [pane];
    if (meta?.agent) subtitleParts.push(meta.agent);
    let procSummary = '';
    if (procs > 1) {
      const countText = zh ? `${procs} 个进程` : `${procs} procs`;
      if (topCmd && topRSSMB > 0) {
        procSummary = `${countText} · ${topCmd} ${formatResourceMem(topRSSMB)}`;
      } else if (topCmd) {
        procSummary = `${countText} · ${topCmd}`;
      } else {
        procSummary = countText;
      }
    } else if (topCmd) {
      procSummary = topCmd;
    }
    const isIdleShell = rssMB === 0 && cpu < 0.1 && !meta?.agent;
    return {
      pane,
      title,
      subtitle: subtitleParts.join(' · '),
      agent: meta?.agent || '',
      icon: meta?.icon || '',
      rssMB,
      formattedRSS: formatResourceMem(rssMB),
      cpu,
      procs,
      topCmd,
      topRSSMB,
      procSummary,
      rssShare: totalRSSMB > 0 ? rssMB / totalRSSMB : 0,
      cpuShare: totalCPU > 0 ? cpu / totalCPU : 0,
      isIdleShell,
    };
  });

  rows.sort((a, b) => {
    if (sortBy === 'cpu') {
      if (a.cpu !== b.cpu) return b.cpu - a.cpu;
      if (a.rssMB !== b.rssMB) return b.rssMB - a.rssMB;
    } else {
      if (a.rssMB !== b.rssMB) return b.rssMB - a.rssMB;
      if (a.cpu !== b.cpu) return b.cpu - a.cpu;
    }
    return a.pane.localeCompare(b.pane);
  });

  return {
    activeRows: rows.filter(r => !r.isIdleShell),
    idleShellRows: rows.filter(r => r.isIdleShell),
    totalRSSMB,
    formattedTotalRSS: formatResourceMem(totalRSSMB),
    totalCPU,
  };
}

/**
 * machineOrphans localizes orphan descriptions and extracts a clean copyable command
 * without raw markdown backticks.
 */
export function machineOrphans(
  orphans: ResourceReport['orphans'],
  zh: boolean,
): MachineOrphanRow[] {
  if (!orphans || orphans.length === 0) return [];
  return orphans.map(o => {
    const rawHint = (o.hint || '').trim();
    const tickMatch = rawHint.match(/`([^`]+)`/);
    const command = tickMatch ? tickMatch[1].trim() : `kill ${o.pid}`;
    let kindLabel: string;
    let description: string;
    switch (o.kind) {
      case 'agent':
        kindLabel = zh ? '孤儿 Agent' : 'Orphan agent';
        description = zh
          ? '该 Agent 进程已脱离 tmux 会话，仍在后台占用内存，可在终端执行以下命令清理：'
          : 'Detached from tmux and still holding memory. Run in terminal to clean up:';
        break;
      case 'build':
        kindLabel = zh ? '孤儿构建' : 'Orphan build';
        description = zh
          ? '该构建/测试进程已失去父终端，仍在后台驻留，可在终端执行以下命令清理：'
          : 'Detached build or test runner still running in the background. Run in terminal to clean up:';
        break;
      default:
        kindLabel = zh ? '孤儿进程' : 'Orphan process';
        description = zh
          ? '该后台进程已脱离 tmux 会话，可在终端执行以下命令清理：'
          : 'Detached background process outside tmux. Run in terminal to clean up:';
        break;
    }
    return {
      pid: o.pid,
      rssMB: Math.max(0, Math.round(o.rss_mb || 0)),
      formattedRSS: formatResourceMem(o.rss_mb || 0),
      comm: o.comm,
      kindLabel,
      description,
      command,
    };
  });
}

// ── what the page leads with ────────────────────────────────────────────────
//
// The sheet opened with a section header and then a flat list. The two facts a reader
// came for — which window is tightest, and whether the machine is about to stop
// everything — sat at row 3 and row 25 respectively (measured 2026-09-10: 18 session
// rows pushed an amber disk warning off the bottom of the screen).
//
// So the page states them first, in a sentence, and the sections stay where they are.

export interface Tightest {
  /** The window's own name, with its agent prefix removed. */
  window: string;
  agent: string;
  agentName: string;
  pct: number;
  resetAt: string;
  resetUnix?: number;
}

/**
 * tightestWindow is the window closest to its limit.
 *
 * SESSION windows are excluded, the same exclusion `warnOf` makes on the Mac: a session
 * window resets within hours, so a high one is a normal working day, not news. When only
 * session windows exist the tightest of those is still better than nothing.
 */
export function isSessionWindowKind(kind?: string): boolean {
  return kind === 'session' || kind === 'session-model';
}

export function tightestWindow(u: UsageReport | null, zh = false): Tightest | null {
  const all = planByAgent(u, zh).flatMap(g =>
    g.windows.filter(w => !w.stale).map(w => ({
      window: w.name,
      kind: w.kind,
      agent: g.agent,
      agentName: g.name,
      pct: w.pct,
      resetAt: w.resetAt,
      resetUnix: w.resetUnix,
    })),
  );
  if (all.length === 0) return null;
  // By kind where the serve says it, by the printed word for an older serve.
  const weekly = all.filter(w => (w.kind ? !isSessionWindowKind(w.kind) : !/session|5h|5 小时|会话/i.test(w.window)));
  const pool = weekly.length > 0 ? weekly : all;
  return pool.reduce((a, b) => (b.pct > a.pct ? b : a));
}

/**
 * untilReset words the wait as a duration, from an epoch the report may or may not carry.
 *
 * "Sep 11 at 10:59pm" makes a reader do date arithmetic to answer "is that soon"; "1 天 7
 * 小时后" is the answer. Without `reset_unix` there is nothing to compute from and the
 * wall clock is returned unchanged — inventing a duration from a parsed English date
 * would be a guess about a timezone.
 */
export function untilReset(resetUnix: number | undefined, nowSecs: number, zh: boolean): string {
  if (!resetUnix || resetUnix <= nowSecs) return '';
  const mins = Math.round((resetUnix - nowSecs) / 60);
  if (mins < 60) return zh ? `${mins} 分钟后重置` : `resets in ${mins}m`;
  const h = Math.floor(mins / 60);
  const m = mins % 60;
  if (h < 24) {
    if (m === 0) return zh ? `${h} 小时后重置` : `resets in ${h}h`;
    return zh ? `${h} 小时 ${m} 分钟后重置` : `resets in ${h}h ${m}m`;
  }
  const d = Math.floor(h / 24);
  const hr = h % 24;
  if (hr === 0) return zh ? `${d} 天后重置` : `resets in ${d}d`;
  return zh ? `${d} 天 ${hr} 小时后重置` : `resets in ${d}d ${hr}h`;
}

/** Primary quota labels are shared by the lead and the provider rows. */
export function quotaWindowLabel(name: string, zh: boolean): string {
  return name.replace(/^week(?=$|[ (])|^本周(?=$|[（(])/, zh ? '周额度' : 'Weekly limit');
}

export function quotaResetCaption(resetAt: string, resetUnix: number | undefined, nowSecs: number, zh: boolean): string {
  const relative = untilReset(resetUnix, nowSecs, zh);
  if (relative) return [relative, resetAt].filter(Boolean).join(' · ');
  return resetAt ? (zh ? `重置于 ${resetAt}` : `Resets at ${resetAt}`) : '';
}

/**
 * splitSessions divides the list into the ones worth a row and the ones worth a count.
 *
 * A session that is warned or actually producing tokens is why the sheet was opened; one
 * sitting idle is history. Eighteen rows of history is a wall that hides both. The
 * warned ones are NEVER folded away — that is the whole reason `rankSessions` exists.
 */
export function splitSessions(rows: SessionRow[]): {shown: SessionRow[]; rest: SessionRow[]; restTok: number} {
  const shown = rows.filter(s => !!s.warn || s.rate > 0);
  const rest = rows.filter(s => !s.warn && s.rate <= 0);
  return {shown, rest, restTok: rest.reduce((n, s) => n + s.tok, 0)};
}

/**
 * machineWarn is the machine's own warning sentence, or "" when it has nothing to say.
 *
 * Worded here from `warn_key` and the readings, so the phone's language wins over the
 * serve's (a launchd serve has no language and said "disk getting low" under a Chinese
 * UI, 2026-09-15). An older serve sends no key: its own sentence is shown as before.
 */
export function machineWarn(m: ResourceReport['machine'] | null | undefined, zh = false): string {
  if (!m || (m.tier !== 'amber' && m.tier !== 'red')) return '';
  const gb = m.disk_free_gb;
  const load = m.load_ratio?.toFixed(1);
  const pct = m.battery?.percent;
  const free = gb == null ? '' : zh ? ` · 剩 ${gb}GB` : ` · ${gb}GB free`;
  const loaded = load == null ? '' : zh ? ` · ${load} 倍核数` : ` · ${load}×cores`;
  const charge = pct == null ? '' : ` · ${pct}%`;
  switch (m.warn_key) {
    case 'disk-critical':
      return (zh ? '磁盘告急' : 'disk critical') + free;
    case 'disk-low':
      return (zh ? '磁盘快满了' : 'disk getting low') + free;
    case 'memory-critical':
      return zh ? '内存告急' : 'memory critical';
    case 'memory-warn':
      return zh ? '内存吃紧' : 'memory warn';
    case 'load-critical':
      return (zh ? '负载告急' : 'load critical') + loaded;
    case 'load-high':
      return (zh ? '负载偏高' : 'load high') + loaded;
    case 'battery-critical':
      return (zh ? '电量告急' : 'battery critical') + charge;
    case 'battery-low':
      return (zh ? '电量偏低' : 'battery low') + charge;
  }
  return m.warn ?? '';
}

/**
 * windowName words a window from its kind: "本周（全部模型）" for what the agent printed
 * as "week (all models)". English keeps the agent's own label, and so does a window
 * whose kind the serve did not send (older serve, or a label of no known shape).
 *
 * The one exception in both languages is the five-hour window, which Claude prints as
 * "current session". On a gtmux screen that word already means a tmux session, and the
 * usage screen lists agent conversations beside it, so this names the window by its
 * length instead — the same wording the CLI uses (internal/limits.Name).
 */
export function windowName(w: {kind?: string; model?: string; label: string}, zh: boolean): string {
  if (w.kind === 'session') return zh ? '5 小时' : '5h';
  if (w.kind === 'session-model') return zh ? `5 小时（${w.model ?? ''}）` : `5h (${w.model ?? ''})`;
  if (!zh || !w.kind) return w.label;
  switch (w.kind) {
    case 'hour':
      return '每小时';
    case 'day':
      return '每日';
    case 'week':
      return '本周';
    case 'month':
      return '本月';
    case 'week-all':
      return '本周（全部模型）';
    case 'week-model':
      return `本周（${w.model ?? ''}）`;
  }
  return w.label;
}

/**
 * resetLabel is the reset time as the reader would write it: the agent's own words in
 * English ("Sep 18 at 10:59pm"), a local date in Chinese when the epoch is known
 * ("9月18日 22:59"), and the printed words again when it is not.
 */
export function resetLabel(resetAt: string, resetUnix: number | undefined, zh: boolean): string {
  if (!zh || !resetUnix) return resetAt;
  const d = new Date(resetUnix * 1000);
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  return `${d.getMonth() + 1}月${d.getDate()}日 ${hh}:${mm}`;
}

// MARK: tokens by day (usage-daily-totals)

/** One bar of the seven-day chart, ready to draw. */
export interface DayBar {
  date: string;
  /** Output tokens that day. */
  out: number;
  /** Bar height as a fraction of the tallest day, 0..1. */
  frac: number;
  /** Weekday initial in the reader's language ("M" / "一"). */
  weekday: string;
  today: boolean;
  /** Direct label on this bar: today's, and the tallest day's. */
  labelled: boolean;
}

export interface TokensView {
  today: number;
  week: number;
  bars: DayBar[];
  byAgent: {agent: string; name: string; today: number; week: number}[];
}

const weekdayEn = ['S', 'M', 'T', 'W', 'T', 'F', 'S'];
const weekdayZh = ['日', '一', '二', '三', '四', '五', '六'];

/**
 * tokensView turns `history` into the tokens block: two figures, seven bars, the week's
 * split per agent. Null when the serve carries no history (older than 1.0.23), so the
 * block is absent rather than a row of zeros.
 *
 * A single neutral series: colour is a status channel in this product, and one series
 * needs no legend — the title names it. Direct labels go on today and on the tallest
 * day only; a number on every bar is the anti-pattern the dataviz method names.
 */
export function tokensView(h: UsageHistory | null | undefined, zh: boolean): TokensView | null {
  if (!h || !h.days || h.days.length === 0) return null;
  const days = h.days;
  const max = days.reduce((m, d) => Math.max(m, d.out ?? 0), 0);
  const last = days[days.length - 1];
  const tallest = days.reduce((a, b) => ((b.out ?? 0) > (a.out ?? 0) ? b : a));
  const bars: DayBar[] = days.map(d => {
    const dt = new Date(d.date + 'T12:00:00');
    const wd = Number.isNaN(dt.getTime()) ? '' : (zh ? weekdayZh : weekdayEn)[dt.getDay()];
    const today = d.date === last.date;
    return {
      date: d.date,
      out: d.out ?? 0,
      frac: max > 0 ? (d.out ?? 0) / max : 0,
      weekday: wd,
      today,
      labelled: today || (d === tallest && (d.out ?? 0) > 0),
    };
  });
  return {
    today: h.today_out ?? last.out ?? 0,
    week: h.week_out ?? days.reduce((n, d) => n + (d.out ?? 0), 0),
    bars,
    byAgent: (h.by_agent ?? []).map(a => ({
      agent: a.agent_key,
      name: a.agent_name || a.agent_key,
      today: a.today_out ?? 0,
      week: a.week_out ?? 0,
    })),
  };
}

// MARK: plan window bars (usage-bar-tiers)

/**
 * QuotaTone is how one plan window's bar and figure are coloured.
 *
 * The bar takes the anatomy of claude.ai's plan usage page, which the commander pointed at
 * on 2026-09-17: a track in a pale wash of the fill's own colour with a hairline edge, and
 * rounded ends. The numbers are Claude's own plan, so reading them the way claude.ai draws
 * them costs nothing to learn. The colours follow the core's tier and nothing else: blue
 * for an ordinary window, amber for a window the core warns about, the status red for a
 * window at 100%, where the agents on that plan stop. Canvas: docs/design/mockup/usage-bars/.
 */
export interface QuotaTone {
  fill: string;
  track: string;
  /** The track's hairline edge; none when the fill covers the track. */
  edge: string | null;
  /** The figure's colour when it carries the tier; null keeps the page's own ink. */
  text: string | null;
}

export const QUOTA_BLUE = {light: '#4177D0', dark: '#5E8FE3'};

const rgba = (hex: string, a: number) =>
  `rgba(${parseInt(hex.slice(1, 3), 16)},${parseInt(hex.slice(3, 5), 16)},${parseInt(hex.slice(5, 7), 16)},${a})`;

/**
 * quotaTone colours a window from its tier. A serve older than the tier field sends none;
 * such a window at 100% is still full, because that is a fact about the number rather
 * than a judgement of it, and nothing is ever amber without the core saying so.
 */
export function quotaTone(tier: 'warn' | 'full' | undefined, pct: number, dark: boolean): QuotaTone {
  const wash = dark ? 0.24 : 0.22;
  const line = dark ? 0.32 : 0.3;
  if (tier === 'full' || pct >= 100) {
    return {fill: StatusColor.waiting, track: StatusColor.waiting, edge: null, text: StatusColor.waiting};
  }
  if (tier === 'warn') {
    return {fill: ERRORED_COLOR, track: rgba(ERRORED_COLOR, wash), edge: rgba(ERRORED_COLOR, line), text: dark ? ERRORED_COLOR : '#B45309'};
  }
  const blue = dark ? QUOTA_BLUE.dark : QUOTA_BLUE.light;
  return {fill: blue, track: rgba(blue, wash), edge: rgba(blue, line), text: null};
}

// MARK: the year at a glance (usage-activity)

/** GitHub's five greens, the palette the commander chose so the picture reads the same
 *  everywhere; level 0 is the surface's own faint ink so an empty day is quiet. */
export const ACTIVITY_RAMP = {
  light: ['#ebedf0', '#9be9a8', '#40c463', '#30a14e', '#216e39'],
  dark: ['rgba(255,255,255,0.07)', '#0e4429', '#006d32', '#26a641', '#39d353'],
};

export type ActivityMode = 'day' | 'week' | 'cum';

export interface ActivityCell {
  /** YYYY-MM-DD; '' for a calendar slot after today. */
  date: string;
  out: number;
  /** 0..4 against the window's peak; -1 for a slot after today (drawn empty). */
  level: number;
  today: boolean;
}

export interface ActivityWeekBar {
  /** Monday of the week, YYYY-MM-DD. */
  start: string;
  out: number;
  frac: number;
  level: number;
  current: boolean;
  /** Month label under the bar when the week holds a month's first days. */
  month: string;
}

export interface ActivityView {
  /** Three hero figures: today, this week, all since the ledger began. */
  figs: {value: number; key: string}[];
  /** The stats line: peak, streak, daily average, active days. */
  stats: string[];
  /** Rows Monday..Sunday, each `weeks` cells. */
  rows: {label: string; cells: ActivityCell[]}[];
  /** Month labels above the grid, by column index. */
  months: {col: number; label: string}[];
  weeks: number;
  weekBars: ActivityWeekBar[];
  /** Cumulative output, one point a day over the window, as fractions of the total. */
  cumulative: number[];
  cumulativeLabel: string;
  range: string;
}

const monthsEn = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const dayKey = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
const fromKey = (k: string) => new Date(k + 'T12:00:00');

/** activityLevel is a day's step on the ramp against the window's peak (0 = nothing). */
export function activityLevel(out: number, peak: number): number {
  if (out <= 0 || peak <= 0) return 0;
  const f = out / peak;
  return f <= 0.25 ? 1 : f <= 0.5 ? 2 : f <= 0.75 ? 3 : 4;
}

/**
 * activityView lays the ledger's series out as the calendar heatmap, the weekly bars and
 * the cumulative line, with the figures a reader asks of a year. `weeks` is how many
 * columns the surface has room for (20 on a phone, 44 on an iPad); `nowSecs` anchors
 * today so a test can pin the calendar.
 */
export function activityView(h: UsageHistory | null | undefined, zh: boolean, weeks: number, nowSecs: number): ActivityView | null {
  const a: UsageActivity | undefined = h?.activity;
  if (!a || !a.series || a.series.length === 0) return null;
  const byDay = new Map(a.series.map(d => [d.date, d.out]));
  const today = new Date(nowSecs * 1000);
  today.setHours(12, 0, 0, 0);
  const todayKey = dayKey(today);
  const dow = (today.getDay() + 6) % 7; // Monday = 0
  const start = new Date(today);
  start.setDate(today.getDate() - dow - (weeks - 1) * 7);
  const labels = zh ? ['一', '', '三', '', '五', '', '日'] : ['Mon', '', 'Wed', '', 'Fri', '', 'Sun'];
  const rows = labels.map((label, r) => ({
    label,
    cells: Array.from({length: weeks}, (_, w) => {
      const d = new Date(start);
      d.setDate(start.getDate() + w * 7 + r);
      if (d > today) return {date: '', out: 0, level: -1, today: false};
      const k = dayKey(d);
      const out = byDay.get(k) ?? 0;
      return {date: k, out, level: activityLevel(out, a.peak_out), today: k === todayKey};
    }),
  }));
  const months: {col: number; label: string}[] = [];
  let lastM = -1;
  for (let w = 0; w < weeks; w++) {
    const d = new Date(start);
    d.setDate(start.getDate() + w * 7);
    if (d.getMonth() !== lastM) {
      if (w > 0 || d.getDate() <= 7) months.push({col: w, label: zh ? `${d.getMonth() + 1}月` : monthsEn[d.getMonth()]});
      lastM = d.getMonth();
    }
  }
  // Weekly bars over the same columns.
  const weekBars: ActivityWeekBar[] = [];
  let maxWeek = 0;
  for (let w = 0; w < weeks; w++) {
    const s = new Date(start);
    s.setDate(start.getDate() + w * 7);
    let out = 0;
    let month = '';
    for (let r = 0; r < 7; r++) {
      const d = new Date(s);
      d.setDate(s.getDate() + r);
      if (d > today) break;
      out += byDay.get(dayKey(d)) ?? 0;
      if (d.getDate() === 1) month = zh ? `${d.getMonth() + 1}月` : monthsEn[d.getMonth()];
    }
    if (w === 0 && s.getDate() <= 7) month = zh ? `${s.getMonth() + 1}月` : monthsEn[s.getMonth()];
    maxWeek = Math.max(maxWeek, out);
    weekBars.push({start: dayKey(s), out, frac: 0, level: 0, current: w === weeks - 1, month});
  }
  for (const b of weekBars) {
    b.frac = maxWeek > 0 ? b.out / maxWeek : 0;
    b.level = activityLevel(b.out, maxWeek);
  }
  // Cumulative over the window, oldest first.
  const cumulative: number[] = [];
  let acc = 0;
  let windowTotal = 0;
  for (let i = 0; i < weeks * 7; i++) {
    const d = new Date(start);
    d.setDate(start.getDate() + i);
    if (d > today) break;
    acc += byDay.get(dayKey(d)) ?? 0;
    cumulative.push(acc);
  }
  windowTotal = acc;
  const cum = cumulative.map(v => (windowTotal > 0 ? v / windowTotal : 0));
  const fmtDate = (k: string) => {
    const d = fromKey(k);
    return zh ? `${d.getMonth() + 1}月${d.getDate()}日` : `${monthsEn[d.getMonth()]} ${d.getDate()}`;
  };
  const avg = a.days_known > 0 ? a.all_out / a.days_known : 0;
  const peakOn = a.peak_date ? ` · ${fmtDate(a.peak_date)}` : '';
  return {
    figs: [
      {value: h?.today_out ?? 0, key: zh ? '今天' : 'today'},
      {value: h?.week_out ?? 0, key: zh ? '近 7 天' : 'last 7 days'},
      {value: a.all_out, key: zh ? `自 ${fmtDate(a.since)}` : `since ${fmtDate(a.since)}`},
    ],
    stats: zh
      ? [`峰值 ${compactTok(a.peak_out)}${peakOn}`, `连续 ${a.streak} 天 · 最长 ${a.best_streak} 天`, `日均 ${compactTok(Math.round(avg))}`, `活跃 ${a.active_days} / ${a.days_known} 天`]
      : [`peak ${compactTok(a.peak_out)}${peakOn}`, `streak ${a.streak}d · best ${a.best_streak}d`, `${compactTok(Math.round(avg))} a day`, `${a.active_days} of ${a.days_known} day${a.days_known === 1 ? '' : 's'} active`],
    rows,
    months,
    weeks,
    weekBars,
    cumulative: cum,
    cumulativeLabel: compactTok(windowTotal),
    range: zh ? `最近 ${weeks} 周` : `last ${weeks} week${weeks === 1 ? '' : 's'}`,
  };
}

/** dayReadout is the line under the grid for a tapped day: date, total, and the split. */
export function dayReadout(h: UsageHistory | null | undefined, date: string, zh: boolean): string {
  const a = h?.activity;
  if (!a || !date) return '';
  const out = a.series.find(d => d.date === date)?.out ?? 0;
  const d = fromKey(date);
  const when = zh ? `${d.getMonth() + 1}月${d.getDate()}日` : `${monthsEn[d.getMonth()]} ${d.getDate()}`;
  const split = (h?.days ?? []).find(x => x.date === date)?.by_agent;
  const parts = split ? Object.entries(split).sort((x, y) => (y[1].out ?? 0) - (x[1].out ?? 0)).map(([k, c]) => `${k} ${compactTok(c.out ?? 0)}`) : [];
  return [when, compactTok(out), ...parts].join(' · ');
}

/** A capability gap is not a zero balance or evidence of a paid subscription. */
export function usageSourceNote(status: string | undefined, zh: boolean): string {
  switch (status) {
    case 'signed-out': return zh ? '未登录 DeepSeek Account' : 'Signed out of DeepSeek Account';
    case 'unverified-account': return zh ? '原生服务未提供可核对的账户标识，暂不展示余额。' : 'The native service supplied no verifiable account identity; balance is unavailable.';
    case 'unavailable': return zh ? '账户余额暂时无法读取。' : 'Account balance is temporarily unavailable.';
    default: return zh ? '尚未收到原生账户余额；API Key 和自定义 Provider 暂不支持。' : 'No native account balance received; API-key and custom providers are not supported yet.';
  }
}

export function recordedPlan(type: string, zh: boolean): string {
  const label = formatPlanBadge(type);
  return zh ? `记录的套餐：${label}` : `Recorded plan: ${label}`;
}

export function formatPlanBadge(type: string | undefined): string {
  if (!type) return '';
  const known = new Map([
    ['free', 'Free'],
    ['plus', 'Plus'],
    ['pro', 'Pro'],
    ['team', 'Team'],
    ['business', 'Business'],
    ['enterprise', 'Enterprise'],
    ['max', 'Max'],
  ]);
  return known.get(type.toLowerCase()) || type;
}

// MARK: agent scope, tailored capacity, and comparative analysis (usage-agent-scope-comparison)

/** Non-status editorial palette for multi-agent share bars (avoids red/amber/green/cyan status channels). */
export const COMPARE_SERIES_COLORS = {
  light: ['#4F46E5', '#2563EB', '#7C3AED', '#0F766E', '#64748B', '#9333EA'],
  dark: ['#818CF8', '#60A5FA', '#A78BFA', '#2DD4BF', '#94A3B8', '#C084FC'],
};

export type CompareMetric = '7d' | 'today' | 'io' | 'capacity';

export interface UsageAgentChoice {
  key: string;
  name: string;
  installed: boolean;
  account: 'quota' | 'balance' | 'unsupported';
  tokens: boolean;
  /** True when the agent has live/historical quota, balance, sessions, or recorded token output. */
  hasData: boolean;
  sessions: number;
  weekOut: number;
  tightestPct?: number;
  tier?: 'warn' | 'full';
}

const FALLBACK_AGENT_LABELS: Record<string, string> = {
  claude: 'Claude Code',
  codex: 'Codex',
  agy: 'Antigravity',
  kimi: 'Kimi Code',
  dsh: 'DeepSeek Harness',
  gemini: 'Gemini',
  cursor: 'Cursor',
  opencode: 'opencode',
  copilot: 'Copilot',
  kiro: 'Kiro',
};

export function discoverUsageAgents(u: UsageReport | null): UsageAgentChoice[] {
  if (!u) return [];
  const names = agentNames(u);
  const map = new Map<string, UsageAgentChoice>();
  const ensure = (key: string, label?: string): UsageAgentChoice => {
    let item = map.get(key);
    if (!item) {
      item = {
        key,
        name: label || names[key] || FALLBACK_AGENT_LABELS[key] || key,
        installed: false,
        account: 'unsupported',
        tokens: false,
        hasData: false,
        sessions: 0,
        weekOut: 0,
      };
      map.set(key, item);
    } else if (label && item.name === key) {
      item.name = label;
    }
    return item;
  };

  for (const src of u.sources ?? []) {
    if (!src.agent) continue;
    const item = ensure(src.agent, src.name);
    item.installed = src.installed;
    item.account = src.account;
    item.tokens = src.tokens;
  }
  for (const w of u.limits?.windows ?? []) {
    if (!w.agent) continue;
    const item = ensure(w.agent, w.agent_name);
    item.hasData = true;
    if (item.account === 'unsupported') item.account = 'quota';
    if (!w.stale) {
      if (item.tightestPct === undefined || w.pct_used > item.tightestPct) {
        item.tightestPct = w.pct_used;
      }
      if (w.tier === 'full' || w.pct_used >= 100) {
        item.tier = 'full';
      } else if (w.tier === 'warn' && item.tier !== 'full') {
        item.tier = 'warn';
      }
    }
  }
  for (const gap of u.limits?.unknown ?? []) {
    if (!gap.agent) continue;
    const item = ensure(gap.agent, gap.agent_name);
    item.hasData = true;
  }
  for (const b of u.limits?.balances ?? []) {
    if (!b.agent) continue;
    const item = ensure(b.agent, b.agent_name);
    item.hasData = true;
    if (item.account === 'unsupported') item.account = 'balance';
  }
  for (const h of u.history?.by_agent ?? []) {
    if (!h.agent_key) continue;
    const item = ensure(h.agent_key, h.agent_name);
    item.tokens = true;
    if ((h.week_out ?? 0) > 0 || (h.today_out ?? 0) > 0) item.hasData = true;
    item.weekOut = Math.max(item.weekOut, h.week_out ?? 0);
  }
  for (const s of u.sessions ?? []) {
    if (!s.agent_key) continue;
    const item = ensure(s.agent_key, s.agent);
    item.tokens = true;
    item.hasData = true;
    item.sessions += 1;
  }

  return Array.from(map.values()).sort((a, b) => {
    if (a.hasData !== b.hasData) return a.hasData ? -1 : 1;
    const aHasCap = a.tightestPct !== undefined || a.account === 'balance';
    const bHasCap = b.tightestPct !== undefined || b.account === 'balance';
    if (aHasCap !== bHasCap) return aHasCap ? -1 : 1;
    if (b.weekOut !== a.weekOut) return b.weekOut - a.weekOut;
    if (b.sessions !== a.sessions) return b.sessions - a.sessions;
    return a.name.localeCompare(b.name);
  });
}

/**
 * scopeUsageReport filters a UsageReport to the selected canonical agent keys,
 * recalculating daily totals, 7-day rollups, and the 366-day activity series.
 * When allowedKeys is null, returns u unchanged.
 */
export function scopeUsageReport(
  u: UsageReport | null,
  allowedKeys: Set<string> | null,
  nowSecs: number,
): UsageReport | null {
  if (!u || !allowedKeys) return u;
  const has = (k?: string) => (k ? allowedKeys.has(k) : false);

  const windows = (u.limits?.windows ?? []).filter(w => has(w.agent));
  const warnWin = windows.find(w => !w.stale && (w.tier === 'warn' || w.tier === 'full' || w.pct_used >= 100));
  const limits = u.limits
    ? {
        ...u.limits,
        windows,
        warn: warnWin?.label ?? '',
        unknown: (u.limits.unknown ?? []).filter(g => has(g.agent)),
        balances: (u.limits.balances ?? []).filter(b => has(b.agent)),
        dsh_account_status: allowedKeys.has('dsh') ? u.limits.dsh_account_status : undefined,
      }
    : undefined;

  let history = u.history;
  if (history) {
    const dayAgentFallback = new Map<string, Record<string, {out: number; in: number}>>();
    const scopedDays = (history.days ?? []).map(d => {
      if (!d.by_agent) {
        return {...d, out: 0, in: 0, by_agent: {}};
      }
      dayAgentFallback.set(d.date, d.by_agent);
      const nextBy: Record<string, {out: number; in: number}> = {};
      let out = 0;
      let inp = 0;
      for (const [k, c] of Object.entries(d.by_agent)) {
        if (!allowedKeys.has(k)) continue;
        nextBy[k] = c;
        out += c.out ?? 0;
        inp += c.in ?? 0;
      }
      return {date: d.date, out, in: inp, by_agent: nextBy};
    });
    const scopedByAgent = (history.by_agent ?? []).filter(a => has(a.agent_key));
    const todayOut = scopedDays.length > 0
      ? scopedDays[scopedDays.length - 1].out
      : scopedByAgent.reduce((n, a) => n + (a.today_out ?? 0), 0);
    const weekOut = scopedDays.length > 0
      ? scopedDays.reduce((n, d) => n + d.out, 0)
      : scopedByAgent.reduce((n, a) => n + (a.week_out ?? 0), 0);
    const todayIn = scopedDays.length > 0
      ? scopedDays[scopedDays.length - 1].in
      : scopedByAgent.reduce((n, a) => n + (a.today_in ?? 0), 0);
    const weekIn = scopedDays.length > 0
      ? scopedDays.reduce((n, d) => n + d.in, 0)
      : scopedByAgent.reduce((n, a) => n + (a.week_in ?? 0), 0);

    let scopedActivity: UsageActivity | undefined;
    if (history.activity) {
      const seriesMap = new Map<string, {out: number; by_agent: Record<string, number>}>();
      for (const item of history.activity.series ?? []) {
        const splitSrc = item.by_agent
          ?? Object.fromEntries(
            Object.entries(dayAgentFallback.get(item.date) ?? {}).map(([k, v]) => [k, v.out ?? 0]),
          );
        let out = 0;
        const kept: Record<string, number> = {};
        for (const [k, val] of Object.entries(splitSrc)) {
          if (allowedKeys.has(k) && val > 0) {
            kept[k] = val;
            out += val;
          }
        }
        if (out > 0) {
          seriesMap.set(item.date, {out, by_agent: kept});
        }
      }
      if (seriesMap.size > 0) {
        const dates = Array.from(seriesMap.keys()).sort();
        const first = fromKey(dates[0]);
        const today = new Date(nowSecs * 1000);
        today.setHours(12, 0, 0, 0);
        let endKey = dayKey(today);
        if (dates[dates.length - 1] > endKey) endKey = dates[dates.length - 1];
        const series: {date: string; out: number; by_agent?: Record<string, number>}[] = [];
        let allOut = 0;
        let peakOut = 0;
        let peakDate = '';
        let activeDays = 0;
        let daysKnown = 0;
        let streak = 0;
        let bestStreak = 0;
        for (const cur = new Date(first); ; cur.setDate(cur.getDate() + 1)) {
          const k = dayKey(cur);
          if (k > endKey) break;
          daysKnown += 1;
          const entry = seriesMap.get(k);
          if (entry && entry.out > 0) {
            series.push({date: k, out: entry.out, by_agent: entry.by_agent});
            allOut += entry.out;
            activeDays += 1;
            if (entry.out > peakOut) {
              peakOut = entry.out;
              peakDate = k;
            }
            streak += 1;
            if (streak > bestStreak) bestStreak = streak;
          } else if (k !== endKey) {
            streak = 0;
          }
        }
        scopedActivity = {
          since: dates[0],
          series,
          all_out: allOut,
          peak_out: peakOut,
          peak_date: peakDate || undefined,
          streak,
          best_streak: bestStreak,
          active_days: activeDays,
          days_known: daysKnown,
        };
      }
    }

    history = {
      ...history,
      days: scopedDays.length > 0 && weekOut > 0 ? scopedDays : [],
      today_out: todayOut,
      week_out: weekOut,
      today_in: todayIn,
      week_in: weekIn,
      by_agent: scopedByAgent,
      activity: scopedActivity,
    };
  }

  return {
    ...u,
    sources: (u.sources ?? []).filter(s => has(s.agent)),
    sessions: (u.sessions ?? []).filter(s => has(s.agent_key)),
    types: (u.types ?? []).filter(t => has(t.agent_key)),
    limits,
    history,
  };
}

export interface WindowPaceInfo {
  leftPct: number;
  elapsedPct?: number;
  paceState?: 'comfortable' | 'balanced' | 'ahead';
  paceLabel: string;
}

function windowSpanSecs(kind?: string, name?: string): number {
  switch (kind) {
    case 'hour':
      return 3600;
    case 'session':
    case 'session-model':
      return 5 * 3600;
    case 'day':
      return 86400;
    case 'week':
    case 'week-all':
    case 'week-model':
      return 7 * 86400;
    case 'month':
      return 30 * 86400;
  }
  const n = (name ?? '').toLowerCase();
  if (n.includes('5h') || n.includes('5 小时') || n.includes('session')) return 5 * 3600;
  if (n.includes('week') || n.includes('周')) return 7 * 86400;
  if (n.includes('day') || n.includes('日')) return 86400;
  return 0;
}

export function windowPaceInfo(
  kind: string | undefined,
  name: string,
  pctUsed: number,
  resetUnix: number | undefined,
  nowSecs: number,
  zh: boolean,
): WindowPaceInfo {
  const clamped = Math.max(0, Math.min(100, pctUsed));
  const leftPct = Math.max(0, 100 - clamped);
  const span = windowSpanSecs(kind, name);
  if (!span || !resetUnix || resetUnix <= nowSecs) {
    return {leftPct, paceLabel: ''};
  }
  const rem = resetUnix - nowSecs;
  if (rem > span) {
    return {leftPct, paceLabel: ''};
  }
  const elapsedPct = Math.round(Math.max(0, Math.min(100, ((span - rem) / span) * 100)));
  const delta = clamped - elapsedPct;
  let paceState: 'comfortable' | 'balanced' | 'ahead' = 'balanced';
  let verdict = zh ? '节奏均衡' : 'on pace';
  if (delta >= 15) {
    paceState = 'ahead';
    verdict = zh ? '消耗快于时间进度' : 'ahead of reset pace';
  } else if (delta <= -10) {
    paceState = 'comfortable';
    verdict = zh ? '余量充裕' : 'comfortable headroom';
  }
  const paceLabel = zh
    ? `周期已过 ${elapsedPct}% · ${verdict}`
    : `${elapsedPct}% of window elapsed · ${verdict}`;
  return {leftPct, elapsedPct, paceState, paceLabel};
}

export interface ContextCapacityCard {
  agent: string;
  name: string;
  sessions: number;
  liveRate: number;
  peakCtxPct: number;
  hasWarn: boolean;
  weekOut: number;
  scopeNote: string;
}

/**
 * contextCapacityCards builds capacity cards for selected token-tracked agents that
 * expose per-session context windows and token burn without a local provider quota API
 * (such as Antigravity and Kimi Code), so every active agent's limit model is visible.
 */
export function contextCapacityCards(u: UsageReport | null, zh: boolean): ContextCapacityCard[] {
  if (!u) return [];
  const names = agentNames(u);
  const covered = new Set<string>(['claude', 'codex', 'dsh']);
  for (const src of u.sources ?? []) {
    if (src.agent && src.account !== 'unsupported') covered.add(src.agent);
  }
  for (const w of u.limits?.windows ?? []) {
    if (w.agent && !w.stale) covered.add(w.agent);
  }
  for (const b of u.limits?.balances ?? []) {
    if (b.agent) covered.add(b.agent);
  }
  for (const g of u.limits?.unknown ?? []) {
    if (g.agent) covered.add(g.agent);
  }

  const byAgent = new Map<string, {sessions: number; liveRate: number; peakCtxPct: number; hasWarn: boolean; weekOut: number}>();
  for (const s of u.sessions ?? []) {
    if (!s.agent_key || covered.has(s.agent_key)) continue;
    const cur = byAgent.get(s.agent_key) ?? {sessions: 0, liveRate: 0, peakCtxPct: 0, hasWarn: false, weekOut: 0};
    cur.sessions += 1;
    cur.liveRate += s.rate ?? 0;
    const ctxPct = Math.max(0, Math.min(100, Math.floor((s.ctx ?? 0) * 100)));
    if (ctxPct > cur.peakCtxPct) cur.peakCtxPct = ctxPct;
    if (s.usage_warn) cur.hasWarn = true;
    byAgent.set(s.agent_key, cur);
  }
  for (const h of u.history?.by_agent ?? []) {
    if (!h.agent_key || covered.has(h.agent_key)) continue;
    const src = (u.sources ?? []).find(x => x.agent === h.agent_key);
    if (src && src.account !== 'unsupported') continue;
    const cur = byAgent.get(h.agent_key);
    if (cur) {
      cur.weekOut = h.week_out ?? 0;
    } else if ((h.week_out ?? 0) > 0 && (!src || src.account === 'unsupported')) {
      byAgent.set(h.agent_key, {sessions: 0, liveRate: 0, peakCtxPct: 0, hasWarn: false, weekOut: h.week_out ?? 0});
    }
  }

  return Array.from(byAgent.entries())
    .map(([agent, d]) => ({
      agent,
      name: names[agent] || FALLBACK_AGENT_LABELS[agent] || agent,
      sessions: d.sessions,
      liveRate: d.liveRate,
      peakCtxPct: d.peakCtxPct,
      hasWarn: d.hasWarn,
      weekOut: d.weekOut,
      scopeNote: zh
        ? '上下文窗口容量 · 本地无订阅额度接口'
        : 'Session context limit · no local account quota',
    }))
    .sort((a, b) => b.sessions - a.sessions || b.weekOut - a.weekOut || a.name.localeCompare(b.name));
}

export interface AgentComparisonRow {
  agent: string;
  name: string;
  colorIndex: number;
  todayOut: number;
  weekOut: number;
  todayIn: number;
  weekIn: number;
  dailyAvgOut: number;
  todayVsAvgRatio: number;
  ioRatio: number;
  share7dPct: number;
  shareTodayPct: number;
  sessions: number;
  liveRate: number;
  peakCtxPct: number;
  tightestQuotaPct?: number;
  tightestQuotaLeftPct?: number;
  planBadge?: string;
}

export interface AgentComparisonView {
  rows: AgentComparisonRow[];
  total7dOut: number;
  totalTodayOut: number;
  total7dIn: number;
  insights: string[];
}

export function buildAgentComparison(
  u: UsageReport | null,
  nowSecs: number,
  zh: boolean,
): AgentComparisonView | null {
  if (!u) return null;
  const names = agentNames(u);
  const keys = new Set<string>();
  for (const h of u.history?.by_agent ?? []) if (h.agent_key) keys.add(h.agent_key);
  for (const w of u.limits?.windows ?? []) if (w.agent && !w.stale) keys.add(w.agent);
  for (const s of u.sessions ?? []) if (s.agent_key) keys.add(s.agent_key);
  if (keys.size === 0) return null;

  const histBy = new Map((u.history?.by_agent ?? []).map(a => [a.agent_key, a]));
  const sessStats = new Map<string, {sessions: number; rate: number; peakCtx: number}>();
  for (const s of u.sessions ?? []) {
    if (!s.agent_key) continue;
    const cur = sessStats.get(s.agent_key) ?? {sessions: 0, rate: 0, peakCtx: 0};
    cur.sessions += 1;
    cur.rate += s.rate ?? 0;
    const c = Math.max(0, Math.min(100, Math.floor((s.ctx ?? 0) * 100)));
    if (c > cur.peakCtx) cur.peakCtx = c;
    sessStats.set(s.agent_key, cur);
  }

  const quotaBy = new Map<string, {pct: number; plan?: string; resetUnix?: number; kind?: string; name: string}>();
  for (const w of u.limits?.windows ?? []) {
    if (!w.agent || w.stale) continue;
    const cur = quotaBy.get(w.agent);
    const isSession = isSessionWindowKind(w.kind);
    const curIsSession = cur ? isSessionWindowKind(cur.kind) : true;
    if (!cur || (!isSession && curIsSession) || (isSession === curIsSession && w.pct_used > cur.pct)) {
      quotaBy.set(w.agent, {
        pct: w.pct_used,
        plan: w.plan_type,
        resetUnix: w.reset_unix,
        kind: w.kind,
        name: w.label,
      });
    }
  }

  const rawRows = Array.from(keys).map(agent => {
    const h = histBy.get(agent);
    const ss = sessStats.get(agent);
    const q = quotaBy.get(agent);
    const todayOut = h?.today_out ?? 0;
    const weekOut = h?.week_out ?? 0;
    const todayIn = h?.today_in ?? 0;
    const weekIn = h?.week_in ?? 0;
    const dailyAvgOut = Math.round(weekOut / 7);
    const todayVsAvgRatio = dailyAvgOut > 0 ? todayOut / dailyAvgOut : 0;
    const ioRatio = weekOut > 0 && weekIn > 0 ? weekIn / weekOut : 0;
    return {
      agent,
      name: h?.agent_name || names[agent] || FALLBACK_AGENT_LABELS[agent] || agent,
      todayOut,
      weekOut,
      todayIn,
      weekIn,
      dailyAvgOut,
      todayVsAvgRatio,
      ioRatio,
      sessions: ss?.sessions ?? 0,
      liveRate: ss?.rate ?? 0,
      peakCtxPct: ss?.peakCtx ?? 0,
      tightestQuotaPct: q?.pct,
      tightestQuotaLeftPct: q ? Math.max(0, 100 - Math.min(100, q.pct)) : undefined,
      planBadge: formatPlanBadge(q?.plan),
      quotaMeta: q,
    };
  });

  rawRows.sort((a, b) => {
    if (b.weekOut !== a.weekOut) return b.weekOut - a.weekOut;
    if (b.todayOut !== a.todayOut) return b.todayOut - a.todayOut;
    if ((b.tightestQuotaPct ?? -1) !== (a.tightestQuotaPct ?? -1)) {
      return (b.tightestQuotaPct ?? -1) - (a.tightestQuotaPct ?? -1);
    }
    if (b.sessions !== a.sessions) return b.sessions - a.sessions;
    return a.name.localeCompare(b.name);
  });

  const total7dOut = rawRows.reduce((n, r) => n + r.weekOut, 0);
  const totalTodayOut = rawRows.reduce((n, r) => n + r.todayOut, 0);
  const total7dIn = rawRows.reduce((n, r) => n + r.weekIn, 0);

  const rows: AgentComparisonRow[] = rawRows.map((r, idx) => ({
    agent: r.agent,
    name: r.name,
    colorIndex: idx % COMPARE_SERIES_COLORS.light.length,
    todayOut: r.todayOut,
    weekOut: r.weekOut,
    todayIn: r.todayIn,
    weekIn: r.weekIn,
    dailyAvgOut: r.dailyAvgOut,
    todayVsAvgRatio: r.todayVsAvgRatio,
    ioRatio: r.ioRatio,
    share7dPct: total7dOut > 0 ? Math.round((r.weekOut / total7dOut) * 100) : 0,
    shareTodayPct: totalTodayOut > 0 ? Math.round((r.todayOut / totalTodayOut) * 100) : 0,
    sessions: r.sessions,
    liveRate: r.liveRate,
    peakCtxPct: r.peakCtxPct,
    tightestQuotaPct: r.tightestQuotaPct,
    tightestQuotaLeftPct: r.tightestQuotaLeftPct,
    planBadge: r.planBadge || undefined,
  }));

  const insights: string[] = [];
  const with7d = rows.filter(r => r.weekOut > 0);
  const withToday = [...rows].filter(r => r.todayOut > 0).sort((a, b) => b.todayOut - a.todayOut);
  if (with7d.length >= 2) {
    const top7d = with7d[0];
    const topToday = withToday[0];
    if (topToday && topToday.agent !== top7d.agent) {
      insights.push(
        zh
          ? `主力切换：近 7 天 ${top7d.name} 占输出 ${top7d.share7dPct}%（${compactTok(top7d.weekOut)}），今日主要由 ${topToday.name} 承担（${topToday.shareTodayPct}% · ${compactTok(topToday.todayOut)}）。`
          : `Workload shift: ${top7d.name} produced ${top7d.share7dPct}% of 7d output (${compactTok(top7d.weekOut)}), while ${topToday.name} leads today (${topToday.shareTodayPct}% · ${compactTok(topToday.todayOut)}).`,
      );
    } else {
      const runner = with7d[1];
      insights.push(
        zh
          ? `输出分布：${top7d.name} 占近 7 天输出的 ${top7d.share7dPct}%（${compactTok(top7d.weekOut)}），其次为 ${runner.name}（${runner.share7dPct}% · ${compactTok(runner.weekOut)}）。`
          : `Output split: ${top7d.name} accounts for ${top7d.share7dPct}% of 7d output (${compactTok(top7d.weekOut)}), followed by ${runner.name} (${runner.share7dPct}% · ${compactTok(runner.weekOut)}).`,
      );
    }
  } else if (with7d.length === 1 && with7d[0].todayVsAvgRatio >= 1.35) {
    const solo = with7d[0];
    insights.push(
      zh
        ? `今日活跃度高于日均：${solo.name} 今日输出 ${compactTok(solo.todayOut)}，约为近 7 日均值（${compactTok(solo.dailyAvgOut)}/天）的 ${solo.todayVsAvgRatio.toFixed(1)} 倍。`
        : `Above daily pace: ${solo.name} generated ${compactTok(solo.todayOut)} today, ${solo.todayVsAvgRatio.toFixed(1)}× its 7d daily average (${compactTok(solo.dailyAvgOut)}/d).`,
    );
  }

  const quotaRows = rawRows.filter(r => r.tightestQuotaPct !== undefined);
  if (quotaRows.length >= 2) {
    const byUsed = [...quotaRows].sort((a, b) => (b.tightestQuotaPct ?? 0) - (a.tightestQuotaPct ?? 0));
    const tightest = byUsed[0];
    const roomiest = byUsed[byUsed.length - 1];
    if (tightest.agent !== roomiest.agent) {
      insights.push(
        zh
          ? `额度余量对比：${roomiest.name} 余量最充足（剩 ${roomiest.tightestQuotaLeftPct}%），${tightest.name} 当前已用 ${tightest.tightestQuotaPct}%。`
          : `Headroom comparison: ${roomiest.name} has the most quota remaining (${roomiest.tightestQuotaLeftPct}% left), while ${tightest.name} is at ${tightest.tightestQuotaPct}% used.`,
      );
    }
  } else if (quotaRows.length === 1) {
    const qRow = quotaRows[0];
    const pace = windowPaceInfo(qRow.quotaMeta?.kind, qRow.quotaMeta?.name ?? '', qRow.tightestQuotaPct ?? 0, qRow.quotaMeta?.resetUnix, nowSecs, zh);
    if (pace.paceLabel) {
      insights.push(
        zh
          ? `额度节奏：${qRow.name} 剩余 ${pace.leftPct}%（${pace.paceLabel}）。`
          : `Quota pace: ${qRow.name} has ${pace.leftPct}% left (${pace.paceLabel}).`,
      );
    }
  }

  const ctxSorted = [...rows].filter(r => r.peakCtxPct > 0 || r.liveRate > 0).sort((a, b) => b.peakCtxPct - a.peakCtxPct || b.liveRate - a.liveRate);
  if (ctxSorted.length > 0 && (rows.length >= 2 || ctxSorted[0].peakCtxPct >= 60)) {
    const highestCtx = ctxSorted[0];
    const fastest = [...rows].filter(r => r.liveRate > 0).sort((a, b) => b.liveRate - a.liveRate)[0];
    const parts: string[] = [];
    if (highestCtx.peakCtxPct > 0) {
      parts.push(
        zh
          ? `${highestCtx.name} 峰值上下文最高（${highestCtx.peakCtxPct}%）`
          : `${highestCtx.name} holds the fullest session context (${highestCtx.peakCtxPct}%)`,
      );
    }
    if (fastest) {
      parts.push(
        zh
          ? `当前生成最快为 ${fastest.name}（${compactTok(fastest.liveRate)}/m）`
          : `${fastest.name} is generating fastest (${compactTok(fastest.liveRate)}/m)`,
      );
    }
    if (parts.length > 0) {
      insights.push(zh ? `实时负载：${parts.join('；')}。` : `Live load: ${parts.join('; ')}.`);
    }
  }

  return {
    rows,
    total7dOut,
    totalTodayOut,
    total7dIn,
    insights: insights.slice(0, 3),
  };
}
