// Build the Live Activity's listed sessions and tally from the agent set — the
// exact same shape + ordering the Go push side produces (internal/server/events.go),
// so the lock screen looks identical whether updated from foreground or background push.

import {Agent, statusOnlyDesktop} from '../api/types';

export interface ActivityItem {
  title: string;
  status: string; // waiting | error | working | bg | running
  since: number; // epoch seconds the state started; 0 if unknown
  paneId?: string;
  agent?: string;
}

export interface ActivityTallySummary {
  waiting: number;
  working: number;
  idle: number;
  errored: number;
  bg: number;
  running: number;
  waitingTitle: string;
  waitingSession: string;
  waitingPane: string;
  waitingAgent: string;
  items: ActivityItem[];
  more: number;
}

const MAX_ITEMS = 3;
const MAX_WAITING_TITLE_CHARS = 120;
const MAX_WAITING_SESSION_CHARS = 64;
const MAX_ITEM_TITLE_CHARS = 96;

function clampText(text: string, max: number): string {
  if (text.length <= max) return text;
  return text.slice(0, max - 1) + '…';
}

export function canonicalAgentKey(name?: string): string {
  const s = (name ?? '').trim().toLowerCase();
  if (!s) return '';
  if (s.includes('claude')) return 'claude';
  if (s.includes('codex')) return 'codex';
  if (s.includes('gemini')) return 'gemini';
  if (s.includes('opencode')) return 'opencode';
  if (s.includes('antigravity') || s === 'agy') return 'agy';
  if (s.includes('kimi')) return 'kimi';
  if (s.includes('grok')) return 'grok';
  if (s.includes('glm')) return 'glm';
  if (s === 'dsh' || s.includes('desktop')) return 'dsh';
  return '';
}

// The rows the lock screen is ABOUT: your worker agents. Excludes supervisor,
// watched plain panes, and unfollowed status-only desktop rows (matching Go).
export function isWorkerRow(a: Agent): boolean {
  return a.role !== 'supervisor' && !a.watched && !statusOnlyDesktop(a);
}

function sessionOf(a: Agent): string {
  if (a.session) return a.session;
  if (a.loc) {
    const idx = a.loc.indexOf(':');
    return idx > 0 ? a.loc.slice(0, idx) : a.loc;
  }
  return a.agent || '';
}

export function summarizeActivityTally(agents: Agent[]): ActivityTallySummary {
  const byRecent = (a: Agent, b: Agent) => (b.since ?? 0) - (a.since ?? 0); // newest first
  const rows = agents.filter(isWorkerRow);

  const waiters: Agent[] = [];
  const erroredRows: Agent[] = [];
  const workers: Agent[] = [];
  const bgRows: Agent[] = [];
  const runningRows: Agent[] = [];
  let idle = 0;

  for (const a of rows) {
    if (a.status === 'waiting') {
      waiters.push(a);
    } else if (a.error) {
      erroredRows.push(a);
    } else if (a.status === 'working') {
      workers.push(a);
    } else if (a.bg) {
      bgRows.push(a);
    } else if (a.status === 'running') {
      runningRows.push(a);
    } else {
      idle++;
    }
  }

  waiters.sort(byRecent);
  erroredRows.sort(byRecent);
  workers.sort(byRecent);
  bgRows.sort(byRecent);
  runningRows.sort(byRecent);

  const top = waiters[0];
  const waitingSession = top ? clampText(sessionOf(top), MAX_WAITING_SESSION_CHARS) : '';
  // Match Go events.go: leave waitingTitle empty when task is empty rather than
  // repeating the session name in both headline and subtitle.
  const waitingTitle = top ? clampText(top.task || '', MAX_WAITING_TITLE_CHARS) : '';
  const waitingPane = top?.pane_id ?? '';
  const waitingAgent = top ? canonicalAgentKey(top.agent) : '';

  const tagged: Array<{a: Agent; status: string}> = [
    ...waiters.map(a => ({a, status: 'waiting'})),
    ...erroredRows.map(a => ({a, status: 'error'})),
    ...workers.map(a => ({a, status: 'working'})),
    ...bgRows.map(a => ({a, status: 'bg'})),
    ...runningRows.map(a => ({a, status: 'running'})),
  ];

  const items: ActivityItem[] = tagged.slice(0, MAX_ITEMS).map(({a, status}) => {
    const agentKey = canonicalAgentKey(a.agent);
    return {
      title: clampText(a.task || sessionOf(a) || a.agent, MAX_ITEM_TITLE_CHARS),
      status,
      since: a.since ?? 0,
      ...(a.pane_id ? {paneId: a.pane_id} : {}),
      ...(agentKey ? {agent: agentKey} : {}),
    };
  });
  const more = Math.max(0, tagged.length - items.length);

  return {
    waiting: waiters.length,
    working: workers.length,
    idle,
    errored: erroredRows.length,
    bg: bgRows.length,
    running: runningRows.length,
    waitingTitle,
    waitingSession,
    waitingPane,
    waitingAgent,
    items,
    more,
  };
}

export function buildActivityItems(agents: Agent[]): {items: ActivityItem[]; more: number} {
  const {items, more} = summarizeActivityTally(agents);
  return {items, more};
}
