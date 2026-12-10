// One public-transcript index for native readers and the generated browser asset.
import type {
  TranscriptToolCall,
  TranscriptSender,
  TranscriptTurn,
} from '../api/client';

import { callFacts } from '../ui/toolPresentation';

export type TraceKind = 'user' | 'assistant' | 'tool' | 'context';
export interface TraceContext {
  home_id?: string;
  session_id?: string;
  pane_id?: string;
  agent?: string;
}
export interface TraceStep {
  call?: TranscriptToolCall;
  summary: string;
  input: string;
  inputKind: string;
  workdir: string;
  operation: string;
  action?: string;
  subjectCount?: number;
  inputRef?: string;
  truncated: boolean;
}
export interface TraceEvent {
  key: string;
  turnKey: string;
  turn: number;
  session: string;
  sessionKey: string;
  agent: string;
  kind: TraceKind;
  title: string;
  body: string;
  time: string;
  from: TranscriptSender | null;
  boundary: TranscriptTurn['session_break'] | null;
  step: TraceStep | null;
  context: { source: string; time: string; truncated: boolean } | null;
  search: string;
  sourceIndex: number;
}
export interface TraceSession {
  key: string;
  session: string;
  agent: string;
  count: number;
}
export interface TraceIndex {
  events: TraceEvent[];
  sessions: TraceSession[];
  turns: number;
}
const string = (value: unknown): string =>
  typeof value === 'string' ? value : '';
