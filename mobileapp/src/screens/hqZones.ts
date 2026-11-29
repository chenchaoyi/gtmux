// hqZones — the HQ command page's pure logic (hq-command-page), kept out of the view so
// it can be tested without a renderer.
//
// The page exists to answer what the RADAR cannot: what does the supervisor think is
// going on, what is actually blocked on me, and what has happened. Everything here
// derives those three answers deterministically from `/api/digest` and
// `/api/hq/{board,events}` — no LLM, no guessing.

import {DigestRow, HQEvent} from '../api/client';

// Zone is which body the page is showing. The command bar spans all three.
// `acts` was `activity` while it showed the FLEET's lifecycle; it now shows what the
// SUPERVISOR did, and a key that names the old content is drift waiting to mislead.
export type Zone = 'calls' | 'console';

// workerRows drops the supervisor: HQ is the meta-layer and must never appear as one
// more session inside its own page.
export function workerRows(digest: DigestRow[]): DigestRow[] {
  return digest.filter(r => r.role !== 'supervisor');
}

// decisions are the sessions actually blocked on the user, oldest-waiting first — the
// one who has been stuck longest is the one to unblock.
/**
 * running are the sessions mid-turn, newest first.
 *
 * For the quiet state: when nothing needs the user, what IS happening is the honest
 * answer, and "nothing needs attention" alone leaves the zone saying nothing at the moment it
 * is most often read.
 */
export function running(digest: DigestRow[]): DigestRow[] {
  return digest
    .filter(r => r.status === 'working')
    .slice()
    .sort((a, b) => (b.since ?? 0) - (a.since ?? 0));
}

export function decisions(digest: DigestRow[]): DigestRow[] {
  return workerRows(digest)
    .filter(r => r.status === 'waiting')
    .sort((a, b) => (a.since ?? 0) - (b.since ?? 0));
}

export function fleetCounts(digest: DigestRow[]): {waiting: number; working: number; idle: number} {
  const rows = workerRows(digest);
  const n = (s: string) => rows.filter(r => r.status === s).length;
  return {waiting: n('waiting'), working: n('working'), idle: n('idle')};
}

// sessionName is the human handle for a row: the session part of `session:window.pane`.
export function sessionName(row: DigestRow): string {
  const loc = row.loc ?? '';
  return loc.split(':')[0] || loc || row.pane_id || row.agent;
}

// windowNo is the tmux window number ("" when the locator doesn't carry one) — the
// handle you actually type at a keyboard, worth showing next to the name.
export function windowNo(row: DigestRow): string {
  const wp = (row.loc ?? '').split(':')[1];
  return wp ? wp.split('.')[0] : '';
}

// assessment is the page's headline: the deterministic chief-of-staff conclusion.
//
// It RENDERS the core's verdict rather than deriving one. "Single-source in spirit" is
// what this used to claim, and spirit was not enough: deriving it here meant considering
// only the rows this page displays, so the supervisor's OWN waiting state and the
// machine's resource tier were both invisible to it. On a machine at its red tier the
// menu bar said "machine under pressure" while this line said "all normal — nothing needs
// you", about one fleet at one moment.
//
// The wording stays local because the reader's language is a device setting; only the
// judgment travels (see HQVerdict). An older core sends no verdict, so the previous local
// derivation remains as the fallback — it is incomplete, not wrong.
export function assessment(digest: DigestRow[], zh: boolean): string {
  const v = digest.find(r => r.role === 'supervisor')?.verdict;
  if (v) return verdictSentence(v, zh);
  return localAssessment(digest, zh);
}

