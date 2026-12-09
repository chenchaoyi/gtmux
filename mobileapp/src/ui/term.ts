// Pure span/glyph helpers for the native terminal renderer (NativeTerm),
// extracted so the cursor-cell rewriting and glyph normalization are
// unit-testable without rendering a component.

import {AnsiLine, AnsiOpts, Span, parseAnsi} from './ansi';

// nativeFontFamily resolves the font-pref config to an actual iOS font family,
// the SINGLE source of truth shared by the terminal renderer AND the chat view so
// they always match. Native only has system fonts linked (the bundled picker
// woff2 are webview-only), so every pref currently resolves to the system
// monospace; centralized here so when native font-linking lands, both surfaces
// follow the same config automatically.
export function nativeFontFamily(_fontPref?: string, platform = 'ios'): string {
  return platform === 'android' ? 'monospace' : 'Menlo';
}

// GOAL: the terminal view in the app must look exactly like the real terminal.
// iOS Core Text draws some symbols as a COLOR emoji where a terminal renders a plain
// monospace TEXT glyph. Unicode's rule (which terminals follow): a "text-default"
// symbol (Emoji_Presentation=No, e.g. ⏸ ⏹ ⚠) is TEXT when bare and only becomes an
// emoji with a trailing U+FE0F; a "default emoji" (✅) stays color. Core Text ignores
// that for BARE text-default symbols and emojifies them. So normalizeGlyphs:
//   • bare text-default symbol → append U+FE0E (force text) to match the terminal;
//   • a symbol the AGENT explicitly made an emoji (…U+FE0F) → leave it (stays color);
//   • default-presentation emoji (✅, no selector) → leave it (stays color).
// U+23FA (record dot ⏺) has no reliable monospace text glyph, so it's SWAPPED to the
// always-text U+25CF ● instead of relying on U+FE0E.
export const DOT_REC = '⏺';
export const DOT_CIRCLE = '●';

const VS15 = '\uFE0E'; // text-presentation variation selector
const VS16 = '\uFE0F'; // emoji-presentation variation selector

// Common Emoji_Presentation=No symbols coding agents emit as text (⏸ ⏹, media
// skip/step ⏭ ⏮ ⏯, timers ⏱ ⏲, ⚠ warning, ℹ info, ▶ ◀ play, ✔ ✖ check/cross,
// ❤). Extend as more surface. (U+23FA record dot is handled by the swap above.)
const TEXT_DEFAULT_CPS = [0x23cf, 0x23ed, 0x23ee, 0x23ef, 0x23f1, 0x23f2, 0x23f8, 0x23f9, 0x2139, 0x25b6, 0x25c0, 0x26a0, 0x2714, 0x2716, 0x2764];
const TEXT_DEFAULT = new Set(TEXT_DEFAULT_CPS.map(c => String.fromCodePoint(c)));
// Whether the text holds any of them at all. The loop below rebuilds the string a
// character at a time, and it ran over the whole capture (2000 lines) on every poll of a
// pane that, nearly always, holds none.
const ANY_TEXT_DEFAULT = new RegExp('[' + TEXT_DEFAULT_CPS.map(c => String.fromCodePoint(c)).join('') + ']');

export function normalizeGlyphs(t: string): string {
  const s = t.indexOf(DOT_REC) === -1 ? t : t.split(DOT_REC).join(DOT_CIRCLE);
  if (!ANY_TEXT_DEFAULT.test(s)) return s;
  let out = '';
  let changed = false;
  for (let i = 0; i < s.length; i++) {
    const ch = s[i];
    out += ch;
    if (TEXT_DEFAULT.has(ch)) {
      const nx = s[i + 1];
      if (nx !== VS16 && nx !== VS15) {
        out += VS15; // bare → force text presentation
        changed = true;
      }
    }
  }
  return changed ? out : s;
}