const list = (value: unknown): unknown[] => (Array.isArray(value) ? value : []);
function object(value: unknown): Record<string, unknown> | null {
  return value !== null && typeof value === 'object'
    ? (value as Record<string, unknown>)
    : null;
}
/* eslint-disable no-bitwise -- Stable identity uses two explicit 32-bit hashes. */
function digest(value: string): string {
  let a = 2166136261,
    b = 5381;
  for (let i = 0; i < value.length; i++) {
    a = Math.imul(a ^ value.charCodeAt(i), 16777619);
    b = Math.imul(b, 33) ^ value.charCodeAt(i);
  }
  return (a >>> 0).toString(36) + '-' + (b >>> 0).toString(36);
}
/* eslint-enable no-bitwise */
// Persist only a real session and source identity, never a loaded row index or
// streaming reply body. Legacy records without either remain navigable, unmarked.
export function turnBookmarkKey(
  value: unknown,
  context: TraceContext = {},
): string | undefined {
  const turn = object(value);
  if (!turn) return undefined;
  const session = string(turn.session_id) || string(context.session_id);
  const record = string(turn.record_id),
    time = string(turn.time);
  const ordinal =
    Number.isSafeInteger(turn.turn_ordinal) && (turn.turn_ordinal as number) > 0
      ? turn.turn_ordinal
      : null;
  if (!session || (!record && !time && !ordinal)) return undefined;
  return digest(
    JSON.stringify([
      string(context.home_id),
      session,
      record
        ? ['record', record]
        : time
        ? ['time', time]
        : ['ordinal', ordinal],
    ]),
  );
}
export function agentName(value: unknown): string {
  const name = string(value).trim();
  const brands: Record<string, string> = {
    codex: 'Codex',
    claude: 'Claude Code',
    'claude code': 'Claude Code',
    dsh: 'DeepSeek Harness',
    'deepseek harness': 'DeepSeek Harness',
    agy: 'Antigravity',
    antigravity: 'Antigravity',
    kimi: 'Kimi',
    opencode: 'OpenCode',
  };
  return Object.prototype.hasOwnProperty.call(brands, name.toLowerCase())
    ? brands[name.toLowerCase()]
    : name;
}
export function build(
  turns: unknown,
  context: TraceContext | null = {},
): TraceIndex {
  const ctx = context || {};
  const events: TraceEvent[] = [],
    sessions: TraceSession[] = [];
  const groups = new Map<string, TraceSession>(),
    occurrences = new Map<string, number>(),
    turnCounts = new Map<string, number>();
  // Old servers can omit both clocks and record IDs. Only ambiguous prompts
  // need a content fallback; a single streaming turn must retain its identity.
  const clockless = new Map<string, number>();
  list(turns).forEach(raw => {
    const turn = object(raw);
    if (!turn || string(turn.record_id) || string(turn.time)) return;
    const scope =
      string(ctx.home_id) +
      '\x00' +
      (string(turn.session_id) ||
        string(ctx.session_id) ||
        string(ctx.pane_id) ||
        'current');
    const value = scope + '\x00' + string(turn.prompt);
    clockless.set(value, (clockless.get(value) || 0) + 1);
  });
  list(turns).forEach((raw, sourceIndex) => {
    const turn = object(raw);
    if (!turn) return;
    const session =
      string(turn.session_id) ||
      string(ctx.session_id) ||
      string(ctx.pane_id) ||
      'current';
    const scope = string(ctx.home_id) + '\x00' + session,
      agent = agentName(turn.agent || ctx.agent);
    let group = groups.get(scope);
    if (!group) {
      group = { key: digest(scope), session, agent, count: 0 };
      groups.set(scope, group);
      sessions.push(group);
    }
    const sessionGroup = group;
    const ordinal =
      Number.isSafeInteger(turn.turn_ordinal) &&
      (turn.turn_ordinal as number) > 0
        ? (turn.turn_ordinal as number)
        : (turnCounts.get(scope) || 0) + 1;
    turnCounts.set(scope, ordinal);
    const prompt = string(turn.prompt),
      time = string(turn.time),
      identity =
        scope +
        '\x00' +
        (string(turn.record_id) || time) +
        '\x00' +
        prompt +
        (!string(turn.record_id) &&
        !time &&
        (clockless.get(scope + '\x00' + prompt) || 0) > 1
          ? '\x00' + JSON.stringify([turn.response, turn.segments])
          : '');
    const occurrence = occurrences.get(identity) || 0;
    occurrences.set(identity, occurrence + 1);
    const key = digest(identity) + '-' + occurrence;
    const sender = object(turn.from);
    const from =
      sender && (sender.kind === 'hq' || sender.kind === 'agent' || sender.kind === 'system')
        ? ({
            kind: sender.kind,
            label: string(sender.label),
            agent: string(sender.agent),
            pane: string(sender.pane),
          } as TranscriptSender)
        : null;
    function push(
      kind: TraceKind,
      position: string,
      body: string,
      title: string,
      step: TraceStep | null,
      contextRecord: TraceEvent['context'] = null,
    ) {
      const event: TraceEvent = {
        key: key + ':' + position,
        turnKey: key,
        turn: ordinal,
        session,
        sessionKey: sessionGroup.key,
        agent,
        kind,
        title,
        body,
        time,
        from: kind === 'user' ? from : null,
        boundary:
          (object(turn!.session_break) as TranscriptTurn['session_break']) ||
          null,
        step,
        context: contextRecord,
        sourceIndex,
        search: [
          title,
          body,
          agent,
          session,
          step?.workdir,
          step?.operation,
          contextRecord?.source,
        ]
          .filter(Boolean)
          .join('\n')
          .toLocaleLowerCase(),
      };
      events.push(event);
      sessionGroup.count++;
    }
    let segments = list(turn.segments);
    if (!segments.length && string(turn.response))
      segments = [{ text: turn.response }];
    function pushContext(rawSegment: unknown, index: number, before: boolean) {
      const contextRecord = object(object(rawSegment)?.context);
      if (
        contextRecord &&
        (contextRecord.before_prompt === true) === before &&
        string(contextRecord.text)
      )
        push(
          'context',
          index + ':context',
          string(contextRecord.text),
          string(contextRecord.title),
          null,
          {
            source: string(contextRecord.source),
            time: string(contextRecord.time),
            truncated: contextRecord.truncated === true,
          },
        );
    }
    segments.forEach((segment, index) => pushContext(segment, index, true));
    if (prompt) push('user', 'prompt', prompt, string(sender?.label), null);
    segments.forEach((rawSegment, index) => {
      const segment = object(rawSegment);
      if (!segment) return;
      pushContext(segment, index, false);
      if (string(segment.text))
        push('assistant', index + ':text', string(segment.text), agent, null);
      list(segment.steps).forEach((rawStep, offset) => {
        const step = object(rawStep);
        if (!step) return;
        const input = string(step.input),
          detail = string(step.detail);
        push(
          'tool',
          index + ':tool:' + offset,
          input || detail,
          string(step.title),
          {
            summary: detail,
            input,
            inputKind: string(step.input_kind),
            workdir: string(step.workdir),
            operation: string(step.operation),
            action: string(step.action).slice(0, 32),
            subjectCount: typeof step.subject_count === 'number' && Number.isSafeInteger(step.subject_count) && step.subject_count >= 1 && step.subject_count <= 10000 ? step.subject_count : undefined,
            truncated: step.details_truncated === true,
            inputRef: string(step.input_ref),
            call: object(step.call) as TranscriptToolCall | undefined,
          },
        );
      });
    });
  });
  return {
    events,
    sessions,
    turns: new Set(events.map(event => event.turnKey)).size,
  };
}

