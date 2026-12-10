import {knowledgeKind, knowledgeUse} from './knowledgePresentation';
// hqActsModel — the supervisor's own work, read out of the journal (hq-page-shows-its-work).
//
// The page used to give its middle zone to the FLEET's lifecycle: sessions starting,
// stopping, waiting. That is what the workers did. Measured over one week on a real
// machine, what the SUPERVISOR did in the same period — 27 dispatches, 4 reclaims, 168
// knowledge entries, 8 self-audits, its own rotations — reached no surface at all. A
// chief of staff that acts on your behalf and never shows its work is a dashboard.
//
// The journal already carries every one of those acts (`gtmux:*`, served by
// /api/hq/events at routine severity). This module decides which of them are ACTS and
// says them in words.

// The name carries `Model` for the same reason hqHeaderModel does: macOS resolves module
// paths case-insensitively, so a `hqActs.ts` beside `HQActs.tsx` is ONE name to the
// resolver and the import lands on the wrong file. Third time this repo has met it.

import {HQEvent} from '../api/client';

export interface Act {
  ts: number;
  /** The raw journal event name — the row key, and what a test pins. */
  kind: string;
  /** What the supervisor did, in one word. */
  verb: string;
  /** What it acted on: a pane, a session, or "" when the act has no target. */
  target: string;
  /** The act itself, in the journal's own words. */
  detail: string;
  /** How it ended, when the record says (a dispatch landed, was refused, …). */
  outcome?: string;
  /** An act that is a warning about the supervision itself, not routine work. */
  alarm?: boolean;
  /**
   * Where the row leads (hq-acts-readable): the pane a dispatch or reap was aimed at,
   * or the knowledge entry a ledger act wrote — so an act can be checked, not only read.
   */
  link?: {kind: 'pane'; id: string} | {kind: 'entry'; id: string};
}

// Wake delivery is PLUMBING, not work: gtmux knocking on HQ's door 1532 times a week is
// not the supervisor doing something, and including it would bury the 39 acts that are.
// Its failure mode still surfaces — as `wake-degraded`, which is an alarm about the
// supervision channel and is exactly the thing worth hearing.
const plumbing = new Set(['gtmux:audit:wake-delivered', 'gtmux:audit:wake-dropped']);

/** isSupervisorAct partitions the journal: the supervisor's own acts, or the fleet's life. */
export function isSupervisorAct(e: HQEvent): boolean {
  return typeof e.event === 'string' && e.event.startsWith('gtmux:') && !plumbing.has(e.event);
}

// verbs are gtmux's words for its own acts. An unlisted kind falls through to a readable
// derivation rather than a raw token: a journal kind added later must degrade, not leak
// an identifier at the user.
const verbs: Record<string, {en: string; zh: string; alarm?: boolean}> = {
  'gtmux:audit:send': {en: 'dispatched', zh: '任务分派'},
  'gtmux:audit:reap': {en: 'reclaimed', zh: '回收'},
  'gtmux:audit:knowledge': {en: 'recorded', zh: '知识变更'},
  'gtmux:audit:rotate': {en: 'rotated', zh: '轮换'},
  'gtmux:audit:hq-session': {en: 'handed over', zh: '会话交接'},
  'gtmux:self-check': {en: 'self-audit', zh: '自检'},
  'gtmux:distill': {en: 'distilled', zh: '知识整理'},
  'gtmux:wake-degraded': {en: 'could not reach HQ', zh: 'HQ 唤醒异常', alarm: true},
};

/**
 * fallbackVerb turns an unknown journal kind into something readable: the last path
 * segment, hyphens opened out. `gtmux:audit:promote` reads "promote", not the whole
 * token — the reader learns nothing from the prefix they did not already know.
 */
export function fallbackVerb(kind: string): string {
  const tail = kind.split(':').pop() ?? kind;
  return tail.replace(/-/g, ' ');
}

// A uuid is noise on a phone: it identifies a session to a machine, and the reader can
// only ever compare its first few characters anyway.
const uuidRe = /\b([0-9a-f]{8})-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b/gi;

export function shortenIds(text: string): string {
  return text.replace(uuidRe, '$1…');
}

/**
 * dropLeadingTaskID removes an opaque identifier that opens the text.
 *
 * A reclaim journals `tdl65mklxp4eg: killed session …`, and that id is how the ledger
 * refers to the dispatch — not how a person reads a sentence. On screen it took the most
 * valuable position in the row, the first words, and told the reader nothing they could
 * use: the row already says what happened, when, and to which pane.
 *
 * Only an opaque token is dropped: at least eight characters, letters AND digits mixed,
 * no spaces. An ordinary word or a state prefix (`landed:`) is left where it is, and
 * splitOutcome still gets to claim the latter.
 */