// cursorSpans rewrites one line's spans to paint a reverse-video block at column x
// (the pane's text cursor), and pads with spaces when x is past the content.
//
// x is a terminal COLUMN, so the walk has to be in cells, not characters. It used to be
// in characters, on the stated assumption that "the cursor is near the input line, ~ASCII,
// so char≈cell". On a Chinese line that is wrong by exactly the number of wide characters
// before the cursor: 「发版后本地也更新一下」 is ten characters and twenty cells, so the
// block landed ten cells to the right of where the Mac had it, which reads as a cursor
// that moved twice as far as it should (2026-09-19, reported from the phone).
//
// charCells is the same wcwidth wrapLine and the grid arithmetic use, so the cursor and
// the text it sits in are now measured by one ruler. A zero-width mark (a variation
// selector, a ZWJ) is never the cursor's cell: it rides with the glyph it modifies.
export function cursorSpans(spans: AnsiLine, x: number, curColor: string, bg: string): AnsiLine {
  const cell = (ch: string): Span => ({text: ch || ' ', color: bg, bg: curColor});
  const out: AnsiLine = [];
  let col = 0;
  let placed = false;
  for (const s of spans) {
    if (placed) {
      out.push(s);
      continue;
    }
    const chars = [...s.text]; // by code point, so a surrogate pair is never split
    let i = 0;
    let head = '';
    for (; i < chars.length; i++) {
      const w = charCells(chars[i]);
      if (w > 0 && col + w > x) break; // the cursor's column falls on this glyph
      head += chars[i];
      col += w;
    }
    if (i === chars.length) {
      out.push(s);
      continue;
    }
    if (head) out.push({...s, text: head});
    out.push({...cell(chars[i]), bold: s.bold});
    col += charCells(chars[i]);
    const tail = chars.slice(i + 1).join('');
    if (tail) out.push({...s, text: tail});
    placed = true;
  }
  if (!placed) {
    if (x > col) out.push({text: ' '.repeat(x - col), color: bg});
    out.push(cell(' '));
  }
  return out;
}

// paneLines is the ONE way a screen turns a pane's raw text into renderable lines.
//
// normalizeGlyphs and parseAnsi were two steps a caller had to remember to do in order,
// and the terminal view remembered while the chat's Live card and the HQ screen did not:
// both rendered U+23FA as a colour emoji beside monospace text, which is precisely the
// thing normalizeGlyphs exists to prevent 「live的窗口里emoji渲染看着又有些问题，之前在
// terminal里应该修过这类问题」 (2026-09-21). The fix was already written; it just was not
// reached from two of the three places that needed it.
//
// A rule that three call sites each have to remember is a rule that drifts, so there is
// one function now and a test that fails on a screen calling parseAnsi directly.
export function paneLines(text: string, opts?: AnsiOpts): AnsiLine[] {
  return parseAnsi(normalizeGlyphs(text), opts);
}

