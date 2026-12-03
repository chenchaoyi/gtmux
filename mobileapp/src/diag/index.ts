// The phone's diagnostics buffer (openspec change `diagnostics`, phase 3).
//
// On 2026-09-19 a phone could not pair with a Mac and the phone kept no record of why:
// what it scanned, what it asked, what came back. This is that record. It holds the last
// MAX_ENTRIES entries in the same schema the Mac's log store uses (`gtmux logs --json`),
// so a pasted buffer reads beside the Mac's side of the same minutes. It lives only on
// this device, is bounded by count and by size, and leaves it only when the person taps
// Copy or Share in Settings → Diagnostics.
//
// Entries carry no content: no message text, no screen, no transcript. Credentials are
// replaced where the entry is written, not at each call site, because a call site that
// logs a URL or an error string cannot be trusted to have looked for a token first.

import AsyncStorage from '@react-native-async-storage/async-storage';

export const MAX_ENTRIES = 500;
export const MAX_BYTES = 200 * 1024;
export const REDACTED = '‹redacted›';
const STORAGE_KEY = 'gtmux.diag.v1';

export type Level = 'debug' | 'info' | 'warn' | 'error';
export type Outcome = 'ok' | 'refused' | 'failed';
type Scalar = string | number | boolean;

// Entry mirrors internal/diag's Entry, with component "phone".
export interface Entry {
  ts: string;
  level: Level;
  component: 'phone';
  kind: 'diag' | 'act';
  event: string;
  actor?: string;
  target?: string;
  outcome?: Outcome;
  msg?: string;
  attrs?: Record<string, Scalar>;
}

// ---- time, in the store's layout: 2026-09-19T09:36:05.123+08:00 ----------------------

const pad = (n: number, w = 2) => String(n).padStart(w, '0');

export function stamp(d: Date): string {
  const off = -d.getTimezoneOffset();
  const sign = off >= 0 ? '+' : '-';
  const a = Math.abs(off);
  return (
    `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}` +
    `T${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}.${pad(d.getMilliseconds(), 3)}` +
    `${sign}${pad(Math.floor(a / 60))}:${pad(a % 60)}`
  );
}

// ---- redaction ------------------------------------------------------------------------

const CREDENTIAL_KEYS = new Set([
  'token', 'secret', 'password', 'auth', 'authorization', 'cookie', 'code', 'enrollcode',
]);

export function isCredentialKey(k: string): boolean {
  const l = k.toLowerCase();
  return CREDENTIAL_KEYS.has(l) || l.endsWith('token') || l.endsWith('_secret') || l.endsWith('password');
}