export function dropLeadingTaskID(text: string): string {
  const m = /^([A-Za-z0-9]{8,32}):\s+([\s\S]+)$/.exec(text);
  if (!m) return text;
  const head = m[1];
  if (!/[0-9]/.test(head) || !/[a-zA-Z]/.test(head)) return text;
  return m[2];
}

/**
 * splitOutcome pulls a leading `state: rest` off a summary. A dispatch records
 * `landed: <payload>` or `refused-draft: <payload>`, and the state is the part a reader
 * scans for — it belongs beside the act, not buried at the head of its text.
 *
 * Only a SHORT, single-token-ish prefix counts, so an ordinary sentence containing a
 * colon keeps its text intact.
 */
export function splitOutcome(summary: string): {outcome?: string; detail: string} {
  const m = /^([a-z][a-z-]{2,24}):\s+([\s\S]+)$/.exec(summary);
  if (!m) return {detail: summary};
  return {outcome: m[1], detail: m[2]};
}

/** actTarget is what the act was aimed at: the pane is the handle a reader recognises. */
export function actTarget(e: HQEvent): string {
  return e.pane || e.session || (e.loc ?? '').split(':')[0] || '';
}

/**
 * knowledgeAct reads a ledger record's summary (`add <id>`, `supersede <a> → <b>`,
 * `hit <id> ×2`, `promote <id> --for machine`, `land <id>`, …) into a sentence a reader
 * gets without knowing the verbs, and the entry it points at. The journal's own words
 * stay as the fallback: a shape this does not know is shown, not hidden.
 */
export function knowledgeAct(summary: string, zh: boolean): {detail: string; id?: string} | null {
  const m = /^(add|supersede|retire|hit|promote|land|withdraw|dismiss|kind|alt|confirm|sensitive)\s+(\S+)(.*)$/.exec(summary.trim());
  if (!m) return null;
  const [, verb, id, rest] = m;
  const r = rest.trim();
  const slug = (x: string) => x.split('/').pop() ?? x;
  switch (verb) {
    case 'add':
      return {detail: zh ? `新增知识：${slug(id)}` : `knowledge added: ${slug(id)}`, id};
    case 'supersede': {
      const to = /→\s*(\S+)/.exec(r)?.[1];
      // A rewrite that keeps its id reads as one name, not "x → x" (the feed showed
      // "resource-orphan-hint-is-a-snapshot → resource-orphan-hint-is-a-snapshot").
      const same = !to || slug(to) === slug(id);
      const arrow = same ? '' : ` → ${slug(to)}`;
      return {detail: zh ? `改写：${slug(id)}${arrow}` : `rewrote: ${slug(id)}${arrow}`, id: to ?? id};
    }
    case 'hit': {
      const n = /×(\d+)/.exec(r)?.[1];
      return {detail: zh ? `重复出现：${slug(id)}${n ? `（第 ${n} 次）` : ''}` : `observed again: ${slug(id)}${n ? ` (×${n})` : ''}`, id};
    }
    case 'retire':
      return {detail: zh ? `不再适用：${slug(id)}` : `no longer applicable: ${slug(id)}`, id};
    case 'promote': {
      const aud = /--for\s+(\S+)/.exec(r)?.[1];
      return {detail: zh ? `设置用途：${aud ? `${knowledgeUse(aud, true)} · ` : ''}${slug(id)}` : `Use selected: ${aud ? `${knowledgeUse(aud, false)} · ` : ''}${slug(id)}`, id};
    }
    case 'land':
      return {detail: zh ? `记录应用：${slug(id)}` : `Application recorded: ${slug(id)}`, id};
    case 'withdraw':
      return {detail: zh ? `取消用途设置：${slug(id)}` : `Use plan cancelled: ${slug(id)}`, id};
    case 'dismiss':
      return {detail: zh ? `驳回线索：${id}` : `dismissed: ${id}`};
    case 'kind':
      return {detail: zh ? `设置类别：${slug(id)}${r ? ` · ${knowledgeKind(r, true)}` : ''}` : `Category selected: ${slug(id)}${r ? ` · ${knowledgeKind(r, false)}` : ''}`, id};
    case 'alt':
      return {detail: zh ? `补充语言版本：${slug(id)}` : `Language version added: ${slug(id)}`, id};
    case 'confirm':
      return {detail: zh ? `确认条目：${slug(id)}` : `confirmed: ${slug(id)}`, id};
    case 'sensitive':
      return {detail: zh ? `标为敏感：${slug(id)}` : `marked sensitive: ${slug(id)}`, id};
  }
  return null;
}