/** Recorded provenance only. This is not the provider's original request JSON. */
export function sourceInfo(event: TraceEvent): Record<string, unknown> {
  return {
    format: 'gtmux transcript',
    kind: event.kind,
    agent: event.agent,
    session_id: event.session,
    turn: event.turn,
    record_source:
      event.context?.source ||
      (event.kind === 'context'
        ? 'segments.context'
        : event.kind === 'tool'
        ? 'segments.steps'
        : event.kind === 'user'
        ? 'prompt'
        : 'segments.text'),
    ...(event.time ? { turn_started_at: event.time } : {}),
    ...(event.context?.time ? { recorded_at: event.context.time } : {}),
    ...(event.from ? { sender: event.from } : {}),
    ...(event.step?.workdir ? { workdir: event.step.workdir } : {}),
    ...(event.step
      ? {
          input_kind: event.step.inputKind,
          operation: event.step.operation,
          ...(event.step.action ? {action: event.step.action} : {}),
          ...(event.step.subjectCount ? {subject_count: event.step.subjectCount} : {}),
          truncated: event.step.truncated,
        }
      : {}),
    ...(event.context ? { truncated: event.context.truncated } : {}),
  };
}

export function contextLabel(event: TraceEvent, lang: 'en' | 'zh'): string {
  const names: Record<string, [string, string]> = {
    'Workspace instructions': ['Workspace instructions', '工作区指令'],
    Environment: ['Environment', '运行环境'],
    'Environment reminder': ['Environment reminder', '环境提醒'],
    'Background task notification': [
      'Background task notification',
      '后台任务通知',
    ],
    'Conversation summary': ['Conversation summary', '会话摘要'],
    'Harness input': ['Context', '上下文'],
  };
  return (
    names[event.title]?.[lang === 'zh' ? 1 : 0] ||
    event.title ||
    (lang === 'zh' ? '上下文' : 'Context')
  );
}

export function overviewFacts(
  event: TraceEvent,
  lang: 'en' | 'zh',
): { label: string; value: string }[] {
  const zh = lang === 'zh',
    kinds = {
      user: ['Message', '用户消息'],
      assistant: ['Agent reply', 'Agent 回复'],
      tool: ['Tool call', '工具调用'],
      context: ['Context', '上下文'],
    };
  const facts = [
    { label: zh ? '类型' : 'Type', value: kinds[event.kind][zh ? 1 : 0] },
    { label: zh ? '轮次' : 'Turn', value: String(event.turn) },
    { label: 'Agent', value: event.agent },
    { label: zh ? '会话' : 'Session', value: event.session },
  ];
  if (event.step?.call)
    facts.unshift(
      ...callFacts(
        { kind: 'tool', title: event.title, call: event.step.call },
        lang,
      ),
    );
  if (event.context?.time)
    facts.push({
      label: zh ? '记录时间' : 'Recorded at',
      value: event.context.time,
    });
  if (event.step?.workdir)
    facts.push({
      label: zh ? '工作目录' : 'Working directory',
      value: event.step.workdir,
    });
  return facts.filter(fact => fact.value);
}
export interface TraceTurn {
  key: string;
  sessionKey: string;
  session: string;
  agent: string;
  turn: number;
  time: string;
  prompt: TraceEvent | null;
  events: TraceEvent[];
  calls: number;
}

