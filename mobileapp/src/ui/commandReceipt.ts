import type {CommandPayload, TranscriptTurn} from '../api/client';

/** Completed transient command receipts auto-retire after an 8s reading window unless expanded. */
export const COMMAND_RECEIPT_DONE_TTL_MS = 8_000;

export interface ChatCommandReceipt {
  id: string;
  command: string;
  output?: string;
  status: 'running' | 'done' | 'failed';
  at: number;
  /** Epoch ms when the receipt settled to `done` (drives timed auto-retirement). */
  completedAt?: number;
  interactive?: boolean;
  error?: string;
  /** Number of persisted `kind === 'command'` turns with this normalized command already in the transcript when sent. */
  priorPersisted?: number;
  /** Identity key of the trailing non-command conversational turn when sent (`""` when loaded transcript had 0 conversational turns; `undefined` until transcript loads). */
  priorTailTurnKey?: string;
  /** Legacy count fallback for direct unit-test fixtures that omit `priorTailTurnKey`. */
  priorConversationalTurns?: number;
  /** True while the user has expanded multi-line output (`Show all`), pausing TTL auto-dismiss. */
  pinned?: boolean;
}

// eslint-disable-next-line no-control-regex
const ANSI_FAINT_RE = /\x1b\[(?:0;)?2(?:;[0-9]+)*m[^\x1b]*(?:\x1b\[(?:0|22|)m|$)/g;
// eslint-disable-next-line no-control-regex
const ANSI_OSC_RE = /\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g;
// eslint-disable-next-line no-control-regex
const ANSI_CSI_RE = /\x1b\[[0-9;?]*[ -/]*[@-~]/g;
const INTERACTIVE_SLASHES = new Set([
  '/model',
  '/models',
  '/resume',
  '/rewind',
  '/permissions',
  '/approvals',
  '/sessions',
]);
const NON_INTERACTIVE_BUILTINS = new Set([
  '/clear',
  '/new',
  '/compact',
  '/exit',
  '/rename',
  '/status',
  '/cost',
  '/context',
  '/diff',
  '/plan',
  '/review',
  '/goal',
  '/boost',
  '/grill-me',
  '/schedule',
  '/teamwork',
  '/learn',
  '/browser',
]);

export function formatCommandDisplay(payload: CommandPayload): string {
  const base = (payload.slash || (payload.action ? `/${payload.action}` : '')).trim();
  const args = (payload.arguments || '').trim();
  if (base && args) return `${base} ${args}`;
  return base || (payload.prompt || '').trim();
}

export function isInteractiveCommand(payload: CommandPayload): boolean {
  const rawSlash = (payload.slash || '').trim();
  const parts = rawSlash ? rawSlash.split(/\s+/) : [];
  const slash = (parts[0] ?? '').toLowerCase();
  const hasArgs = Boolean((payload.arguments || '').trim()) || parts.length > 1;
  if (hasArgs) return false;
  if (INTERACTIVE_SLASHES.has(slash)) return true;
  if (NON_INTERACTIVE_BUILTINS.has(slash)) return false;
  return payload.interactive_tui === true;
}

function stripAnsi(raw: string): string {
  if (!raw.includes('\x1b')) return raw;
  return raw.replace(ANSI_FAINT_RE, '').replace(ANSI_OSC_RE, '').replace(ANSI_CSI_RE, '');
}

function stripOuterBoxBorders(line: string): string {
  return line.trim().replace(/^[│┃]\s*/, '').replace(/\s*[│┃]$/, '').trim();
}

function isChromeLine(line: string): boolean {
  const t = stripOuterBoxBorders(line);
  if (!t) return true;
  if (t === '>' || t === '❯' || t === '›' || t === '$' || t === '%') return true;
  if (/^[\s─━═┄┈╌—\-_=╭╮╰╯│┃┌┐└┘┼┬┴├┤]+$/.test(t)) return true;
  const lower = t.toLowerCase();
  if (
    lower.includes('? for shortcuts') ||
    lower.includes('shift+tab to cycle') ||
    lower.startsWith('> auto mode:') ||
    lower.startsWith('> plan mode:') ||
    lower.startsWith('> safe mode:')
  ) {
    return true;
  }
  return false;
}

function cleanPaneLines(raw: string): string[] {
  return stripAnsi(raw.replace(/\r\n?/g, '\n'))
    .split('\n')
    .map(l => l.trim())
    .filter(l => !isChromeLine(l));
}

function normalizeEcho(line: string): string {
  return stripOuterBoxBorders(line)
    .replace(/^(?:>|❯|›|\$|%)\s+/, '')
    .replace(/\s+/g, ' ')
    .trim();
}

function stripTreePrefix(line: string): string {
  return stripOuterBoxBorders(line).replace(/^(?:└|╰|⎿|├|│)\s*/, '').trim();
}

/**
 * Fallback pane-diff extractor mirroring the Go server's extractCommandOutput so
 * older servers that omit `delivery.output` still show clean command feedback.
 */
export function extractPaneCommandOutput(before: string, after: string, slashLine: string): string {
  const beforeLines = cleanPaneLines(before);
  const afterLines = cleanPaneLines(after);
  if (afterLines.length === 0) return '';

  const normSlash = slashLine.trim().replace(/\s+/g, ' ');
  const cmdHead = normSlash.split(' ')[0] ?? '';

  let start = 0;
  while (start < beforeLines.length && start < afterLines.length && beforeLines[start] === afterLines[start]) {
    start++;
  }
  let bEnd = beforeLines.length;
  let aEnd = afterLines.length;
  while (bEnd > start && aEnd > start && beforeLines[bEnd - 1] === afterLines[aEnd - 1]) {
    bEnd--;
    aEnd--;
  }
  let anchored = start > 0;
  if (start === 0 && bEnd > 0) {
    const anchor = beforeLines[bEnd - 1];
    for (let i = aEnd - 1; i >= 0; i--) {
      if (afterLines[i] === anchor) {
        start = i + 1;
        anchored = true;
        break;
      }
    }
  }
  let delta = afterLines.slice(start, aEnd);
  if (delta.length === 0) return '';

  let cmdIdx = -1;
  for (let i = delta.length - 1; i >= 0; i--) {
    const norm = normalizeEcho(delta[i]);
    if (norm === normSlash || (cmdHead && (norm === cmdHead || norm.startsWith(`${cmdHead} `)))) {
      cmdIdx = i;
      break;
    }
  }
  if (cmdIdx >= 0) {
    delta = delta.slice(cmdIdx + 1);
  } else if (beforeLines.length === 0 || !anchored) {
    return '';
  }
  if (delta.length === 0) return '';

  const collected: string[] = [];
  let total = 0;
  for (const ln of delta) {
    const cleaned = stripTreePrefix(ln);
    if (!cleaned) continue;
    if (collected.length >= 6) break;
    if (total + cleaned.length > 600) {
      const rem = 600 - total;
      if (rem > 1) collected.push(`${cleaned.slice(0, rem - 1)}…`);
      break;
    }
    collected.push(cleaned);
    total += cleaned.length;
  }
  return collected.join('\n');
}

function normalizeCmd(s: string): string {
  return s.trim().replace(/\s+/g, ' ');
}

export function countPersistedCommandTurns(turns: TranscriptTurn[], command: string): number {
  const norm = normalizeCmd(command);
  if (!norm) return 0;
  let n = 0;
  for (const t of turns) {
    if (t.kind === 'command' && normalizeCmd(t.prompt) === norm) n++;
  }
  return n;
}

export function countConversationalTurns(turns: TranscriptTurn[]): number {
  let n = 0;
  for (const t of turns) {
    if (t.kind !== 'command') n++;
  }
  return n;
}

/**
 * Clock-skew-free & history-prepend-safe identity of the trailing non-command
 * turn. Returns `""` when there are zero conversational turns.
 */
export function tailConversationalTurnKey(turns: TranscriptTurn[]): string {
  for (let i = turns.length - 1; i >= 0; i--) {
    const t = turns[i];
    if (t && t.kind !== 'command') {
      return `${t.session_id ?? ''}\x00${t.record_id ?? ''}\x00${t.turn_ordinal ?? ''}\x00${t.time ?? ''}\x00${normalizeCmd(t.prompt || '')}`;
    }
  }
  return '';
}

export function isDoneReceiptRetired(
  receipt: ChatCommandReceipt,
  conversationalTurns: TranscriptTurn[],
  nowMs: number,
): boolean {
  if (receipt.status !== 'done') return false;
  if (typeof receipt.priorTailTurnKey === 'string') {
    const curTail = tailConversationalTurnKey(conversationalTurns);
    if (curTail !== '' && curTail !== receipt.priorTailTurnKey) {
      return true;
    }
  } else if (
    typeof receipt.priorConversationalTurns === 'number' &&
    conversationalTurns.length > receipt.priorConversationalTurns
  ) {
    return true;
  }
  if (
    !receipt.pinned &&
    typeof receipt.completedAt === 'number' &&
    nowMs - receipt.completedAt >= COMMAND_RECEIPT_DONE_TTL_MS
  ) {
    return true;
  }
  return false;
}

/**
 * Filter live receipts so persisted `kind:"command"` turns never duplicate and
 * completed transient receipts retire once the reading TTL expires or a newer
 * tail conversation turn arrives (immune to client-server clock skew and
 * `Load earlier messages` history pagination).
 */
export function visibleCommandReceipts(
  receipts: ChatCommandReceipt[] | undefined,
  turns: TranscriptTurn[],
  nowMs: number = Date.now(),
): ChatCommandReceipt[] {
  if (!receipts || receipts.length === 0) return [];
  const persisted: TranscriptTurn[] = [];
  const conversational: TranscriptTurn[] = [];
  for (const t of turns) {
    if (t.kind === 'command') persisted.push(t);
    else conversational.push(t);
  }
  const active = receipts.filter(r => !isDoneReceiptRetired(r, conversational, nowMs));
  if (active.length === 0 || persisted.length === 0) return active;

  const persistedCounts = new Map<string, number>();
  for (const t of persisted) {
    const norm = normalizeCmd(t.prompt);
    persistedCounts.set(norm, (persistedCounts.get(norm) ?? 0) + 1);
  }
  const seenByNorm = new Map<string, number>();
  return active.filter(r => {
    if (r.status === 'failed') return true;
    const norm = normalizeCmd(r.command);
    if (typeof r.priorPersisted === 'number') {
      const ordinal = seenByNorm.get(norm) ?? 0;
      seenByNorm.set(norm, ordinal + 1);
      const total = persistedCounts.get(norm) ?? 0;
      return total <= r.priorPersisted + ordinal;
    }
    return !persisted.some(t => {
      if (normalizeCmd(t.prompt) !== norm) return false;
      if (!t.time) return true;
      const ms = Date.parse(t.time);
      return Number.isNaN(ms) || ms >= r.at - 5_000;
    });
  });
}