/** outcomeWord says how a dispatch ended, in the reader's language. */
export function outcomeWord(outcome: string | undefined, zh: boolean): string | undefined {
  if (!outcome) return undefined;
  const w: Record<string, [string, string]> = {
    landed: ['landed', '已送达'],
    'refused-draft': ['refused: a draft was in the box', '存在未提交草稿'],
    failed: ['not delivered', '没送到'],
    delivered: ['delivered', '已送达'],
  };
  const hit = w[outcome];
  return hit ? (zh ? hit[1] : hit[0]) : outcome;
}

/** actOf renders one journal record as an act. */
export function actOf(e: HQEvent, zh: boolean): Act {
  const known = verbs[e.event];
  const {outcome, detail} = splitOutcome((e.summary ?? '').trim());
  const act: Act = {
    ts: e.ts,
    kind: e.event,
    verb: known ? (zh ? known.zh : known.en) : fallbackVerb(e.event),
    target: actTarget(e),
    detail: dropLeadingTaskID(shortenIds(detail)),
    outcome: outcomeWord(outcome, zh),
    alarm: known?.alarm || e.severity === 'important',
  };
  if (e.event === 'gtmux:audit:knowledge') {
    const k = knowledgeAct(e.summary ?? '', zh);
    if (k) {
      act.detail = k.detail;
      if (k.id) act.link = {kind: 'entry', id: k.id};
    }
  } else if ((e.event === 'gtmux:audit:send' || e.event === 'gtmux:audit:reap') && e.pane) {
    act.link = {kind: 'pane', id: e.pane};
  }
  return act;
}

/**
 * purposeLine is the one sentence above the tally that says what this section is FOR
 * (2026-09-14: 「不太 get 到要如何理解、利用这些信息」): these are the things the chief
 * of staff did on the commander's behalf, listed so they can be checked — not a queue.
 */
export function purposeLine(zh: boolean): string {
  return zh
    ? 'HQ 操作记录，仅供核对。可打开对应会话或知识条目查看详情。'
    : 'HQ activity for reference. Open the associated session or knowledge entry for details.';
}

/** acts is the supervisor's own work out of a mixed journal feed, newest first. */
export function acts(events: HQEvent[], zh: boolean): Act[] {
  return events.filter(isSupervisorAct).map(e => actOf(e, zh));
}

/** fleet is the other half of the same partition — nothing is dropped by the filter. */
export function fleet(events: HQEvent[]): HQEvent[] {
  return events.filter(e => !isSupervisorAct(e));
}

export interface TallyEntry {
  kind: string;
  verb: string;
  n: number;
}

// tallyOrder is how the strip reads, and it is FIXED rather than sorted by count.
//
// Frequency is the wrong ranking twice over: the most numerous act (168 knowledge entries
// in the week this was written) is not the most consequential one (27 dispatches), and a
// strip that reorders itself as the numbers move is re-read from scratch every glance.
// Alarms lead because they are the one thing here that is not routine work.
const tallyOrder = [
  'gtmux:wake-degraded',
  'gtmux:audit:send',
  'gtmux:audit:reap',
  'gtmux:audit:knowledge',
  'gtmux:self-check',
  'gtmux:distill',
  'gtmux:audit:rotate',
  'gtmux:audit:hq-session',
];

/**
 * tally counts each kind of act inside a window — the line that answers "what has my
 * chief of staff been doing lately" before any single row is read. Plumbing is already
 * gone by the time this sees the acts; a kind gtmux does not yet rank sorts last, by
 * name, so a new one appears rather than vanishing.
 */
export function tally(list: Act[], now: number, windowSecs: number): TallyEntry[] {
  const by = new Map<string, TallyEntry>();
  for (const a of list) {
    if (now - a.ts > windowSecs) continue;
    const cur = by.get(a.kind);
    if (cur) cur.n++;
    else by.set(a.kind, {kind: a.kind, verb: a.verb, n: 1});
  }
  const rank = (k: string) => {
    const i = tallyOrder.indexOf(k);
    return i < 0 ? tallyOrder.length : i;
  };
  return [...by.values()].sort((x, y) => rank(x.kind) - rank(y.kind) || x.kind.localeCompare(y.kind));
}

export interface ActDay {
  /** A stable key for the day — the local date, not a rendered label. */
  key: string;
  /** How many days ago, so the view can name today and yesterday itself. */
  daysAgo: number;
  acts: Act[];
}

/**
 * groupByDay buckets acts into local days, newest day first, preserving the feed order
 * inside each. The label is left to the view: "today" is a word, and words are the
 * reader's language.
 */