const SHAPES: RegExp[] = [
  // Every fragment a pairing or share link may carry, leading the fragment (#) or after
  // another parameter in it (&): c (pairing code), code (a share link's code, lasting as
  // long as the link), g (guest token), t (legacy token). #code= was missing, so a share
  // link's code was kept unless something had registered it (%12, 2026-10-06). The key
  // stays, so a reader still sees a link was there.
  /([#&](?:code|c|g|t)=)[^\s"&]+/gi,
  /([?&](?:token|code|enrollCode)=)[^&\s"]+/gi, // a credential in a query
  /(authorization:?\s*)(?:bearer\s+|basic\s+)?\S+/gi,
  /bearer\s+[A-Za-z0-9._~+/=-]+/gi,
];

export class Redactor {
  private secrets = new Set<string>();

  // register makes every later entry replace s wherever it appears: the app registers
  // each paired Mac's token, and a pairing code while it is being redeemed. Values
  // shorter than 8 characters are ignored; they would match ordinary text.
  register(s: string | undefined | null): void {
    const t = (s ?? '').trim();
    if (t.length >= 8) this.secrets.add(t);
  }

  text(s: string): string {
    let out = s;
    for (const sec of this.secrets) {
      if (out.includes(sec)) out = out.split(sec).join(REDACTED);
    }
    for (const re of SHAPES) {
      out = out.replace(re, (m, p1) => (typeof p1 === 'string' && m.startsWith(p1) ? p1 + REDACTED : REDACTED));
    }
    return out;
  }
}

// ---- the buffer ------------------------------------------------------------------------

export interface Store {
  getItem(k: string): Promise<string | null>;
  setItem(k: string, v: string): Promise<void>;
  removeItem(k: string): Promise<void>;
}

const byteLength = (s: string): number => {
  let n = 0;
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i);
    if (c < 0x80) n += 1;
    else if (c < 0x800) n += 2;
    else if (c >= 0xd800 && c <= 0xdbff) {
      n += 4;
      i++;
    } else n += 3;
  }
  return n;
};

// DiagBuffer is the bounded record. Every entry is kept as the line it will be written and
// copied as, so the size bound is the size of what a person shares.
export class DiagBuffer {
  private lines: string[] = [];
  private bytes = 0;
  private saveTimer: ReturnType<typeof setTimeout> | null = null;
  readonly redact = new Redactor();

  constructor(
    private store: Store | null,
    private now: () => Date = () => new Date(),
    private maxEntries = MAX_ENTRIES,
    private maxBytes = MAX_BYTES,
  ) {}

  // load restores what an earlier run kept. Entries written before it resolves stay, after
  // the restored ones.
  async load(): Promise<void> {
    if (!this.store) return;
    let raw: string | null = null;
    try {
      raw = await this.store.getItem(STORAGE_KEY);
    } catch {
      return;
    }
    if (!raw) return;
    const earlier = raw.split('\n').filter(l => l.length > 0);
    const current = this.lines;
    this.lines = [];
    this.bytes = 0;
    for (const l of [...earlier, ...current]) this.push(l);
  }

  record(e: Omit<Entry, 'ts' | 'component'>): void {
    const clean: Entry = {ts: stamp(this.now()), component: 'phone', ...e} as Entry;
    if (clean.msg) clean.msg = this.redact.text(clean.msg);
    if (clean.target) clean.target = this.redact.text(clean.target);
    if (clean.attrs) {
      const a: Record<string, Scalar> = {};
      for (const [k, v] of Object.entries(clean.attrs)) {
        if (v === undefined || v === null) continue;
        a[k] = isCredentialKey(k) ? REDACTED : typeof v === 'string' ? this.redact.text(v) : v;
      }
      clean.attrs = Object.keys(a).length ? a : undefined;
      if (!clean.attrs) delete clean.attrs;
    }
    let line: string;
    try {
      line = JSON.stringify(clean);
    } catch {
      return;
    }
    this.push(line);
    this.scheduleSave();
  }

  private push(line: string): void {
    const n = byteLength(line) + 1;
    if (n > this.maxBytes) return;
    this.lines.push(line);
    this.bytes += n;
    while (this.lines.length > this.maxEntries || this.bytes > this.maxBytes) {
      const dropped = this.lines.shift()!;
      this.bytes -= byteLength(dropped) + 1;
    }
  }

  private scheduleSave(): void {
    if (!this.store || this.saveTimer) return;
    this.saveTimer = setTimeout(() => {
      this.saveTimer = null;
      this.flush();
    }, 1000);
    // A pending save must never be what keeps a process alive (a test runner's worker).
    (this.saveTimer as any)?.unref?.();
  }

  // flush writes the buffer now (the debounced save calls it; so does a test).
  async flush(): Promise<void> {
    if (!this.store) return;
    try {
      await this.store.setItem(STORAGE_KEY, this.lines.join('\n'));
    } catch {
      /* a record that cannot be kept must not take the app down */
    }
  }

  async clear(): Promise<void> {
    if (this.saveTimer) {
      clearTimeout(this.saveTimer);
      this.saveTimer = null;
    }
    this.lines = [];
    this.bytes = 0;
    try {
      await this.store?.removeItem(STORAGE_KEY);
    } catch {
      /* ignore */
    }
  }

  entries(): Entry[] {
    return this.lines.map(l => JSON.parse(l) as Entry);
  }

  stats(): {count: number; bytes: number} {
    return {count: this.lines.length, bytes: this.bytes};
  }

  // text is what Copy and Share hand over: one header line naming the app, then the
  // entries as JSON lines, the shape `gtmux logs --json` prints on the Mac.
  text(header: Record<string, Scalar>): string {
    return [JSON.stringify({gtmuxPhoneDiagnostics: 1, ...header}), ...this.lines].join('\n') + '\n';
  }
}

// ---- the app's one buffer --------------------------------------------------------------

export const diagBuffer = new DiagBuffer(AsyncStorage as unknown as Store);

// ---- requests --------------------------------------------------------------------------

// ApiWatch records failed requests without letting a dead Mac fill the buffer. The app
// polls every few seconds, so an offline Mac would otherwise push the pairing attempt
// that explains it out of the buffer within minutes. The first failure of a request is
// written, repeats within a minute are counted into the next entry, and the first
// success after failures is written once, with how many there were. Each origin and
// method/path has its own state; another server's success cannot clear it.
export class ApiWatch {
  private failing = new Map<string, {since: number; count: number; total: number; writes: number; signature: string; lastWritten: number}>();

  constructor(
    private buf: DiagBuffer,
    private now: () => number = () => Date.now(),
    private quietMs = 60_000,
  ) {}

  // Route contains method/path; the source origin is a separate sampling key.
  static route(method: string, url: string): string {
    const path = url.replace(/^https?:\/\/[^/]+/, '').split('?')[0].split('#')[0];
    return `${method.toUpperCase()} ${path}`;
  }

  // Keep only the transport address: no userinfo, query, fragment or credential.
  // Push receipts pass the base URL so Direct prefixes still identify the server.
  static server(url: string): string | undefined {
    const match = /^(https?):\/\/([^/?#\s]+)([^?#\s]*)/i.exec(url);
    const authority = match?.[2].split('@').pop();
    if (!match || !authority) return undefined;
    return `${match[1].toLowerCase()}://${authority.toLowerCase()}${match[3]}`.replace(/\/+$/, '');
  }

  static origin(url: string): string | undefined {
    return ApiWatch.server(url)?.match(/^https?:\/\/[^/]+/)?.[0];
  }

  failed(route: string, what: {status?: number; error?: string; reason?: 'timeout' | 'network' | 'suspended'; timeoutMs?: number}, ms: number, source?: string): void {
    const origin = source ? ApiWatch.origin(source) : undefined;
    if (what.reason === 'suspended') {
      this.buf.record({
        level: 'info', kind: 'diag', event: 'api.failed', msg: 'a request was interrupted while the app was suspended',
        attrs: {
          route, ms, ...(origin ? {origin} : {}),
          ...(what.timeoutMs !== undefined ? {timeout_ms: what.timeoutMs} : {}),
          reason: 'suspended',
        },
      });
      return;
    }
    const key = JSON.stringify([origin ?? null, route]);
    const t = this.now();
    const f = this.failing.get(key);
    // An authentication error must not disappear behind a recent gateway error.
    const signature = JSON.stringify([what.status ?? null, what.reason ?? null, what.timeoutMs ?? null, what.error ?? null]);
    const sameSignature = !!f && f.signature === signature;
    // Widen the quiet window exponentially for persistent identical failures
    // (1m -> 2m -> 4m -> 8m -> 16m -> 32m -> 64m) while keeping repeats counted.
    const quiet = sameSignature ? this.quietMs * 2 ** Math.min(Math.max(0, f.writes - 1), 6) : this.quietMs;
    if (sameSignature && t - f.lastWritten < quiet) {
      f.count++;
      f.total++;
      return;
    }
    const repeats = f ? f.count : 0;
    const writes = sameSignature ? f.writes + 1 : 1;
    this.failing.set(key, {since: f?.since ?? t, count: 0, total: (f?.total ?? 0) + 1, writes, signature, lastWritten: t});
    this.buf.record({
      level: 'warn', kind: 'diag', event: 'api.failed', msg: 'a request to the server did not succeed',
      attrs: {
        route, ms, ...(origin ? {origin} : {}),
        ...(what.timeoutMs !== undefined ? {timeout_ms: what.timeoutMs} : {}),
        ...(what.status !== undefined ? {status: what.status} : {}),
        ...(what.error ? {error: what.error} : {}),
        ...(what.reason ? {reason: what.reason} : {}),
        ...(repeats ? {repeats} : {}),
      },
    });
  }

  ok(route: string, source?: string): void {
    const origin = source ? ApiWatch.origin(source) : undefined;
    const key = JSON.stringify([origin ?? null, route]);
    const f = this.failing.get(key);
    if (!f) return;
    this.failing.delete(key);
    this.buf.record({
      level: 'info', kind: 'diag', event: 'api.recovered', msg: 'a request that was failing succeeds again',
      attrs: {route, ...(origin ? {origin} : {}), failingSec: Math.round((this.now() - f.since) / 1000), failures: f.total, ...(f.count ? {repeats: f.count} : {})},
    });
  }
}

export const apiWatch = new ApiWatch(diagBuffer);

export const Diag = {
  info(event: string, msg: string, attrs?: Record<string, Scalar | undefined>): void {
    diagBuffer.record({level: 'info', kind: 'diag', event, msg, attrs: attrs as Record<string, Scalar>});
  },
  warn(event: string, msg: string, attrs?: Record<string, Scalar | undefined>): void {
    diagBuffer.record({level: 'warn', kind: 'diag', event, msg, attrs: attrs as Record<string, Scalar>});
  },
  // act records something the phone did. A refused act is a warning and a failed one an
  // error, as on the Mac.
  act(event: string, target: string, outcome: Outcome, msg: string, attrs?: Record<string, Scalar | undefined>): void {
    const level: Level = outcome === 'failed' ? 'error' : outcome === 'refused' ? 'warn' : 'info';
    diagBuffer.record({
      level, kind: 'act', event, actor: 'phone', target, outcome, msg,
      attrs: attrs as Record<string, Scalar>,
    });
  },
  secret(s: string | undefined | null): void {
    diagBuffer.redact.register(s);
  },
};

// describeBuffer is the Settings row's summary: how much is kept, and that it stays here.
export function describeBuffer(st: {count: number; bytes: number}, zh: boolean): string {
  if (st.count === 0) {
    return zh ? '暂无记录。发生问题时会在这里留下线索。' : 'No logs yet. Problems will leave clues here.';
  }
  const kb = Math.max(1, Math.round(st.bytes / 1024));
  return zh
    ? `最近 ${st.count} 条 · ${kb} KB。日志保存在这台设备上。`
    : `Last ${st.count} entr${st.count === 1 ? 'y' : 'ies'} · ${kb} KB. Logs stay on this device.`;
}
