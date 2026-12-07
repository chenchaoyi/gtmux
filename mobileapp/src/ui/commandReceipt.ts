import type {CommandPayload, TranscriptTurn} from '../api/client';

export interface ChatCommandReceipt {
  id: string;
  command: string;
  output?: string;
  status: 'running' | 'done' | 'failed';
  at: number;
  interactive?: boolean;
  error?: string;
}

const ANSI_OSC_RE = /\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g;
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

export function formatCommandDisplay(payload: CommandPayload): string {
  const base = (payload.slash || (payload.action ? `/${payload.action}` : '')).trim();
  const args = (payload.arguments || '').trim();
  if (base && args) return `${base} ${args}`;
  return base || (payload.prompt || '').trim();
}

export function isInteractiveCommand(payload: CommandPayload): boolean {
  if (payload.kind === 'tui') return true;
  const slash = (payload.slash || '').trim().split(/\s+/)[0]?.toLowerCase() ?? '';
  return INTERACTIVE_SLASHES.has(slash);
}

function stripAnsi(raw: string): string {
  if (!raw.includes('\x1b')) return raw;
  return raw.replace(ANSI_OSC_RE, '').replace(ANSI_CSI_RE, '');
}

function isChromeLine(line: string): boolean {
  const t = line.trim();
  if (!t) return true;
  if (t === '>' || t === '❯' || t === '›' || t === '$' || t === '%') return true;
  if (/^[\s─━═┄┈╌—\-_=╭╮╰╯│┌┐└┘┼┬┴├┤]+$/.test(t)) return true;
  const lower = t.toLowerCase();
  if (lower.includes('? for shortcuts') || lower.includes('shift+tab to cycle')) return true;
  return false;
}

function cleanPaneLines(raw: string): string[] {
  return stripAnsi(raw.replace(/\r\n?/g, '\n'))
    .split('\n')
    .map(l => l.trim())
    .filter(l => !isChromeLine(l));
}

function normalizeEcho(line: string): string {
  return line
    .trim()
    .replace(/^(?:>|❯|›|\$|%)\s+/, '')
    .replace(/\s+/g, ' ')
    .trim();
}

function stripTreePrefix(line: string): string {
  return line.trim().replace(/^(?:└|╰|⎿|├|│)\s*/, '').trim();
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
  if (start === 0 && beforeLines.length > 0) {
    const anchor = beforeLines[beforeLines.length - 1];
    for (let i = afterLines.length - 1; i >= 0; i--) {
      if (afterLines[i] === anchor) {
        start = i + 1;
        break;
      }
    }
  }
  let delta = afterLines.slice(start);
  if (delta.length === 0) return '';

  let cmdIdx = -1;
  for (let i = delta.length - 1; i >= 0; i--) {
    const norm = normalizeEcho(delta[i]);
    if (norm === normSlash || (cmdHead && (norm === cmdHead || norm.startsWith(`${cmdHead} `)))) {
      cmdIdx = i;
      break;
    }
  }
  if (cmdIdx >= 0) delta = delta.slice(cmdIdx + 1);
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

/**
 * Suppress live receipts that have already appeared as persisted `kind:"command"`
 * turns in the transcript so the timeline never shows duplicates.
 */
export function visibleCommandReceipts(
  receipts: ChatCommandReceipt[] | undefined,
  turns: TranscriptTurn[],
): ChatCommandReceipt[] {
  if (!receipts || receipts.length === 0) return [];
  const persisted = turns.filter(t => t.kind === 'command');
  if (persisted.length === 0) return receipts;
  return receipts.filter(r => {
    if (r.status === 'failed') return true;
    const norm = normalizeCmd(r.command);
    return !persisted.some(t => {
      if (normalizeCmd(t.prompt) !== norm) return false;
      if (!t.time) return true;
      const ms = Date.parse(t.time);
      return Number.isNaN(ms) || ms >= r.at - 5_000;
    });
  });
}
