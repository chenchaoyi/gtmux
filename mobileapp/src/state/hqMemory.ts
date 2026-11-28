// The phone's copy of the supervisor's memory (MOBILE §17.4).
//
// HQ's memory is the one thing gtmux keeps that cannot be reproduced: a board it has
// rewritten for months, a curated knowledge base, and a `LOCAL.md` the operator
// personalised once and which is never rewritten, so losing it does not self-heal. The
// Mac snapshots locally now, which covers a deletion; it does not cover the disk.
//
// The phone is the answer that needs no setup. It is already paired, and a file in this
// app's Documents directory is included in the iPhone's own backup — no account to
// configure, nothing to remember, and replacing a phone brings the copy back with
// everything else.
//
// The honest limit, and the reason the UI says it out loud: iOS exposes no API for "when
// did my last backup run". This can report that the file is included in the backup; it
// cannot report that the backup happened. So the same screen offers to hand the file to
// the share sheet, because putting it in Files or iCloud Drive yourself is the version
// you can verify, and it is one tap.

import {NativeModules, Platform, Share} from 'react-native';

export interface MemoryCopy {
  /** Local file path, for the share sheet. */
  path: string;
  url: string;
  bytes: number;
  /** Epoch seconds the copy was taken. */
  at: number;
}

interface HQMemoryNative {
  save(url: string, token: string): Promise<MemoryCopy>;
  state(): Promise<MemoryCopy | null>;
  forget(): Promise<void>;
  share?(): Promise<void>;
}

// Read on each call rather than captured at import: the module is registered by the
// bridge, and capturing it at module scope ties this file to a load order it does not
// control (and makes it untestable without reloading the whole module).
function nat(): HQMemoryNative | undefined {
  return (NativeModules as {HQMemory?: HQMemoryNative}).HQMemory;
}

/** memoryURL is the endpoint on a paired Mac, from its base URL. */
export function memoryURL(base: string): string {
  return base.replace(/\/+$/, '') + '/api/hq/memory';
}

/**
 * A copy is STALE when the Mac has almost certainly moved on.
 *
 * A day, because that is the Mac's own snapshot cadence: a phone copy fresher than the
 * newest thing on the Mac would be a promise nobody can keep, and one older than a day
 * is a day of the supervisor's thinking that exists in one place.
 */
export const STALE_SECS = 24 * 3600;

export function isStale(copy: MemoryCopy | null, nowSecs: number): boolean {
  if (!copy) return true;
  return nowSecs - copy.at >= STALE_SECS;
}

/**
 * describeCopy is the line the settings row shows.
 *
 * It says the SIZE, not just a tick: "backed up" and "6 MB of irreplaceable notes are
 * backed up" are different sentences, and only the second one tells you what you would
 * lose. It never claims the iPhone backup ran — see the note at the top of this file.
 */
export function describeCopy(copy: MemoryCopy | null, nowSecs: number, zh: boolean): string {
  if (!copy) {
    return zh ? '这台设备上还没有副本' : 'no copy on this device yet';
  }
  const age = relAge(nowSecs - copy.at, zh);
  return zh
    ? `${humanBytes(copy.bytes)} · ${age}取回`
    : `${humanBytes(copy.bytes)} · fetched ${age}`;
}

export function humanBytes(n: number): string {
  if (n >= 1 << 20) return `${(n / (1 << 20)).toFixed(1)} MB`;
  if (n >= 1 << 10) return `${Math.round(n / (1 << 10))} KB`;
  return `${n} B`;
}

function relAge(secs: number, zh: boolean): string {
  if (secs < 60) return zh ? '刚刚' : 'just now';
  if (secs < 3600) return zh ? `${Math.floor(secs / 60)} 分钟前` : `${Math.floor(secs / 60)}m ago`;
  if (secs < 86400) return zh ? `${Math.floor(secs / 3600)} 小时前` : `${Math.floor(secs / 3600)}h ago`;
  return zh ? `${Math.floor(secs / 86400)} 天前` : `${Math.floor(secs / 86400)}d ago`;
}

/** Reads what is stored, or null. Never throws: a missing module is "no copy". */
export async function readCopy(): Promise<MemoryCopy | null> {
  const n = nat();
  if (!n) return null;
  try {
    return await n.state();
  } catch {
    return null;
  }
}

/**
 * Fetches a fresh copy from the paired Mac.
 *
 * Errors are RETURNED, not thrown: this runs from a button the operator pressed, and a
 * silent failure on a backup screen is the worst outcome available — it would leave them
 * believing they have a copy they do not have.
 */
export function localizeMemoryError(raw: string, zh = false): string {
  const msg = (raw ?? '').trim();
  if (!msg) {
    return zh ? '未能从服务器获取副本，请重试。' : 'Could not fetch a copy from the server. Please try again.';
  }
  if (/unavailable on this build/i.test(msg)) {
    return zh ? '当前安装包不支持本地备份副本。' : 'Backup copy is unavailable on this build.';
  }
  if (/exceeds the import limit|too large|413/i.test(msg)) {
    return zh ? '副本体积超出导入上限。' : 'The memory archive exceeds the size limit.';
  }
  if (/download cancelled|cancelled|canceled/i.test(msg)) {
    return zh ? '下载已取消。' : 'Download cancelled.';
  }
  if (/401|403|unauthorized|forbidden/i.test(msg)) {
    return zh
      ? '这台服务器未授权当前设备获取副本（HTTP 401/403）。请重新配对后再试。'
      : `This device is not authorized to fetch the archive (${msg}). Pair again and retry.`;
  }
  if (/could not provide a memory archive|500|502|503|404/i.test(msg)) {
    return zh
      ? '服务器暂时无法生成备份档案，请检查服务器上的 gtmux 状态后重试。'
      : 'The server could not provide a memory archive. Check gtmux on the server and try again.';
  }
  if (/could not save this copy|disk|space|io/i.test(msg)) {
    return zh ? '无法在当前设备上保存副本，请检查存储空间后重试。' : 'Could not save this copy on this device.';
  }
  if (/network|fetch|timeout|timed out|connect|offline/i.test(msg)) {
    return zh ? '无法连接服务器，请检查网络后重试。' : 'Could not reach the server. Check the connection and try again.';
  }
  if (zh && /^[\x20-\x7e]+$/.test(msg)) {
    return '未能从服务器获取副本，请检查连接后重试。';
  }
  return msg;
}

export async function fetchCopy(base: string, token: string, zh?: boolean): Promise<{copy?: MemoryCopy; error?: string}> {
  const n = nat();
  if (!n) return {error: zh === undefined ? 'unavailable on this build' : localizeMemoryError('unavailable on this build', zh)};
  try {
    return {copy: await n.save(memoryURL(base), token)};
  } catch (e) {
    const raw = String((e as {message?: string})?.message ?? e);
    return {error: zh === undefined ? raw : localizeMemoryError(raw, zh)};
  }
}

export async function forgetCopy(): Promise<void> {
  const n = nat();
  if (!n) return;
  try {
    await n.forget();
  } catch {
    // best-effort: the row re-reads state either way
  }
}

/** Android shares a narrowly granted content URI; iOS uses its native file share sheet. */
export async function shareCopy(copy: MemoryCopy): Promise<void> {
  if (Platform.OS === 'android') {
    const module = nat();
    if (!module?.share) throw new Error('File export is unavailable on this build');
    await module.share();
  } else {
    await Share.share({url: copy.url});
  }
}