export function groupByDay(list: Act[], now: number): ActDay[] {
  const dayKey = (ts: number) => {
    const d = new Date(ts * 1000);
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  };
  const today = dayKey(now);
  const out: ActDay[] = [];
  const at = new Map<string, ActDay>();
  for (const a of list) {
    const key = dayKey(a.ts);
    let day = at.get(key);
    if (!day) {
      day = {key, daysAgo: daysBetween(key, today), acts: []};
      at.set(key, day);
      out.push(day);
    }
    day.acts.push(a);
  }
  return out;
}

function daysBetween(key: string, today: string): number {
  const ms = Date.parse(today + 'T00:00:00') - Date.parse(key + 'T00:00:00');
  return Math.round(ms / 86400000);
}

// ── the rhythm of a day ─────────────────────────────────────────────────────
//
// The feed listed every act at the same spacing, so six hours of quiet looked exactly
// like two minutes between two records: 08:21 → 02:10 read the same as 02:10 → 02:08
// (user report, 2026-09-10 — "时间线平均列，感受不出间隔的长短"). The rhythm of the day
// was simply not in the list.
//
// Spacing rows in PROPORTION to the gap is the obvious answer and it is the wrong one
// here: six hours would need real height, and the same report asks to keep the screen
// tight. So the gap is NAMED instead of drawn to scale. Acts that happened together are
// pulled into a burst; between bursts sits one line saying how long the quiet was. A gap
// costs a line only when there IS one, and the reader gets the number rather than being
// asked to estimate a distance.

/** How far apart two acts must be to count as separate bursts. */
export const BURST_GAP_SECS = 20 * 60;

export interface ActBurst {
  acts: Act[];
  /** Seconds of quiet before this burst, or 0 for the first one in the day. */
  quietBefore: number;
}

/**
 * burstsOf splits a day's acts into runs that happened together.
 *
 * The list arrives newest-first, which is how it is read; `quietBefore` is therefore the
 * gap between this burst's NEWEST act and the previous burst's OLDEST — the quiet the
 * reader's eye crosses going down the page.
 */
export function burstsOf(items: Act[], gapSecs: number = BURST_GAP_SECS): ActBurst[] {
  const out: ActBurst[] = [];
  for (const a of items) {
    const last = out[out.length - 1];
    if (last) {
      const previous = last.acts[last.acts.length - 1];
      const quiet = previous.ts - a.ts;
      if (quiet > gapSecs) {
        out.push({acts: [a], quietBefore: quiet});
        continue;
      }
      last.acts.push(a);
    } else {
      out.push({acts: [a], quietBefore: 0});
    }
  }
  return out;
}

/**
 * quietLabel words a gap the way it would be said out loud.
 *
 * Minutes below an hour, hours and minutes below a day, days above. The minutes are kept
 * next to the hours because "6 小时" and "6 小时 55 分" are different answers to "did I
 * miss anything overnight".
 */
export function quietLabel(secs: number, zh: boolean): string {
  const m = Math.round(secs / 60);
  if (m < 60) return zh ? `${m} 分钟` : `${m}m`;
  const h = Math.floor(m / 60);
  const rem = m % 60;
  if (h < 24) {
    if (rem === 0) return zh ? `${h} 小时` : `${h}h`;
    return zh ? `${h} 小时 ${rem} 分` : `${h}h ${rem}m`;
  }
  const d = Math.floor(h / 24);
  const hRem = h % 24;
  if (hRem === 0) return zh ? `${d} 天` : `${d}d`;
  return zh ? `${d} 天 ${hRem} 小时` : `${d}d ${hRem}h`;
}

/** How many lines of a detail the feed shows before it asks. */
export const ACT_DETAIL_LINES = 2;

/**
 * detailTruncated reports whether a clamped detail actually lost text.
 *
 * "Show more" that shows no more is worse than no affordance at all, so the chevron is
 * driven by a measurement rather than by the length of the string. `rendered` is what the
 * platform laid out: on iOS each line carries its own text, and the sum of those lines
 * falling short of the full detail IS the truncation.
 *
 * Where the platform gives no per-line text, hitting the line limit is the only evidence
 * available and is taken as truncation. That errs toward offering the chevron on a detail
 * that happens to fill exactly two lines, where expanding is simply a no-op — the opposite
 * error hides text with no way to reach it.
 */
export function detailTruncated(
  rendered: {text?: string}[] | undefined,
  full: string,
  limit: number = ACT_DETAIL_LINES,
): boolean {
  if (!rendered || rendered.length < limit) return false;
  const shown = rendered.map(l => l.text);
  if (shown.some(t => t === undefined)) return true;
  return shown.join('').trim().length < full.trim().length;
}
