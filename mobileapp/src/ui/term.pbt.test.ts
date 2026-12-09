import fc from 'fast-check';
import {AnsiLine} from './ansi';
import {annotateUrls, charCells, cursorSpans, DOT_REC, flattenGrid, linkify, normalizeGlyphs, wrapLine} from './term';

const NUM_RUNS = Math.max(10, Number(process.env.FAST_CHECK_NUM_RUNS) || 100);
const SEED = process.env.FAST_CHECK_SEED ? Number(process.env.FAST_CHECK_SEED) : undefined;
const fcOpts = SEED !== undefined ? {numRuns: NUM_RUNS, seed: SEED} : {numRuns: NUM_RUNS};

const GLYPH_POOL = [
  'a',
  'b',
  'Z',
  '0',
  ' ',
  '-',
  '/',
  '中',
  '文',
  '测',
  '试',
  '。',
  '「',
  '😀',
  '🚀',
  '👍',
  '\u{1F7E0}',
  '✅',
  '❌',
  '⚠',
  '⏸',
  '⏹',
  '🌡',
  DOT_REC,
  '\uFE0E',
  '\uFE0F',
  '\u200D',
];

const glyphTextArb = fc.array(fc.constantFrom(...GLYPH_POOL), {minLength: 0, maxLength: 32}).map(cs => cs.join(''));

const spanArb = fc.record({
  text: glyphTextArb,
  color: fc.constantFrom('#fff', '#0f0', '#5af'),
  bold: fc.option(fc.boolean(), {nil: undefined}),
});

function rowCells(row: AnsiLine): number {
  let total = 0;
  for (const s of row) {
    for (const ch of s.text) total += charCells(ch);
  }
  return total;
}

function hasSplitSurrogate(s: string): boolean {
  for (let i = 0; i < s.length; i++) {
    const code = s.charCodeAt(i);
    if (code >= 0xd800 && code <= 0xdbff) {
      const next = i + 1 < s.length ? s.charCodeAt(i + 1) : 0;
      if (next < 0xdc00 || next > 0xdfff) return true;
      i++;
    } else if (code >= 0xdc00 && code <= 0xdfff) {
      return true;
    }
  }
  return false;
}

test('PBT-023 wrapLine, flattenGrid, normalizeGlyphs, and linkify preserve terminal geometry and URL safety', () => {
  // Property (a): wrapLine for cols >= 2 never splits surrogate pairs, keeps every visual
  // row within cols cells, and concatenates back to the exact original text.
  fc.assert(
    fc.property(
      fc.array(spanArb, {minLength: 0, maxLength: 8}),
      fc.integer({min: 2, max: 40}),
      (spans, cols) => {
        const rows = wrapLine(spans, cols);
        expect(rows.length).toBeGreaterThanOrEqual(1);
        for (const row of rows) {
          expect(rowCells(row)).toBeLessThanOrEqual(cols);
          for (const span of row) {
            expect(hasSplitSurrogate(span.text)).toBe(false);
          }
        }
        const expected = spans.map(s => s.text).join('');
        const actual = rows.map(r => r.map(s => s.text).join('')).join('');
        expect(actual).toBe(expected);
      },
    ),
    fcOpts,
  );

  // Property (b): flattenGrid always maintains overlay row count === rendered row count
  // and globally unique row keys even with repeated lines, NUL bytes, embedded newlines,
  // and cursor splicing.
  const gridTextArb = fc
    .array(fc.constantFrom(...GLYPH_POOL, '\u0000', '\n', ''), {minLength: 0, maxLength: 16})
    .map(cs => cs.join(''));
  const gridLineArb: fc.Arbitrary<AnsiLine> = fc.array(
    fc.record({text: gridTextArb, color: fc.constant('#fff')}),
    {minLength: 0, maxLength: 3},
  );

  fc.assert(
    fc.property(
      fc.array(gridLineArb, {minLength: 1, maxLength: 12}),
      fc.integer({min: 2, max: 24}),
      fc.boolean(),
      fc.integer({min: 0, max: 30}),
      (lines, cols, withCursor, cursorX) => {
        const rendered = lines.slice();
        if (withCursor) {
          const targetIdx = cursorX % lines.length;
          rendered[targetIdx] = cursorSpans(lines[targetIdx], cursorX, '#bbc1ff', '#17171a');
        }
        const grid = flattenGrid(rendered, lines, null, cols);
        expect(grid.text.split('\n')).toHaveLength(grid.rows.length);
        const keys = grid.rows.map(r => r.key);
        expect(new Set(keys).size).toBe(keys.length);
      },
    ),
    fcOpts,
  );

  // Property (c): normalizeGlyphs is idempotent, and linkify / annotateUrls never emit
  // bare scheme-only URLs (such as https:// or http://) after punctuation stripping.
  fc.assert(
    fc.property(glyphTextArb, s => {
      const once = normalizeGlyphs(s);
      expect(normalizeGlyphs(once)).toBe(once);
    }),
    fcOpts,
  );

  const urlChunkArb = fc.constantFrom(
    'https://',
    'http://',
    'https://.',
    'http://.',
    'https://...',
    'https://)',
    'http://!?]',
    'https:///',
    'http://?a=1',
    'https://---',
    'https://example.com/path.',
    'http://localhost:3000/ok)',
    '(https://ccy.dev/docs)',
    ' plain ',
    ' ',
    '中文',
  );

  fc.assert(
    fc.property(
      fc.array(urlChunkArb, {minLength: 1, maxLength: 10}).map(xs => xs.join('')),
      text => {
        const segs = linkify(text);
        expect(segs.map(seg => seg.text).join('')).toBe(text);
        for (const seg of segs) {
          if (seg.url !== undefined) {
            expect(/^https?:\/\/$/i.test(seg.url)).toBe(false);
            const rest = seg.url.slice(seg.url.indexOf('://') + 3);
            const cut = rest.search(/[/?#]/);
            const authority = cut >= 0 ? rest.slice(0, cut) : rest;
            expect(authority.length).toBeGreaterThan(0);
            expect(/[\p{L}\p{N}]/u.test(authority)).toBe(true);
          }
        }
        const annotated = annotateUrls([{text, color: '#fff'}]);
        expect(annotated.map(s => s.text).join('')).toBe(text);
        for (const span of annotated) {
          if (span.url !== undefined) {
            expect(/^https?:\/\/$/i.test(span.url)).toBe(false);
          }
        }
      },
    ),
    fcOpts,
  );
});