// verdictSentence writes the core's verdict in the reader's language.
export function verdictSentence(v: NonNullable<DigestRow['verdict']>, zh: boolean): string {
  switch (v.state) {
    case 'hq_call':
      return zh ? '需要确认' : 'needs confirmation';
    case 'needs_you': {
      const name = v.first ?? '';
      if (v.waiting > 1) return zh ? `${v.waiting} 个会话待处理` : `${v.waiting} sessions need attention`;
      const rest = Math.max(0, v.workers - 1);
      if (rest > 0) return zh ? `${name} 待处理 · 其余 ${rest} 个正常` : `${name} needs attention · ${rest} other${rest === 1 ? '' : 's'} normal`;
      return zh ? `${name} 待处理` : `${name} needs attention`;
    }
    case 'resource':
      // Cause-agnostic: the red tier can be disk, memory, load or a draining battery.
      return zh ? '机器资源紧张' : 'machine under pressure';
    case 'working':
    case 'normal':
    default:
      if (v.workers === 0) return zh ? '暂无其它 agent 会话' : 'no other agent sessions';
      return zh ? '运行正常 · 无需处理' : 'all normal · no action needed';
  }
}

// localAssessment is the pre-verdict derivation, kept for an older core. It cannot see
// the supervisor's own state or the machine's, which is exactly why the verdict moved.
function localAssessment(digest: DigestRow[], zh: boolean): string {
  const workers = workerRows(digest);
  const waiting = decisions(digest);
  if (workers.length === 0) return zh ? '暂无其它 agent 会话' : 'no other agent sessions';
  if (waiting.length === 0) return zh ? '运行正常 · 无需处理' : 'all normal · no action needed';
  const name = sessionName(waiting[0]);
  if (waiting.length === 1) {
    const rest = workers.length - 1;
    if (rest > 0) {
      return zh ? `${name} 待处理 · 其余 ${rest} 个正常` : `${name} needs attention · ${rest} other${rest === 1 ? '' : 's'} normal`;
    }
    return zh ? `${name} 待处理` : `${name} needs attention`;
  }
  return zh ? `${waiting.length} 个会话待处理` : `${waiting.length} sessions need attention`;
}

// askOf is what a decision card puts in its body: the pending question when the hook
// captured one, else the goal, else an honest "we know it's blocked but not on what" —
// never an empty card.
export function askOf(row: DigestRow, zh: boolean): string {
  if (row.ask) return row.ask;
  if (row.goal) return row.goal;
  return zh ? '未获取具体问题，请打开会话查看' : 'No question captured. Open the session for details.';
}

// eventPhrase renders one ledger record as a human clause. The ledger's own `Format` is
// a terminal log line (`HH:MM:SS state·kind loc agent (event)`); a phone reader needs
// prose, and the record already carries everything needed to write it deterministically.
export function eventPhrase(e: HQEvent, zh: boolean): string {
  switch (e.event) {
    case 'Waiting':
      if (e.kind) {
        const k = zh
          ? {permission: '待授权', plan: '待审阅计划', question: '待回答'}[e.kind] ?? '待处理'
          : {permission: 'awaiting permission', plan: 'awaiting plan review', question: 'awaiting an answer'}[e.kind] ??
            'needs attention';
        return k;
      }
      return zh ? '待处理' : 'needs attention';
    case 'Stop':
      if (e.class === 'asking') return zh ? '本轮以提问结束' : 'ended on a question';
      return zh ? '本轮结束' : 'finished a turn';
    case 'StopFailure':
      return zh ? '本轮异常终止' : 'a turn crashed';
    case 'UserPromptSubmit':
      return e.origin === 'instruction' ? (zh ? '收到指令' : 'got an instruction') : zh ? '收到输入' : 'got input';
    case 'SessionStart':
      return zh ? '新会话' : 'session started';
    case 'SessionEnd':
      return zh ? '会话结束' : 'session ended';
    case 'Resumed':
      return zh ? '接回会话' : 'session resumed';
    case 'PreCompact':
      return zh ? '上下文压缩' : 'context compacted';
    default:
      return e.event;
  }
}

// eventSession is the handle shown on a feed line.
export function eventSession(e: HQEvent): string {
  return e.session || (e.loc ?? '').split(':')[0] || e.pane || e.agent || '';
}

