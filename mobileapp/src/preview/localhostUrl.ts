// Pure loopback HTTP URL parser and prose splitter for in-app localhost dev server preview.
// Intentionally requires an explicit port (1..65535) and literal loopback host
// (127.0.0.1, localhost, or [::1]) so ordinary prose and non-loopback links are untouched.

export interface LocalhostPreviewTarget {
  url: string;
  host: '127.0.0.1' | 'localhost' | '[::1]';
  port: number;
  hostPort: string;
  path: string;
}

const LOOPBACK_EXACT =
  /^http:\/\/(127\.0\.0\.1|localhost|\[::1\]):(\d{1,5})((?:\/|\?|#)[^\s<>[\]`"'{}|\\^]*)?$/i;

const LOOPBACK_IN_TEXT =
  /http:\/\/(?:127\.0\.0\.1|localhost|\[::1\]):\d{1,5}(?:[/?#][A-Za-z0-9\-._~:/?#[\]@!$&'()*+,;=%]*)?/gi;

const TRAILING_PUNCT = /[.,;:!?)'"，。；：！？、）】》」』]+$/;

function trimBalancedTrailing(raw: string): string {
  let s = raw;
  while (s.length > 0) {
    const last = s[s.length - 1];
    if (last === ')') {
      const opens = (s.match(/\(/g) ?? []).length;
      const closes = (s.match(/\)/g) ?? []).length;
      if (closes > opens) {
        s = s.slice(0, -1);
        continue;
      }
      break;
    }
    if (last === ']') {
      const opens = (s.match(/\[/g) ?? []).length;
      const closes = (s.match(/\]/g) ?? []).length;
      if (closes > opens) {
        s = s.slice(0, -1);
        continue;
      }
      break;
    }
    if (TRAILING_PUNCT.test(last)) {
      s = s.slice(0, -1);
      continue;
    }
    break;
  }
  return s;
}

export function parseLocalhostPreviewURL(raw: string): LocalhostPreviewTarget | null {
  if (!raw || raw.length > 4096 || /[\u0000-\u001f\u007f]/.test(raw)) return null;
  const trimmed = raw.trim();
  const authorityEnd = trimmed.indexOf('/', 7);
  const queryStart = trimmed.indexOf('?', 7);
  const hashStart = trimmed.indexOf('#', 7);
  const cutPoints = [authorityEnd, queryStart, hashStart].filter(i => i >= 0);
  const authority = cutPoints.length > 0 ? trimmed.slice(7, Math.min(...cutPoints)) : trimmed.slice(7);
  if (authority.includes('@')) return null;
  const match = LOOPBACK_EXACT.exec(trimmed);
  if (!match) return null;
  const rawHost = match[1].toLowerCase() as LocalhostPreviewTarget['host'];
  const port = Number(match[2]);
  if (!Number.isSafeInteger(port) || port < 1 || port > 65535) return null;
  const rawSuffix = match[3] || '/';
  const path = rawSuffix.startsWith('/') ? rawSuffix : `/${rawSuffix}`;
  if (path.startsWith('//') || path.startsWith('/\\')) return null;
  const hostPort = `${rawHost}:${port}`;
  return {
    url: `http://${hostPort}${path}`,
    host: rawHost,
    port,
    hostPort,
    path,
  };
}

export type LocalhostTextSegment =
  | {t: 'text'; s: string}
  | {t: 'preview'; target: LocalhostPreviewTarget; raw: string};

export function splitTextWithLocalhostURLs(text: string): LocalhostTextSegment[] {
  if (!text || !/http:\/\//i.test(text)) return [{t: 'text', s: text}];
  const out: LocalhostTextSegment[] = [];
  LOOPBACK_IN_TEXT.lastIndex = 0;
  let lastIndex = 0;
  let match: RegExpExecArray | null;
  while ((match = LOOPBACK_IN_TEXT.exec(text)) !== null) {
    const start = match.index;
    const candidate = trimBalancedTrailing(match[0]);
    const target = parseLocalhostPreviewURL(candidate);
    if (!target) continue;
    if (start > lastIndex) out.push({t: 'text', s: text.slice(lastIndex, start)});
    out.push({t: 'preview', target, raw: candidate});
    lastIndex = start + candidate.length;
    LOOPBACK_IN_TEXT.lastIndex = lastIndex;
  }
  if (out.length === 0) return [{t: 'text', s: text}];
  if (lastIndex < text.length) out.push({t: 'text', s: text.slice(lastIndex)});
  return out;
}

export class WebPreviewError extends Error {
  constructor(
    public reason: 'unsupported' | 'unsupported_route' | 'forbidden' | 'invalid' | 'failed',
  ) {
    super(reason);
  }
}

export function webPreviewErrorMessage(reason: WebPreviewError['reason'], zh: boolean): string {
  if (reason === 'unsupported') {
    return zh
      ? '当前 App 版本暂不支持本地 Web 服务预览，可以复制地址。'
      : 'Local web server preview is unavailable in this app version. You can copy the URL.';
  }
  if (reason === 'unsupported_route') {
    return zh
      ? '当前连接是路径前缀共享隧道，暂不支持本地 Web 服务预览；请切到局域网或独立子域名隧道后重试。'
      : 'Local web server preview requires a LAN address or dedicated-domain tunnel (path-prefixed shared tunnels are not supported).';
  }
  if (reason === 'forbidden') {
    return zh
      ? '本地服务预览仅对已配对的本机设备开放。'
      : 'Local web server preview is available on paired owner devices only.';
  }
  if (reason === 'invalid') {
    return zh
      ? '仅支持预览本机 HTTP 服务地址（127.0.0.1、localhost 或 [::1] 且带端口号）。'
      : 'Only local HTTP server URLs with an explicit port (127.0.0.1, localhost, or [::1]) can be previewed.';
  }
  return zh
    ? '暂时无法打开本地预览，请检查连接与本地服务状态后重试。'
    : 'Could not open local preview. Check the connection and local server, then try again.';
}
