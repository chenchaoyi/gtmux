import {Alert} from '../api/types';

export interface PaneDeepLink {
  pane: string;
  server?: string;
  serverId?: string;
}

// Parses a Live Activity / widget deep link of the form:
//   gtmux://pane?server=Studio&serverId=abc123&pane=%257
// Returns null for unrelated URLs or malformed inputs.
export function parsePaneDeepLink(rawUrl: string): PaneDeepLink | null {
  if (!rawUrl || typeof rawUrl !== 'string') return null;
  const trimmed = rawUrl.trim();
  if (!/^gtmux:\/\/pane(?:\?|\/|$)/i.test(trimmed)) return null;
  const qIndex = trimmed.indexOf('?');
  const query = qIndex >= 0 ? trimmed.slice(qIndex + 1) : '';
  const params = new Map<string, string>();
  for (const part of query.split('&')) {
    if (!part) continue;
    const eq = part.indexOf('=');
    const k = eq >= 0 ? part.slice(0, eq) : part;
    const v = eq >= 0 ? part.slice(eq + 1) : '';
    try {
      params.set(decodeURIComponent(k), decodeURIComponent(v.replace(/\+/g, ' ')));
    } catch {
      params.set(k, v);
    }
  }
  const pane = (params.get('pane') ?? '').trim();
  const server = (params.get('server') ?? '').trim() || undefined;
  const serverId = (params.get('serverId') ?? '').trim() || undefined;
  if (pane && !/^%\d+$/.test(pane)) return null;
  if (!pane && !server && !serverId) return null;
  return {pane, ...(server ? {server} : {}), ...(serverId ? {serverId} : {})};
}

export function alertBannerColorKey(kind: Alert['kind']): 'waiting' | 'error' | 'idle' {
  if (kind === 'waiting') return 'waiting';
  if (kind === 'error') return 'error';
  return 'idle';
}

export function formatAlertBannerText(
  alert: Alert,
  t: (key: 'alertWaiting' | 'alertDone' | 'alertError' | 'anAgent') => string,
): string {
  const name = alert.agent || t('anAgent');
  const verb =
    alert.kind === 'waiting'
      ? t('alertWaiting')
      : alert.kind === 'error'
      ? t('alertError')
      : t('alertDone');
  const detail = alert.kind === 'error' && alert.error_text ? alert.error_text : alert.task;
  return `${name} ${verb}${detail ? ` · ${detail}` : ''}`;
}
