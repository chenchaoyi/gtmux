// markdown.ts — a tiny, dependency-free Markdown subset parser for the chat view
// (agent responses). Pure + tested; rendered by Markdown.tsx. We hand-roll a
// subset (no markdown-it dependency) to stay light on Hermes/RN 0.86 and to fully
// control styling on the always-dark chat surface.
//
// Blocks: heading / paragraph / fenced code / bullet+ordered list / blockquote /
// hr / table (GitHub pipe tables). Inline: **bold**, *italic*, `code`,
// [text](url). Underscore emphasis is intentionally NOT supported — snake_case
// identifiers are common in agent prose and would be mangled into italics.

import {decodeHTML, decodeHTMLStrict} from 'entities/lib/decode.js';

const EXTERNAL_LINK = /^(https?:\/\/|mailto:)/i;
const BARE_URL_TRAILING_PUNCT = /[.,;:!?'，。；：！？、）】》」』]+$/;
const BARE_URL_PREV_SCHEME = /[A-Za-z0-9+.:/@-]/;

function trimBalancedUrlTrailing(raw: string): string {
  let s = raw;
  while (s.length > 0) {
    const last = s[s.length - 1];
    if (last === ')' && (s.match(/\(/g) ?? []).length < (s.match(/\)/g) ?? []).length) {
      s = s.slice(0, -1);
      continue;
    }
    if (last === ']' && (s.match(/\[/g) ?? []).length < (s.match(/\]/g) ?? []).length) {
      s = s.slice(0, -1);
      continue;
    }
    if (last === '}' && (s.match(/\{/g) ?? []).length < (s.match(/\}/g) ?? []).length) {
      s = s.slice(0, -1);
      continue;
    }
    if (BARE_URL_TRAILING_PUNCT.test(last)) {
      s = s.slice(0, -1);
      continue;
    }
    break;
  }
  return s;
}

function isValidDomainLabels(host: string, requireMultiLabel: boolean): boolean {
  const labels = host.split('.');
  if (requireMultiLabel && labels.length < 2) return false;
  for (const label of labels) {
    if (!label || label.startsWith('-') || label.endsWith('-') || label.startsWith('_') || label.endsWith('_')) {
      return false;
    }
    if (!/^[\p{L}\p{N}_-]+$/u.test(label) || !/[\p{L}\p{N}]/u.test(label)) {
      return false;
    }
  }
  if (labels.length >= 2) {
    const tld = labels[labels.length - 1];
    if (tld.length < 2 || !/\p{L}/u.test(tld)) return false;
  }
  return true;
}

function isValidHttpDestination(raw: string): boolean {
  if (!raw || raw.length > 4096 || !/^https?:\/\//i.test(raw) || /[\s<>`\u0000-\u001f\u007f]/.test(raw)) {
    return false;
  }
  const rest = raw.replace(/^https?:\/\//i, '');
  const cut = rest.search(/[/?#]/);
  const authority = cut >= 0 ? rest.slice(0, cut) : rest;
  if (!authority || authority.includes('@')) return false;
  const v6 = /^\[([0-9a-fA-F:]+)\](?::(\d{1,5}))?$/.exec(authority);
  if (v6) {
    if (!v6[1].includes(':')) return false;
    if (v6[2] !== undefined) {
      const port = Number(v6[2]);
      if (!Number.isSafeInteger(port) || port < 1 || port > 65535) return false;
    }
    return true;
  }
  const hostPort = /^([^:]+)(?::(\d{1,5}))?$/.exec(authority);
  if (!hostPort) return false;
  const host = hostPort[1];
  const hasPort = hostPort[2] !== undefined;
  if (hasPort) {
    const port = Number(hostPort[2]);
    if (!Number.isSafeInteger(port) || port < 1 || port > 65535) return false;
  }
  if (host.toLowerCase() === 'localhost') return true;
  if (/^\d{1,3}(?:\.\d{1,3}){3}$/.test(host)) {
    return host.split('.').every(part => Number(part) <= 255);
  }
  return isValidDomainLabels(host, !hasPort);
}

function isValidMailtoAutolink(raw: string): boolean {
  if (!raw || raw.length > 4096 || /[\s<>`\u0000-\u001f\u007f]/.test(raw)) return false;
  const m = /^mailto:([^\s<>@?#/]+)@([^\s<>@?#/]+)(?:\?[^\s<>]*)?$/i.exec(raw);
  if (!m) return false;
  const domain = m[2];
  return domain.toLowerCase() === 'localhost' || isValidDomainLabels(domain, true);
}

function findAngleAutolink(s: string): {idx: number; len: number; href: string} | null {
  const re = /<(https?:\/\/[^\s<>`\u0000-\u001f\u007f]+|mailto:[^\s<>`\u0000-\u001f\u007f]+)>/gi;
  let m: RegExpExecArray | null;
  while ((m = re.exec(s)) !== null) {
    const inner = m[1];
    if (isValidHttpDestination(inner) || isValidMailtoAutolink(inner)) {
      return {idx: m.index, len: m[0].length, href: inner};
    }
  }
  return null;
}

function findBareHttpUrl(s: string): {idx: number; len: number; href: string} | null {
  const re = /https?:\/\/[A-Za-z0-9\-._~:/?#[\]@!$&'()*+,;=%]+/gi;
  let m: RegExpExecArray | null;
  while ((m = re.exec(s)) !== null) {
    if (m.index > 0 && BARE_URL_PREV_SCHEME.test(s[m.index - 1])) continue;
    const trimmed = trimBalancedUrlTrailing(m[0]);
    if (isValidHttpDestination(trimmed)) {
      return {idx: m.index, len: trimmed.length, href: trimmed};
    }
  }
  return null;
}

export type Inline =
  | {t: 'text'; s: string}
  | {t: 'b'; s: string}
  | {t: 'i'; s: string}
  | {t: 'code'; s: string}
  /** ~~struck out~~ —HQ marks a handled item this way rather than deleting it. */
  | {t: 'del'; s: string}
  /** A hard line break (`<br>`): the break is honoured, the tag never shown. */
  | {t: 'br'; s: string}
  | {t: 'link'; s: string; href: string};

export type Align = 'left' | 'center' | 'right';

// A hard line BREAK inside a paragraph. HQ writes `<br>` — it is writing for a reader,
// and a break is the one bit of HTML that survives everywhere else it might be read. The
// parser used to have no node for it, so the tag showed up as literal text AND the break
// it asked for was lost: a paragraph meant as ten short lines arrived as one wall.
export type Block =
  | {t: 'h'; level: number; spans: Inline[]}
  | {t: 'p'; spans: Inline[]}
  | {t: 'code'; lang: string; text: string}
  | {t: 'ul'; items: Inline[][]}
  // start is the FIRST item's number, so a list that begins at 3 renders 3, 4, 5 —
  // and, more importantly, a list the parser had to split still counts on from where
  // it left off instead of restarting at 1.
  | {t: 'ol'; items: Inline[][]; start: number}
  | {t: 'quote'; spans: Inline[]}
  | {t: 'table'; align: Align[]; header: Inline[][]; rows: Inline[][][]}
  | {t: 'hr'};

// codeSpan finds the first code span, CommonMark's way: a run of N backticks opens it and
// the next run of exactly N closes it, so ``a `b` `` is one span holding a backtick. A run
// with no partner is plain text. Matching single backticks pairwise instead split a
// knowledge entry's ``step 1) run `echo X` `` and set the rest of its paragraph in
// monospace (the user's markup, 2026-10-07). One space just inside each end is padding.
function codeSpan(s: string): {idx: number; len: number; s: string} | null {
  const runAt = (i: number) => {
    let j = i;
    while (s[j] === '`') j++;
    return j - i;
  };
  for (let i = 0; i < s.length; ) {
    if (s[i] !== '`') {
      i++;
      continue;
    }
    const n = runAt(i);
    for (let k = i + n; k < s.length; ) {
      if (s[k] !== '`') {
        k++;
        continue;
      }
      const r = runAt(k);
      if (r === n) {
        let body = s.slice(i + n, k);
        if (body.length > 1 && body.startsWith(' ') && body.endsWith(' ') && body.trim()) body = body.slice(1, -1);
        return {idx: i, len: k + n - i, s: body};
      }
      k += r;
    }
    i += n;
  }
  return null;
}

// parseInline splits a line of text into styled spans. It repeatedly finds the
// LEFTMOST match among the patterns, emitting the plain text before it.
export function parseInline(s: string, options?: {allowAutolinks?: boolean}): Inline[] {
  const allowAutolinks = options?.allowAutolinks !== false;
  const out: Inline[] = [];
  let rest = s;
  while (rest.length > 0) {
    let best: {idx: number; len: number; node: Inline} | null = null;
    const consider = (idx: number, len: number, node: Inline) => {
      if (idx >= 0 && (!best || idx < best.idx)) best = {idx, len, node};
    };
    let m: RegExpExecArray | null;
    const code = codeSpan(rest);
    if (code) consider(code.idx, code.len, {t: 'code', s: code.s});
    if ((m = /\[([^\]\r\n]+)\]\((?:<((?:\\[^\r\n]|[^<>\\\r\n])+)>|((?!<)[^)\s]+))\)/.exec(rest))) {
      const rawDestination = m[2] ?? m[3];
      const destination = rawDestination.replace(/\\([!-/:-@[-\x60{-~])/g, '$1');
      // Local paths follow the server's existing Markdown evidence decoder.
      // An external address needs an explicit protocol after strict decoding,
      // and HTML entities must not smuggle a file:, gtmux-file:, local path,
      // or script/data scheme into a clickable link.
      let href = decodeHTML(destination);
      const trimmedHref = href.trim();
      // eslint-disable-next-line no-control-regex
      if (/[\u0000-\u001f\u007f]/.test(href) || /^(?:javascript|data|vbscript):/i.test(trimmedHref)) {
        href = '';
      } else if (EXTERNAL_LINK.test(trimmedHref)) {
        href = decodeHTMLStrict(destination);
        if (!EXTERNAL_LINK.test(href)) href = '';
      } else if (/^file:/i.test(trimmedHref)) {
        if (!/^file:\/\//i.test(rawDestination)) href = '';
      } else if (/^gtmux-file:/i.test(trimmedHref)) {
        if (!/^gtmux-file:/i.test(rawDestination)) href = '';
      } else if (/^(?:\/|\.\.?\/|~\/)/.test(trimmedHref)) {
        if (!/^(?:\/|\.\.?\/|~\/)/.test(rawDestination)) href = '';
      }
      consider(m.index, m[0].length, {t: 'link', s: m[1], href});
    }
    if (allowAutolinks) {
      const angle = findAngleAutolink(rest);
      if (angle) consider(angle.idx, angle.len, {t: 'link', s: angle.href, href: angle.href});
      const bare = findBareHttpUrl(rest);
      if (bare) consider(bare.idx, bare.len, {t: 'link', s: bare.href, href: bare.href});
    }
    if ((m = /\*\*([^*]+)\*\*/.exec(rest))) consider(m.index, m[0].length, {t: 'b', s: m[1]});
    if ((m = /\*([^*\n]+)\*/.exec(rest))) consider(m.index, m[0].length, {t: 'i', s: m[1]});
    if ((m = /~~([^~]+)~~/.exec(rest))) consider(m.index, m[0].length, {t: 'del', s: m[1]});
    // `<br>`, `<br/>`, `<br />` — a hard break, not text.
    if ((m = /<br\s*\/?>/i.exec(rest))) consider(m.index, m[0].length, {t: 'br', s: ''});
    if (!best) {
      out.push({t: 'text', s: rest});
      break;
    }
    const b: {idx: number; len: number; node: Inline} = best;
    if (b.idx > 0) out.push({t: 'text', s: rest.slice(0, b.idx)});
    out.push(b.node);
    rest = rest.slice(b.idx + b.len);
  }
  return out;
}

interface FenceInfo {
  char: '`' | '~';
  len: number;
  lang: string;
}

function matchFenceOpen(line: string): FenceInfo | null {
  const m = /^\s*(`{3,}|~{3,})(.*)$/.exec(line);
  if (!m) return null;
  const marker = m[1];
  const char = marker[0] as '`' | '~';
  const rest = m[2];
  // Per CommonMark, backtick fence info strings cannot contain backticks, so a
  // single-line triple-backtick code span does not open a fenced code block.
  if (char === '`' && rest.includes('`')) return null;
  return {char, len: marker.length, lang: rest.trim()};
}

function isFenceClose(line: string, char: '`' | '~', len: number): boolean {
  const m = /^\s*(`{3,}|~{3,})\s*$/.exec(line);
  return !!m && m[1][0] === char && m[1].length >= len;
}
const HR = /^\s*([-*_])(\s*\1){2,}\s*$/;
const HEADING = /^\s*(#{1,6})\s+(.*)$/;
const QUOTE = /^\s*>\s?/;
const BULLET = /^\s*[-*+]\s+/;
const ORDERED = /^\s*\d+\.\s+/;
// A GitHub pipe-table separator row, e.g. `|---|:--:|--:|` (cells of dashes with
// optional alignment colons). Must contain a pipe, so a bare `---` stays an <hr>.
const TABLE_SEP = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/;

// splitRow splits a `| a | b |` row into trimmed cells (leading/trailing pipes
// dropped), each parsed as inline spans.
function splitRow(line: string): Inline[][] {
  let s = line.trim();
  if (s.startsWith('|')) s = s.slice(1);
  if (s.endsWith('|')) s = s.slice(0, -1);
  return s.split('|').map(c => parseInline(c.trim()));
}

// parseAlign reads a separator row into per-column alignments (`:--`/`:-:`/`--:`).
function parseAlign(line: string): Align[] {
  let s = line.trim();
  if (s.startsWith('|')) s = s.slice(1);
  if (s.endsWith('|')) s = s.slice(0, -1);
  return s.split('|').map(c => {
    const t = c.trim();
    const l = t.startsWith(':');
    const r = t.endsWith(':');
    return l && r ? 'center' : r ? 'right' : 'left';
  });
}

// isTableStart: a header row containing a pipe, immediately followed by a
// separator row — the GitHub pipe-table shape.
function isTableStart(lines: string[], i: number): boolean {
  return (
    lines[i].includes('|') &&
    i + 1 < lines.length &&
    lines[i + 1].includes('|') &&
    TABLE_SEP.test(lines[i + 1])
  );
}

// parseBlocks turns Markdown source into a flat list of blocks (line-based).
// isLazyContinuation reports whether lines[i] continues the list item above it: any
// non-blank line that does not itself start a block. Kept beside the parser because the
// set of "block starters" it negates must stay in step with the branches above it.
function isLazyContinuation(lines: string[], i: number): boolean {
  const l = lines[i];
  return (
    l.trim() !== '' &&
    !matchFenceOpen(l) &&
    !HR.test(l) &&
    !HEADING.test(l) &&
    !QUOTE.test(l) &&
    !BULLET.test(l) &&
    !ORDERED.test(l) &&
    !isTableStart(lines, i)
  );
}

/**
 * HTML comments are the author writing to themselves, not to the reader.
 *
 * The situation board opens with a hidden HTML comment note that HQ leaves for
 * whoever edits the board next. Rendered, it was the first thing a reader saw under the
 * section heading: an instruction addressed to someone else, in the most prominent place
 * on the page. Stripped before parsing rather than skipped as a block, because a comment
 * can open and close mid-line. Fenced code blocks (``` or ~~~) are kept verbatim so
 * code examples containing HTML comments are never corrupted.
 */
export function stripComments(src: string): string {
  const parts = src.split(/(\r?\n)/);
  let out = '';
  let plain = '';
  let fence: FenceInfo | null = null;
  const flushPlain = () => {
    if (!plain) return;
    out += plain.replace(/<!--[\s\S]*?-->/g, '');
    plain = '';
  };
  for (let i = 0; i < parts.length; i += 2) {
    const line = parts[i];
    const eol = parts[i + 1] ?? '';
    if (fence) {
      out += line + eol;
      if (isFenceClose(line, fence.char, fence.len)) fence = null;
      continue;
    }
    const opened = matchFenceOpen(line);
    if (opened) {
      flushPlain();
      out += line + eol;
      fence = opened;
      continue;
    }
    plain += line + eol;
  }
  flushPlain();
  return out;
}

export function parseBlocks(src: string): Block[] {
  const lines = stripComments(src).replace(/\r\n/g, '\n').split('\n');
  const blocks: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];

    const fence = matchFenceOpen(line);
    if (fence) {
      const body: string[] = [];
      i++;
      while (i < lines.length && !isFenceClose(lines[i], fence.char, fence.len)) {
        body.push(lines[i]);
        i++;
      }
      i++; // skip the closing fence (no-op if EOF)
      blocks.push({t: 'code', lang: fence.lang, text: body.join('\n')});
      continue;
    }
    if (line.trim() === '') {
      i++;
      continue;
    }
    if (HR.test(line)) {
      blocks.push({t: 'hr'});
      i++;
      continue;
    }
    const h = HEADING.exec(line);
    if (h) {
      blocks.push({t: 'h', level: h[1].length, spans: parseInline(h[2].trim())});
      i++;
      continue;
    }
    if (QUOTE.test(line)) {
      const q: string[] = [];
      while (i < lines.length && QUOTE.test(lines[i])) {
        q.push(lines[i].replace(QUOTE, ''));
        i++;
      }
      blocks.push({t: 'quote', spans: parseInline(q.join(' '))});
      continue;
    }
    if (BULLET.test(line) || ORDERED.test(line)) {
      // One branch for both list kinds, because the thing that was broken is shared: an
      // item's CONTINUATION lines (the wrapped prose under "1. …") used to end the list.
      // Every item then became its own single-item block, so an ordered list rendered as
      // "1." over and over — reported against a chat message whose terminal original read
      // 1, 2, 3, 4, 5 (2026-08-09).
      const ordered = ORDERED.test(line);
      const marker = ordered ? ORDERED : BULLET;
      const start = ordered ? parseInt(line.match(/\d+/)?.[0] ?? '1', 10) : 1;
      const items: Inline[][] = [];
      while (i < lines.length && marker.test(lines[i])) {
        const parts = [lines[i].replace(marker, '')];
        i++;
        // Lazy continuation, as CommonMark defines it: a following line that starts no
        // block of its own belongs to the item, indented or not. Only a blank line, a new
        // item, or another block starter ends it.
        while (i < lines.length && isLazyContinuation(lines, i)) {
          parts.push(lines[i].trim());
          i++;
        }
        items.push(parseInline(parts.join(' ')));
      }
      blocks.push(ordered ? {t: 'ol', items, start} : {t: 'ul', items});
      continue;
    }
    if (isTableStart(lines, i)) {
      const header = splitRow(lines[i]);
      const align = parseAlign(lines[i + 1]);
      i += 2;
      const rows: Inline[][][] = [];
      while (i < lines.length && lines[i].trim() !== '' && lines[i].includes('|')) {
        rows.push(splitRow(lines[i]));
        i++;
      }
      blocks.push({t: 'table', align, header, rows});
      continue;
    }
    // paragraph: gather consecutive lines until a blank or a block starter.
    const para: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() !== '' &&
      !matchFenceOpen(lines[i]) &&
      !HR.test(lines[i]) &&
      !HEADING.test(lines[i]) &&
      !QUOTE.test(lines[i]) &&
      !BULLET.test(lines[i]) &&
      !ORDERED.test(lines[i]) &&
      !isTableStart(lines, i)
    ) {
      para.push(lines[i]);
      i++;
    }
    blocks.push({t: 'p', spans: parseInline(para.join(' '))});
  }
  return blocks;
}