// hasNewActivity reports whether the feed's newest record is one the user hasn't seen,
// so the activity tab can carry a dot while they're on another zone. Compared by `seq`
// (the ledger's total order); a ledger without seq falls back to the timestamp.
export function hasNewActivity(events: HQEvent[], seenMark: number): boolean {
  if (events.length === 0) return false;
  return eventMark(events[0]) > seenMark;
}

export function eventMark(e: HQEvent): number {
  return e.seq && e.seq > 0 ? e.seq : e.ts;
}

// initialZone: opening HQ while a session is blocked means the block is why you opened
// it. Otherwise the console — the thing you came to talk to.
export function initialZone(digest: DigestRow[]): Zone {
  return decisions(digest).length > 0 ? 'calls' : 'console';
}

// relTime is the compact "since" label used across the page (40s / 4m / 1h / 2d).
export function relTime(since: number | undefined, nowSecs: number): string {
  if (!since) return '';
  const s = Math.max(0, Math.floor(nowSecs) - since);
  if (s < 60) return `${s}s`;
  if (s < 3600) return `${Math.floor(s / 60)}m`;
  if (s < 86400) return `${Math.floor(s / 3600)}h`;
  return `${Math.floor(s / 86400)}d`;
}

// boardAge is the freshness ALONE. Both places that show it — the header's `BOARD` row
// and the reader sheet — already name the board in their own furniture, so a value that
// says "situation board · 1m ago" prints the noun twice on one line. How stale it is has
// to be visible in both (a board is a human synthesis, so its age is part of how much to
// trust it); its name does not.
export function boardAge(updatedAt: number | undefined, nowSecs: number, zh: boolean): string {
  if (!updatedAt) return zh ? '时间未知' : 'age unknown';
  const ago = relTime(updatedAt, nowSecs);
  return zh ? `${ago}前更新` : `updated ${ago} ago`;
}

export function relativePast(since: number | undefined, nowSecs: number, zh: boolean): string {
  if (!since) return '';
  const s = Math.max(0, Math.floor(nowSecs) - since);
  if (s < 60) return zh ? '刚刚' : 'just now';
  if (s < 3600) return zh ? `${Math.floor(s / 60)} 分钟前` : `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return zh ? `${Math.floor(s / 3600)} 小时前` : `${Math.floor(s / 3600)}h ago`;
  return zh ? `${Math.floor(s / 86400)} 天前` : `${Math.floor(s / 86400)}d ago`;
}

export function updatedAgo(updatedAt: number | undefined, nowSecs: number, zh: boolean): string {
  if (!updatedAt) return '';
  const s = Math.max(0, Math.floor(nowSecs) - updatedAt);
  if (s < 60) return zh ? '刚刚更新' : 'Updated just now';
  const ago = relativePast(updatedAt, nowSecs, zh);
  return zh ? `${ago}更新` : `Updated ${ago}`;
}

// planLabel compacts a usage window for the status strip, KEEPING whose plan it is:
// "claude week (all models)" → "claude wk", "codex week" → "codex wk",
// "claude week (fable)" → "claude Fable", "claude session" → "claude 5h".
//
// The agent is taken from the FIELD, never guessed off the front of the label — the
// first word of "week (all models)" is not an agent, and a serve older than 0.93
// sends the window name alone. Compacting the whole string was the bug this
// replaces: "claude week (all models)" matched the model-window rule and came out
// as "wk", silently dropping the very prefix that says whose plan it is.
export function planLabel(w: {label: string; agent?: string}, zh: boolean): string {
  const win =
    w.agent && w.label.startsWith(w.agent + ' ') ? w.label.slice(w.agent.length + 1) : w.label;
  const short = compactWindow(win, zh);
  return w.agent ? `${w.agent} ${short}` : short;
}

function compactWindow(win: string, zh: boolean): string {
  if (win.includes('all models')) return zh ? '周' : 'wk';
  const m = win.match(/\(([^)]+)\)/);
  if (m) return m[1].charAt(0).toUpperCase() + m[1].slice(1);
  if (win.startsWith('session')) return '5h';
  if (win.startsWith('week')) return zh ? '周' : 'wk';
  return win;
}