/** Cheap check whether a raw capture has any visible non-whitespace text outside ANSI SGR/OSC sequences. */
export function hasPaneOutput(text: string): boolean {
  if (!text) return false;
  // eslint-disable-next-line no-control-regex
  const stripped = text.replace(/\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g, '').replace(/(?:\x1b\[|\u009b)[0-?]*[ -/]*[@-~]/g, '');
  return /\S/.test(stripped);
}

// Both mobile terminal surfaces retain the same bounded history.
export const MOBILE_SCROLLBACK_LINES = 1000;

// ————— Uniform grid (mobile-native-term-selection Stage 1, iOS) —————
//
// The iOS terminal renders a TRUE uniform grid: every visual row has the same
// explicit height, and logical lines are pre-wrapped into visual rows by CELL
// ARITHMETIC in JS (never by RN Text's own layout). Stage 2's native selection
// layer (UITextInput) then computes row geometry as pure arithmetic:
// row = floor(y / rowHeightFor(fontSize)). These helpers are the SINGLE source
// of those numbers — Stage 2 must consume the same values, never re-derive.

// rowHeightFor is the explicit per-row lineHeight for the terminal grid.
// 1.6× comfortably contains both Menlo (Latin) and the PingFang CJK fallback at
// the same size — no glyph clipping — and makes a CJK row and a Latin row the
// SAME height (Core Text's mixed-font line-height variance was one poison of
// every selection-alignment bug; an explicit lineHeight kills it).
export function rowHeightFor(fontSize: number): number {
  return Math.round(fontSize * 1.6);
}

// cellWidthFor is Menlo's monospace advance at `fontSize` (measured ratio
// ≈ 0.602×; rounded to 2 decimals so the number is stable across JS engines).
export function cellWidthFor(fontSize: number): number {
  return Math.round(fontSize * 0.602 * 100) / 100;
}

// PAD is the terminal's content padding (styles.pad in NativeTerm, each side).
// Named here because THREE consumers must agree on it: NativeTerm's padding
// style, colsFor's usable-width math below, and Stage 2's native selection
// overlay geometry (its padTop/padLeft props). Change it in one place only.
export const PAD = 6;

// colsFor: how many CELLS fit a terminal row at this view width. −2×PAD is the
// terminal's horizontal content padding (styles.pad = PAD each side in
// NativeTerm); the extra −1 is the CONSERVATIVE margin the proposal requires —
// a row must NEVER be wide enough for RN Text to native-wrap it (a CJK glyph's
// true advance can slightly exceed 2× the Menlo cell), because a native wrap
// would break the row = grid-row invariant Stage 2's geometry depends on.
export function colsFor(viewWidth: number, fontSize: number): number {
  return Math.max(4, Math.floor((viewWidth - PAD * 2) / cellWidthFor(fontSize)) - 1);
}

// Symbols tmux draws two cells wide outside the CJK blocks: the emoji that default to emoji
// presentation (✅ ❌ ⭐ ⌛ ⚡ 🀄 🆚 …). Read off tmux 3.7b on 2026-10-04 by printing every
// assigned code point in U+2000–2BFF and U+1F000–1F2FF into a pane and asking for the cursor.
// It is East Asian Width W plus Unicode 16's additions (☰ trigrams, ✌ ✍ …). Those that
// default to text (⚠ ✔ ☀ ❤) stay one cell. tmux draws one of those followed by U+FE0F two
// cells wide; charCells costs one code point at a time and does not, which is the difference
// left. Sorted, non-overlapping [first, last] pairs.
export const WIDE_SYMBOLS: ReadonlyArray<readonly [number, number]> = [
  [0x231a, 0x231b], [0x2329, 0x232a], [0x23e9, 0x23ec], [0x23f0, 0x23f0], [0x23f3, 0x23f3],
  [0x25fd, 0x25fe], [0x2614, 0x2615], [0x261d, 0x261d], [0x2630, 0x2637], [0x2648, 0x2653],
  [0x267f, 0x267f], [0x268a, 0x268f], [0x2693, 0x2693], [0x26a1, 0x26a1], [0x26aa, 0x26ab],
  [0x26bd, 0x26be], [0x26c4, 0x26c5], [0x26ce, 0x26ce], [0x26d4, 0x26d4], [0x26ea, 0x26ea],
  [0x26f2, 0x26f3], [0x26f5, 0x26f5], [0x26f9, 0x26fa], [0x26fd, 0x26fd], [0x2705, 0x2705],
  [0x270a, 0x270d], [0x2728, 0x2728], [0x274c, 0x274c], [0x274e, 0x274e], [0x2753, 0x2755],
  [0x2757, 0x2757], [0x2795, 0x2797], [0x27b0, 0x27b0], [0x27bf, 0x27bf], [0x2b1b, 0x2b1c],
  [0x2b50, 0x2b50], [0x2b55, 0x2b55], [0x1f004, 0x1f004], [0x1f0cf, 0x1f0cf], [0x1f18e, 0x1f18e],
  [0x1f191, 0x1f19a], [0x1f200, 0x1f202], [0x1f210, 0x1f23b], [0x1f240, 0x1f248],
  [0x1f250, 0x1f251], [0x1f260, 0x1f265],
];

// Inside U+1F300–1FAFF, where most emoji are two cells, the ones tmux draws in ONE because
// they default to text presentation (🌡 🕯 🗺 …), from the same measurement, plus the newer
// non-emoji symbols the first pass skipped as unassigned (its database was Unicode 13): Unicode
// 16's U+1F774–1F776, 1F77B–1F77F, 1F7D9, 1F8B2–1F8BB, 1F8C0–1F8C1 and Unicode 17's 1F777–1F77A,
// 1F8D0–1F8D8, 1FA54–1FA57. Re-measured over all of U+1F000–1FAFF and checked against Unicode 17
// data (regenerate-unicode-properties 10.2.2): every assigned code point now matches tmux 3.7b.
// An unassigned one counts as two, like its neighbours, so a future emoji lands right; tmux draws
// those 153 as one cell today, and none of them can appear in real text yet.
export const NARROW_EMOJI: ReadonlyArray<readonly [number, number]> = [
  [0x1f321, 0x1f32c], [0x1f336, 0x1f336], [0x1f37d, 0x1f37d], [0x1f394, 0x1f39f],
  [0x1f3cd, 0x1f3ce], [0x1f3d4, 0x1f3df], [0x1f3f1, 0x1f3f3], [0x1f3f5, 0x1f3f7],
  [0x1f43f, 0x1f43f], [0x1f441, 0x1f441], [0x1f4fd, 0x1f4fe], [0x1f53e, 0x1f54a],
  [0x1f54f, 0x1f54f], [0x1f568, 0x1f573], [0x1f576, 0x1f579], [0x1f57b, 0x1f58f],
  [0x1f591, 0x1f594], [0x1f597, 0x1f5a3], [0x1f5a5, 0x1f5fa], [0x1f650, 0x1f67f],
  [0x1f6c6, 0x1f6cb], [0x1f6cd, 0x1f6cf], [0x1f6d3, 0x1f6d4], [0x1f6e0, 0x1f6ea],
  [0x1f6f0, 0x1f6f3], [0x1f700, 0x1f7d9], [0x1f800, 0x1f80b],
  [0x1f810, 0x1f847], [0x1f850, 0x1f859], [0x1f860, 0x1f887], [0x1f890, 0x1f8ad],
  [0x1f8b0, 0x1f8bb], [0x1f8c0, 0x1f8c1], [0x1f8d0, 0x1f8d8], [0x1f900, 0x1f90b], [0x1f93b, 0x1f93b], [0x1f946, 0x1f946],
  [0x1fa00, 0x1fa57], [0x1fa60, 0x1fa6d],
];

// inRanges is a binary search over sorted, non-overlapping [first, last] pairs.
export function inRanges(cp: number, table: ReadonlyArray<readonly [number, number]>): boolean {
  let lo = 0;
  let hi = table.length - 1;
  while (lo <= hi) {
    const mid = Math.floor((lo + hi) / 2);
    if (cp < table[mid][0]) hi = mid - 1;
    else if (cp > table[mid][1]) lo = mid + 1;
    else return true;
  }
  return false;
}

// charCells is the terminal cell cost of one code point (the wcwidth the grid
// arithmetic uses), matching what tmux draws: 2 for East-Asian wide/fullwidth (CJK unified +
// extensions, Hangul, Kana, fullwidth forms, CJK punctuation) and for the emoji tmux draws
// wide (WIDE_SYMBOLS, and U+1F300–1FAFF minus NARROW_EMOJI); 0 for the variation selectors
// (U+FE0E/U+FE0F) and ZWJ that modify a base glyph without occupying a cell; else 1.
export function charCells(ch: string): number {
  const cp = ch.codePointAt(0) ?? 0;
  if (cp === 0xfe0e || cp === 0xfe0f || cp === 0x200d) return 0;
  if (
    (cp >= 0x1100 && cp <= 0x115f) || // Hangul Jamo
    (cp >= 0x2e80 && cp <= 0x303e) || // CJK radicals, Kangxi, CJK symbols/punctuation (、。「」…)
    (cp >= 0x3041 && cp <= 0x33ff) || // Hiragana, Katakana, CJK compatibility
    (cp >= 0x3400 && cp <= 0x4dbf) || // CJK ext A
    (cp >= 0x4e00 && cp <= 0x9fff) || // CJK unified
    (cp >= 0xa000 && cp <= 0xa4cf) || // Yi
    (cp >= 0xac00 && cp <= 0xd7a3) || // Hangul syllables
    (cp >= 0xf900 && cp <= 0xfaff) || // CJK compatibility ideographs
    (cp >= 0xfe30 && cp <= 0xfe4f) || // CJK compatibility forms
    (cp >= 0xff00 && cp <= 0xff60) || // fullwidth forms
    (cp >= 0xffe0 && cp <= 0xffe6) || // fullwidth signs
    (cp >= 0x1f300 && cp <= 0x1faff && !inRanges(cp, NARROW_EMOJI)) || // emoji blocks
    (cp >= 0x20000 && cp <= 0x3fffd) || // CJK ext B+
    inRanges(cp, WIDE_SYMBOLS)
  ) {
    return 2;
  }
  return 1;
}

// wrapLine hard-wraps ONE parsed logical line into visual rows at cell
// boundaries — exactly how a terminal char-wraps a pane (tmux does the same on
// the Mac; word-wrap would drift from it). Splits MID-SPAN when the boundary
// falls inside one, preserving the span's color/bold/bg/href on both halves.
// Zero-width chars (selectors/ZWJ) ride with their base glyph; a wide char that
// doesn't fit the remaining cells moves whole to the next row. An empty line
// yields ONE empty row (the grid still owns that row's height). Iterates by
// code point, so surrogate pairs never split.
export function wrapLine(spans: AnsiLine, cols: number): AnsiLine[] {
  const rows: AnsiLine[] = [];
  let row: AnsiLine = [];
  let used = 0;
  for (const s of spans) {
    let buf = '';
    for (const ch of s.text) {
      const w = charCells(ch);
      if (used > 0 && used + w > cols) {
        if (buf) {
          row.push({...s, text: buf});
          buf = '';
        }
        rows.push(row);
        row = [];
        used = 0;
      }
      buf += ch;
      used += w;
    }
    if (buf) row.push({...s, text: buf});
  }
  rows.push(row);
  return rows;
}

// flattenGrid builds BOTH sides of the iOS selection sandwich from the same
// wrap pass: the visual-row stack the color layer renders (from the
// CURSOR-SPLICED lines) and the native selection overlay's plain text (from the
// RAW lines — the reverse-video cursor cell pads its line with spaces, and that
// padding must never leak into a Copy). The one invariant Stage 2's native
// geometry depends on: overlay text rows == rendered stack rows, ALWAYS — the
// native layer maps row = y ÷ rowHeight into the overlay text, so a count drift
// desynchronizes every row below it. The splice only APPENDS to its line
// (cursorSpans keeps existing chars), so raw row boundaries match the displayed
// ones; when the appended cells add a wrap row, empty strings pad the overlay
// text so the count still matches (term.test.ts pins this).
//
// `rendered` = logical lines with the cursor spliced into one of them; `lines` =
// the same array WITHOUT the splice (identity-shared for every other line —
// that's how the spliced line is recognized); `cachedRows` = per-line wrapped
// rows from the line cache (or null to wrap here); `cols` = the grid capacity.
export function flattenGrid(
  rendered: AnsiLine[],
  lines: AnsiLine[],
  cachedRows: AnsiLine[][] | null,
  cols: number,
): {rows: Array<{key: string; spans: AnsiLine}>; text: string} {
  const out: Array<{key: string; spans: AnsiLine}> = [];
  const sel: string[] = [];
  // Keys are CONTENT-addressed, not positional, and that is the whole point.
  //
  // The line cache already keeps an unchanged line's spans identity-stable, so a
  // memoized row can bail. With a positional key that only worked for an IN-PLACE
  // repaint: measured, a one-line SCROLL moved every row onto a different key and
  // re-rendered the entire grid (61 of 61 rows for one new line), because key "5" now
  // held what key "6" held before. A busy pane scrolls on almost every poll, so the
  // whole terminal re-rendered every 1.5s and typing in the composer beside it stuttered.
  //
  // Content keys turn that into React's prefix/suffix diff: drop the row that scrolled
  // off, keep the rest untouched, mount the new one.
  //
  // A row is keyed by its LOGICAL line, then its place within that line's wrap. Keying
  // each visual row by its own text was not enough: a wrapped line's tail ("·······",
  // "ok") and blank rows repeat all over a log, and numbering repeats from the top meant a
  // scroll renumbered every repeat below the rows that left. Measured on a 2000-line log
  // scrolling 30 lines a poll: 274 of 1244 rows re-rendered where about 30 were new.
  //
  // A line whose text appears once is keyed by its text. A repeated one (blank lines,
  // mostly) is told apart by the nearest line above it with different text and how many
  // repeats it is past that line, so it keeps its key when rows scroll off the top.
  // Whatever still collides gets an occurrence number, which keeps keys unique. Two
  // identical rows swapping places render identically either way.
  const texts = rendered.map((spans, i) => (spans !== lines[i] ? spans : lines[i] || []).map(s => s.text).join(''));
  const count = new Map<string, number>();
  for (const t of texts) count.set(t, (count.get(t) ?? 0) + 1);
  const nth = new Map<string, number>();
  let anchor = '';
  let run = 0;
  rendered.forEach((spans, i) => {
    const raw = cachedRows?.[i] ?? wrapLine(lines[i] || [], cols);
    const spliced = spans !== lines[i];
    const wrapped = spliced ? wrapLine(spans, cols) : raw;
    // The cursor-spliced line keys off what is RENDERED (texts[i] reads the spliced
    // spans): a moved cursor really is a different row, and it should re-render.
    const t = texts[i];
    if (i > 0 && t === texts[i - 1]) run++;
    else {
      if (i > 0) anchor = texts[i - 1];
      run = 0;
    }
    // Tag unique vs repeated keys separately so a line containing NUL bytes
    // cannot collide with the separator-encoded bucket of a repeated line.
    const id = count.get(t) === 1 ? 'u\u0000' + t : 'r\u0000' + t + '\u0000' + anchor + '\u0000' + run;
    const n = (nth.get(id) ?? 0) + 1;
    nth.set(id, n);
    for (let j = 0; j < wrapped.length; j++) {
      // Sanitize embedded newlines inside a visual row so overlay text always
      // has one line per rendered visual row (no selection row-count drift).
      sel.push(j < raw.length ? raw[j].map(s => s.text).join('').replace(/\n/g, ' ') : '');
      out.push({key: id + '\u0000' + n + '\u0000' + j, spans: wrapped[j]});
    }
  });
  return {rows: out, text: sel.join('\n')};
}

// ————— Trailing-blank trim (short buffers must not render as a black screen) —————
//
// capture-pane KEEPS the pane grid's trailing blank rows (internal/tmux
// CapturePaneColor preserves them so the bottom-anchored cursor row-count math
// holds). Rendering that blank tail verbatim pinned a mostly-empty tall pane's
// few content lines ABOVE the viewport — the terminal ScrollView follows the
// bottom, so a fresh 200×50 pane with 5 content lines (or any pane right after
// `clear`) showed as an ALL-BLACK screen. The RENDER therefore trims the blank
// tail; the cursor mapping still runs on the UNTRIMMED array (`up` counts from
// the capture's bottom row) and the trim never cuts the row the cursor sits on
// (a cursor can rest BELOW the last content line, or on the top row after
// `clear` when everything under it is blank).

export interface BottomCursor {
  x: number;
  up: number; // rows above the capture's bottom grid row (pane_height−1−cursor_y)
  visible: boolean;
}

// isBlankLine: this parsed line renders nothing visible — only whitespace text
// and no background fill (a bg-painted run of spaces IS visible, e.g. a TUI
// statusline, so it counts as content and is never trimmed).
export function isBlankLine(spans: AnsiLine): boolean {
  return spans.every(s => !s.bg && s.text.trim() === '');
}

// renderView: how many leading logical lines to render (`keep`) and which of
// them carries the cursor (`cursorRow`, −1 when hidden). The cursor mapping is
// the pre-existing bottom-anchored one — skip the capture's trailing-newline
// blank, then count `up` LOGICAL lines up from the bottom grid row — computed
// BEFORE the trim so it can protect the cursor's row. keep ≥ 1: an all-blank
// capture still renders one (empty) row.
export function renderView(lines: AnsiLine[], cursor?: BottomCursor): {keep: number; cursorRow: number} {
  let last = lines.length - 1;
  if (last > 0 && lines[last].length === 0) last--; // the trailing-newline blank
  const hasCursor = !!cursor && cursor.visible !== false;
  const cursorRow = hasCursor ? Math.max(0, Math.min(last, last - (cursor!.up | 0))) : -1;
  let content = last + 1;
  while (content > 1 && isBlankLine(lines[content - 1] || [])) content--;
  return {keep: Math.max(content, cursorRow + 1), cursorRow};
}

// A bare http(s) URL in terminal output. Stops at whitespace and the bracket/quote
// characters that normally delimit a URL. Hyphens/dots/slashes/query chars stay IN.
const URL_RE = /https?:\/\/[^\s<>"'`|\\^{}]+/gi;

// Trailing sentence punctuation that a URL at the end of a sentence must not swallow.
const URL_TRAIL_RE = /[.,;:!?)\]}>"'»]+$/;
const HAS_URL_RE = /https?:\/\//i;

