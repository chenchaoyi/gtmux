import type {SendStatusResult} from '../api/client';
import type {SendDelivery} from '../api/sendDeadline';

const ESC = String.fromCharCode(27);
const BEL = String.fromCharCode(7);
const ANSI_CSI_RE = new RegExp(`${ESC}\\[[0-9;?]*[ -/]*[@-~]`, 'g');
const ANSI_OSC_RE = new RegExp(`${ESC}\\][^${BEL}${ESC}]*(?:${BEL}|${ESC}\\\\)`, 'g');
const CHROME_LINE_RE = /^[\s─━═┄┅┈┉╭╮╰╯│┃┌┐└┘├┤┬┴┼❯›>$#%•·\-_=~`]+$/;
const FOOTER_HINT_RE =
  /(\?\s*for\s+shortcuts|shift\+tab|ctrl\+[a-z]|esc\s+to\s+|%\s*(context\s*)?left|tab\s+to\s+queue|bypass\s+permissions|auto-accept)/i;
const PROMPT_RE = /^[❯›>$]\s*/;

export function stripAnsi(text: string): string {
  return text.replace(ANSI_OSC_RE, '').replace(ANSI_CSI_RE, '');
}

// A clipped, multiline or quoted prompt is not independently verifiable.
// The transcript and the status endpoint can still confirm those sends.
export function paneEchoConfirmed(
  sentText: string,
  beforePaneText: string,
  currentPaneText: string,
  agentWorking: boolean,
): boolean {
  const prompt = sentText.trim();
  if (!beforePaneText.trim() || !currentPaneText || prompt.length < 4 || /[\r\n]/.test(prompt)) return false;
  const lines = (screen: string) => stripAnsi(screen).split(/\r\n?|\n/).map(line => line.trim());
  const matches = (line: string) => PROMPT_RE.test(line) && line.replace(PROMPT_RE, '') === prompt;
  const current = lines(currentPaneText);
  const previousCount = lines(beforePaneText).filter(matches).length;
  let last = -1;
  let count = 0;
  current.forEach((line, i) => {
    if (matches(line)) { last = i; count++; }
  });
  if (count <= previousCount) return false;
  let output = 0;
  for (const line of current.slice(last + 1)) {
    if (PROMPT_RE.test(line)) return false;
    if (line.length < 2 || CHROME_LINE_RE.test(line) || FOOTER_HINT_RE.test(line) || line === prompt) continue;
    if (++output >= (agentWorking ? 1 : 2)) return true;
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
