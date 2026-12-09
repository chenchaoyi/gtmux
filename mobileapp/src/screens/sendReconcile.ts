import type {SendStatusResult} from '../api/client';
import type {SendDelivery} from '../api/sendDeadline';

const ESC = String.fromCharCode(27);
const BEL = String.fromCharCode(7);
const ANSI_CSI_RE = new RegExp(`${ESC}\\[[0-9;?]*[ -/]*[@-~]`, 'g');
const ANSI_OSC_RE = new RegExp(`${ESC}\\][^${BEL}${ESC}]*(?:${BEL}|${ESC}\\\\)`, 'g');
const CHROME_LINE_RE = /^[\s─━═┄┅┈┉╭╮╰╯│┃┌┐└┘├┤┬┴┼❯›>$#%•·\-_=~`]+$/;
const FOOTER_HINT_RE =
  /(\?\s*for\s+shortcuts|shift\+tab|ctrl\+[a-z]|esc\s+to\s+|%\s*(context\s*)?left|tab\s+to\s+queue|bypass\s+permissions|auto-accept)/i;
const WIDE_CHAR_RE = /[\u2e80-\u9fff\uf900-\ufaff\uff00-\uffef\u3040-\u30ff\uac00-\ud7af]/;

export function stripAnsi(text: string): string {
  return text.replace(ANSI_OSC_RE, '').replace(ANSI_CSI_RE, '');
}

function normalizeLine(line: string): string {
  return line.replace(/\s+/g, ' ').trim();
}

function promptNeedle(sentText: string): {needle: string; sentLines: Set<string>} {
  const rawLines = sentText
    .replace(/\r\n?/g, '\n')
    .split('\n')
    .map(normalizeLine)
    .filter(Boolean);
  const first = rawLines[0] ?? '';
  if (first.length < 4) return {needle: '', sentLines: new Set()};
  const maxLen = WIDE_CHAR_RE.test(first) ? 12 : 16;
  const needle = first.slice(0, Math.min(first.length, maxLen));
  const sentLines = new Set(rawLines.map(l => l.slice(0, Math.min(l.length, 24))));
  return {needle, sentLines};
}

function isSubstantiveOutputLine(line: string, sentLines: Set<string>): boolean {
  if (!line || line.length < 2) return false;
  if (CHROME_LINE_RE.test(line)) return false;
  if (FOOTER_HINT_RE.test(line)) return false;
  const strippedPrompt = line.replace(/^[❯›>$]\s*/, '');
  for (const s of sentLines) {
    if (s && (strippedPrompt.startsWith(s) || s.startsWith(strippedPrompt))) return false;
  }
  return true;
}

/**
 * Reports whether live terminal capture provides strong evidence that `sentText`
 * was submitted (not merely sitting as an unsubmitted draft in the input box).
 *
 * Requires:
 *  1. The normalized prefix of `sentText` (at least 4 chars) appears more times
 *     in `currentPaneText` than in the pre-send `beforePaneText`.
 *  2. Substantive non-chrome, non-prompt output lines appear below the newly
 *     matched prompt line (1+ line while `agentWorking`, or 2+ lines when idle).
 */
export function paneEchoConfirmed(
  sentText: string,
  beforePaneText: string,
  currentPaneText: string,
  agentWorking: boolean,
): boolean {
  if (!sentText || !currentPaneText) return false;
  const {needle, sentLines} = promptNeedle(sentText);
  if (!needle) return false;
  const beforeLines = stripAnsi(beforePaneText || '').replace(/\r\n?/g, '\n').split('\n').map(normalizeLine);
  const currentLines = stripAnsi(currentPaneText).replace(/\r\n?/g, '\n').split('\n').map(normalizeLine);
  let beforeCount = 0;
  for (const line of beforeLines) {
    if (line.includes(needle)) beforeCount++;
  }
  const matchIndices: number[] = [];
  for (let i = 0; i < currentLines.length; i++) {
    if (currentLines[i].includes(needle)) matchIndices.push(i);
  }
  if (matchIndices.length <= beforeCount) return false;
  const lastIdx = matchIndices[matchIndices.length - 1];
  let outputAfter = 0;
  for (let i = lastIdx + 1; i < currentLines.length; i++) {
    if (isSubstantiveOutputLine(currentLines[i], sentLines)) {
      outputAfter++;
      if (agentWorking && outputAfter >= 1) return true;
      if (outputAfter >= 2) return true;
    }
  }
  return false;
}

/**
 * Checks read-only `/api/send/status` before surfacing an unconfirmed failure.
 * Returns immediately with `{confirmed: false}` when the client does not expose
 * `sendStatus`. If the server reports `in_flight`, waits once (`delayMs`) and
 * re-checks before giving up.
 */
export async function verifySendStatus(
  client: {sendStatus?: (id: string, sendId: string) => Promise<SendStatusResult>},
  paneId: string,
  sendId: string | undefined,
  isStillCurrent: () => boolean,
  delayMs = 1200,
): Promise<{confirmed: boolean; delivery?: SendDelivery}> {
  if (!sendId || typeof client.sendStatus !== 'function') {
    return {confirmed: false};
  }
  try {
    const first = await client.sendStatus(paneId, sendId);
    if (!isStillCurrent()) return {confirmed: false};
    if (first.status === 'confirmed') return {confirmed: true, delivery: first.delivery};
    if (first.status === 'in_flight') {
      await new Promise<void>(resolve => setTimeout(resolve, delayMs));
      if (!isStillCurrent()) return {confirmed: false};
      const second = await client.sendStatus(paneId, sendId);
      if (!isStillCurrent()) return {confirmed: false};
      if (second.status === 'confirmed') return {confirmed: true, delivery: second.delivery};
    }
  } catch {
    // Treat lookup errors as unknown so the user retains normal recovery actions.
  }
  return {confirmed: false};
}