// Reject scheme-only or authority-less matches (such as "https://" left behind
// after trimming trailing punctuation from "https://.") so they stay plain text.
function isUsableBareUrl(url: string): boolean {
  const idx = url.indexOf('://');
  if (idx < 0) return false;
  const rest = url.slice(idx + 3);
  if (!rest) return false;
  const hostEnd = rest.search(/[/?#]/);
  const authority = hostEnd >= 0 ? rest.slice(0, hostEnd) : rest;
  return authority.length > 0 && /[\p{L}\p{N}]/u.test(authority);
}

// linkify splits a string into text segments, tagging bare http(s) URLs with a `url`
// so the terminal renderer can make them tappable — the same open-in-browser behavior
// an OSC 8 hyperlink already gets, but for URLs an agent merely PRINTED as plain text.
// Trailing sentence punctuation / a wrapping close-bracket is kept OUT of the link (a
// URL ending a sentence shouldn't swallow the period). Returns one plain segment when
// there's no URL, so callers can fast-path the common line.
export function linkify(text: string): Array<{text: string; url?: string}> {
  const out: Array<{text: string; url?: string}> = [];
  let last = 0;
  for (const m of text.matchAll(URL_RE)) {
    const start = m.index ?? 0;
    let url = m[0];
    const trail = url.match(URL_TRAIL_RE)?.[0] ?? '';
    if (trail) url = url.slice(0, url.length - trail.length);
    if (!isUsableBareUrl(url)) continue;
    if (start > last) out.push({text: text.slice(last, start)});
    out.push({text: url, url});
    if (trail) out.push({text: trail});
    last = start + m[0].length;
  }
  if (out.length === 0) return [{text}];
  if (last < text.length) out.push({text: text.slice(last)});
  return out;
}

// annotateUrls tags a LOGICAL line's bare http(s) URLs onto the spans themselves,
// splitting a span where a URL starts or ends. It is the same detection `linkify` does,
// moved to the only place that can see a whole URL.
//
// WHY IT CANNOT STAY AT RENDER TIME. The renderer receives VISUAL ROWS, not logical
// lines: `wrapLine` hard-wraps a long line at the grid's column boundary before anything
// draws. So a URL longer than the remaining columns arrives already cut in two, and a
// per-row (or, in the color layer, per-SPAN) linkify sees only `https://ccy` and
// `.pub/projects/…` — the first half becomes a link to a host that does not exist and the
// second half becomes plain text. Reported on a real phone, 2026-08-10. Running the
// detection HERE, before the wrap, means `wrapLine`'s `{...s}` copies the `url` onto both
// halves: every piece of a wrapped URL opens the whole URL. It fixes the SGR-split case
// for free — a URL recoloured halfway through was equally invisible to a per-span scan.
//
// Identity is preserved for any line without a URL (the overwhelming majority): the same
// array comes back, so the per-line parse cache and the per-row `React.memo` still bail.
// An agent-declared OSC 8 `href` always wins — it is what the agent asked for.
export function annotateUrls(spans: AnsiLine): AnsiLine {
  if (spans.length === 0) return spans;
  const text = spans.map(s => s.text).join('');
  if (!HAS_URL_RE.test(text)) return spans;

  const marks: Array<{start: number; end: number; url: string}> = [];
  for (const m of text.matchAll(URL_RE)) {
    const start = m.index ?? 0;
    let url = m[0];
    const trail = url.match(URL_TRAIL_RE)?.[0] ?? '';
    if (trail) url = url.slice(0, url.length - trail.length);
    if (isUsableBareUrl(url)) marks.push({start, end: start + url.length, url});
  }
  if (marks.length === 0) return spans;

  const out: AnsiLine = [];
  let pos = 0;
  for (const s of spans) {
    const from = pos;
    const to = pos + s.text.length; // UTF-16 units throughout, like String.matchAll
    pos = to;
    if (s.href) {
      out.push(s);
      continue;
    }
    const cuts = new Set<number>([from, to]);
    for (const mk of marks) {
      if (mk.end <= from || mk.start >= to) continue;
      cuts.add(Math.max(mk.start, from));
      cuts.add(Math.min(mk.end, to));
    }
    const bounds = [...cuts].sort((a, b) => a - b);
    if (bounds.length === 2) {
      // No boundary falls INSIDE this span — but it may still lie wholly within a URL
      // (the SGR-recoloured middle of one, or a middle row of a wrapped one). Tag it
      // whole, or hand back the original span so its identity survives.
      const whole = marks.find(mk => mk.start <= from && mk.end >= to);
      out.push(whole ? {...s, url: whole.url} : s);
      continue;
    }
    for (let i = 0; i + 1 < bounds.length; i++) {
      const a = bounds[i];
      const b = bounds[i + 1];
      if (a === b) continue;
      const hit = marks.find(mk => mk.start <= a && mk.end >= b);
      out.push(hit ? {...s, text: s.text.slice(a - from, b - from), url: hit.url} : {...s, text: s.text.slice(a - from, b - from)});
    }
  }
  return out;
}

// tapTarget is the ONE place that decides what a span opens: the agent's own OSC 8
// hyperlink when it declared a web one, else a URL annotateUrls detected in the text.
// Both layers ask this, so they can never disagree about which spans are tappable. A span
// that declared a NON-web link (a Mac file:// path) opens nothing, whatever its text says:
// the agent said what it links to, and that is not something the phone can open.
export function tapTarget(s: {href?: string; url?: string}): string | undefined {
  if (s.href) return /^https?:\/\//i.test(s.href) ? s.href : undefined;
  return s.url;
}

// linkSegsForLines flattens rendered lines into the tap-segments the TRANSPARENT
// selection overlay needs. That overlay sits ON TOP and is the ONLY layer that receives
// touches, so it must carry EVERY link the color layer draws: an OSC 8 hyperlink
// (span.href — e.g. an anchor-text link like a Wikipedia title; tmux 3.7b's
// `capture-pane -e` preserves OSC 8) AND a bare URL the agent printed as text. The
// earlier overlay only linkified bare URLs, so anchor-text OSC 8 links were swallowed
// (bare URLs tapped through, hyperlinks didn't). Non-href runs are linkified per LINE
// (joined) so a bare URL split across SGR spans is still caught. The concatenated
// segment text equals the joined plain text (linkify drops nothing, lines join on '\n'),
// so the overlay stays aligned with the color layer; kept flat so the iOS selection
// highlight still paints.
export function linkSegsForLines(lines: AnsiLine[]): Array<{text: string; url?: string}> {
  const out: Array<{text: string; url?: string}> = [];
  lines.forEach((spans, i) => {
    let run = '';
    const flush = () => {
      if (run) {
        for (const seg of linkify(run)) out.push(seg);
        run = '';
      }
    };
    for (const s of spans) {
      const href = tapTarget(s);
      if (href) {
        flush();
        out.push({text: s.text, url: href});
      } else if (s.href) {
        // A non-web OSC 8 link stays text: its label is not scanned for a bare URL. It
        // used to be, so a file:// link whose label read like a web address became one
        // (%12, 2026-10-06).
        flush();
        out.push({text: s.text});
      } else {
        run += s.text;
      }
    }
    flush();
    if (i < lines.length - 1) out.push({text: '\n'});
  });
  return out;
}