/** Group only recorded order and identity; no outcome or timing is inferred. */
export function groupTurns(events: TraceEvent[]): TraceTurn[] {
  const groups = new Map<string, TraceTurn>();
  for (const event of events) {
    let group = groups.get(event.turnKey);
    if (!group) {
      group = {
        key: event.turnKey,
        sessionKey: event.sessionKey,
        session: event.session,
        agent: event.agent,
        turn: event.turn,
        time: event.time,
        prompt: null,
        events: [],
        calls: 0,
      };
      groups.set(event.turnKey, group);
    }
    group.events.push(event);
    if (event.kind === 'user') group.prompt = event;
    if (event.kind === 'tool') group.calls++;
  }
  return Array.from(groups.values());
}
export function filter(
  events: TraceEvent[],
  query = '',
  kind: TraceKind | 'all' = 'all',
  session = 'all',
): TraceEvent[] {
  const needle = string(query).trim().toLocaleLowerCase();
  return events.filter(
    event =>
      (!kind || kind === 'all' || event.kind === kind) &&
      (!session || session === 'all' || event.sessionKey === session) &&
      (!needle || event.search.includes(needle)),
  );
}
const OVERVIEW_PRIORITY: Record<TraceKind, number> = {
  user: 4,
  assistant: 3,
  tool: 2,
  context: 1,
};
export type OverviewBucket = {
  from: number;
  to: number;
  kind: TraceKind | 'mixed';
  dominant: TraceKind;
};
export function overview(
  events: TraceEvent[],
  maximum = 120,
): OverviewBucket[] {
  const total = events.length,
    size = Math.max(1, Math.min(240, maximum || 120)),
    out: OverviewBucket[] = [];
  for (let i = 0, count = Math.min(total, size); i < count; i++) {
    const from = Math.floor((i * total) / count),
      to = Math.floor(((i + 1) * total) / count);
    let kind: TraceKind | 'mixed' = events[from].kind;
    let dominant: TraceKind = events[from].kind;
    let best = OVERVIEW_PRIORITY[dominant] || 0;
    for (let j = from + 1; j < to; j++) {
      const current = events[j].kind;
      if (current !== kind) kind = 'mixed';
      const weight = OVERVIEW_PRIORITY[current] || 0;
      if (weight > best) {
        dominant = current;
        best = weight;
      }
    }
    out.push({ from, to, kind, dominant });
  }
  return out;
}

export type TimelineRow =
  | { key: string; type: 'turn'; group: TraceTurn; open: boolean }
  | {
      key: string;
      type: 'event';
      event: TraceEvent;
      order: number;
      last: boolean;
      parentCall?: { key: string; index: number; total: number };
    }
  | {
      key: string;
      type: 'calls';
      events: TraceEvent[];
      open: boolean;
      last: boolean;
    };

export function timelineRows(
  groups: TraceTurn[],
  expanded: Record<string, boolean>,
  calls: Record<string, boolean>,
  searching = false,
  defaults: { turns?: boolean; calls?: boolean } = {},
): TimelineRow[] {
  const rows: TimelineRow[] = [];
  for (const group of groups) {
    const open = searching || (expanded[group.key] ?? defaults.turns ?? false);
    rows.push({ key: 'turn:' + group.key, type: 'turn', group, open });
    if (!open) continue;
    for (let i = 0; i < group.events.length; i++) {
      const event = group.events[i];
      let end = i + 1;
      if (!searching && event.kind === 'tool') {
        while (end < group.events.length && group.events[end].kind === 'tool')
          end++;
      }
      if (
        !searching &&
        event.kind === 'tool' &&
        end - i >= (defaults.calls === undefined ? 3 : 1)
      ) {
        const key = 'calls:' + event.key,
          unfolded = calls[key] ?? defaults.calls ?? false;
        rows.push({
          key,
          type: 'calls',
          events: group.events.slice(i, end),
          open: unfolded,
          last: end === group.events.length && !unfolded,
        });
        if (!unfolded) {
          i = end - 1;
          continue;
        }
        for (let j = i; j < end; j++)
          rows.push({
            key: group.events[j].key,
            type: 'event',
            event: group.events[j],
            order: j + 1,
            last: j === group.events.length - 1,
            parentCall: { key, index: j - i + 1, total: end - i },
          });
        i = end - 1;
      } else
        rows.push({
          key: event.key,
          type: 'event',
          event,
          order: i + 1,
          last: i === group.events.length - 1,
        });
    }
  }
  return rows;
}

/** Reading transforms only; raw content and copy retain the recorded text. */
export function previewText(event: TraceEvent): string {
  if (
    event.kind === 'tool' &&
    ['json', 'arguments', 'changes'].includes(event.step?.inputKind || '')
  ) {
    try {
      const value = JSON.parse(event.body);
      if (value !== null && typeof value === 'object')
        return JSON.stringify(value, null, 2);
    } catch {
      /* Older records may contain partial JSON. */
    }
  }
  if (event.kind === 'context') {
    const envelope =
      /^\s*<(system-reminder|task-notification)\b[^>]*>([\s\S]*)<\/\1>\s*$/.exec(
        event.body,
      );
    if (envelope) return envelope[2].trim();
  }
  return event.body;
}

// Keep explicitly opened history across tail polls. A missing overlap is visible;
// never join an old window to a new tail across an unobserved gap or source reset,
// and never let a stale poll truncate newer turns already held.
export function mergeHistory(
  held: TranscriptTurn[],
  latest: TranscriptTurn[],
): { turns: TranscriptTurn[]; gap: boolean } {
  if (!held.length) return { turns: latest, gap: false };
  if (!latest.length) return { turns: held, gap: false };
  const key = (t: TranscriptTurn) =>
    t.record_id
      ? `${t.session_id || ''}\x00${t.record_id}\x00${
          t.turn_ordinal || ''
        }\x00${digest((t.time || '') + '\x00' + t.prompt)}`
      : '';
  const heldKeys = held.map(key);
  const latestKeys = latest.map(key);

  // Case 1: latest[0] anchors inside held. Verify strict contiguous match across
  // the entire overlap window so an arbitrary middle match cannot duplicate
  // earlier turns or hide a mid-history divergence.
  const firstLatestKey = latestKeys[0];
  if (firstLatestKey) {
    for (let overlap = 0; overlap < held.length; overlap++) {
      if (heldKeys[overlap] !== firstLatestKey) continue;
      const overlapLen = Math.min(held.length - overlap, latest.length);
      let contiguous = true;
      for (let i = 1; i < overlapLen; i++) {
        if (!heldKeys[overlap + i] || heldKeys[overlap + i] !== latestKeys[i]) {
          contiguous = false;
          break;
        }
      }
      if (!contiguous) continue;
      // Stale poll ending strictly before held's tail: keep held untouched so
      // newer turns are never silently truncated.
      if (overlap + latest.length < held.length) {
        return { turns: held, gap: false };
      }
      const prefixKeys = new Set(heldKeys.slice(0, overlap).filter(Boolean));
      const duplicatesPrefix = latestKeys
        .slice(overlapLen)
        .some(k => k && prefixKeys.has(k));
      if (duplicatesPrefix) continue;
      return { turns: held.slice(0, overlap).concat(latest), gap: false };
    }
  }

  // Case 2: latest starts earlier than held[0] (wider window). Accept only when
  // held matches contiguously starting at held[0].
  const firstHeldKey = heldKeys[0];
  if (firstHeldKey) {
    const heldKeySet = new Set(heldKeys.filter(Boolean));
    for (let offset = 1; offset < latest.length; offset++) {
      if (latestKeys[offset] !== firstHeldKey) continue;
      const overlapLen = Math.min(held.length, latest.length - offset);
      let contiguous = true;
      for (let i = 1; i < overlapLen; i++) {
        if (!heldKeys[i] || heldKeys[i] !== latestKeys[offset + i]) {
          contiguous = false;
          break;
        }
      }
      if (!contiguous) continue;
      const duplicatesInPrefix = latestKeys
        .slice(0, offset)
        .some(k => k && heldKeySet.has(k));
      if (duplicatesInPrefix) continue;
      // Stale wider poll ending before held's tail: never truncate held.
      if (offset + held.length > latest.length) {
        return { turns: held, gap: false };
      }
      const duplicatesInSuffix = latestKeys
        .slice(offset + held.length)
        .some(k => k && heldKeySet.has(k));
      if (duplicatesInSuffix) continue;
      return { turns: latest, gap: false };
    }
  }

  // Case 3: No overlap — allow strict next-ordinal adjacency in the same session.
  const end = held[held.length - 1],
    start = latest[0];
  if (
    end.session_id === start.session_id &&
    end.turn_ordinal &&
    start.turn_ordinal === end.turn_ordinal + 1
  ) {
    const heldKeySet = new Set(heldKeys.filter(Boolean));
    if (!latestKeys.some(k => k && heldKeySet.has(k))) {
      return { turns: held.concat(latest), gap: false };
    }
  }
  return { turns: held, gap: true };
}
export function prependHistory(
  page: TranscriptTurn[],
  current: TranscriptTurn[],
): TranscriptTurn[] {
  const end = page[page.length - 1],
    start = current[0];
  if (
    !end ||
    !start ||
    end.session_id !== start.session_id ||
    !end.turn_ordinal ||
    start.turn_ordinal !== end.turn_ordinal + 1
  )
    throw new Error('History anchor changed');
  return page.concat(current);
}
