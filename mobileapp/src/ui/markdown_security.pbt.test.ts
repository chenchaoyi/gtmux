import fc from 'fast-check';
import {documentReference} from '../documents/references';
import {Block, Inline, parseBlocks, parseInline, stripComments} from './markdown';

const NUM_RUNS = Math.max(10, Number(process.env.FAST_CHECK_NUM_RUNS) || 100);
const SEED = process.env.FAST_CHECK_SEED ? Number(process.env.FAST_CHECK_SEED) : undefined;
const fcOpts = SEED !== undefined ? {numRuns: NUM_RUNS, seed: SEED} : {numRuns: NUM_RUNS};

const CLICKABLE_EXTERNAL = /^(https?:\/\/|mailto:)/i;

function collectLinksFromSpans(spans: Inline[], out: Array<{s: string; href: string}>): void {
  for (const span of spans) {
    if (span.t === 'link') {
      out.push({s: span.s, href: span.href});
      // Mirror MarkdownView's nested inline parsing inside link labels (autolinks disabled).
      collectLinksFromSpans(parseInline(span.s, {allowAutolinks: false}), out);
    } else if (span.t === 'b' || span.t === 'i' || span.t === 'del') {
      collectLinksFromSpans(parseInline(span.s), out);
    }
  }
}

function collectLinks(blocks: Block[]): Array<{s: string; href: string}> {
  const out: Array<{s: string; href: string}> = [];
  for (const b of blocks) {
    switch (b.t) {
      case 'h':
      case 'p':
      case 'quote':
        collectLinksFromSpans(b.spans, out);
        break;
      case 'ul':
      case 'ol':
        for (const item of b.items) collectLinksFromSpans(item, out);
        break;
      case 'table':
        for (const cell of b.header) collectLinksFromSpans(cell, out);
        for (const row of b.rows) {
          for (const cell of row) collectLinksFromSpans(cell, out);
        }
        break;
      case 'code':
      case 'hr':
        break;
    }
  }
  return out;
}

const JS_SCHEME = ['java', 'script:'].join('');
const JS_SCHEME_MIXED = ['Java', 'Script:'].join('');

const adversarialTokenArb = fc.constantFrom(
  '```',
  '~~~',
  '<!--',
  '-->',
  '[label](',
  ')',
  '<',
  '>',
  '**',
  '*',
  '~~',
  '`',
  '``',
  '|',
  '---',
  '# ',
  '> ',
  '- ',
  '1. ',
  '\n',
  '\r\n',
  '&#102;ile:///etc/passwd',
  `${JS_SCHEME}alert(1)`,
  'data:text/html,<script>',
  'vbscript:msgbox(1)',
  '<br/>',
  '&amp;',
  '\\',
  '\u0000',
  '中文',
  '😀',
);

const labelArb = fc
  .array(fc.constantFrom(...'abcdefghijklmnopqrstuvwxyz0123456789 _-'.split('')), {minLength: 1, maxLength: 16})
  .map(cs => cs.join(''));

const tailArb = fc
  .array(fc.constantFrom(...'abcdefghijklmnopqrstuvwxyz0123456789/_.-'.split('')), {minLength: 1, maxLength: 24})
  .map(cs => cs.join(''));

test('PBT-023 parseBlocks and parseInline reject unsafe or entity-smuggled links and preserve fenced HTML comments', () => {
  // Property (a): parser never throws on arbitrary or syntax-dense adversarial strings.
  fc.assert(
    fc.property(
      fc.oneof(
        fc.string({maxLength: 200}),
        fc.array(adversarialTokenArb, {maxLength: 40}).map(xs => xs.join('')),
      ),
      src => {
        const stripped = stripComments(src);
        expect(typeof stripped).toBe('string');
        const blocks = parseBlocks(src);
        expect(Array.isArray(blocks)).toBe(true);
        const spans = parseInline(src);
        expect(Array.isArray(spans)).toBe(true);
      },
    ),
    fcOpts,
  );

  // Property (b): javascript:, data:, vbscript:, and HTML-entity-smuggled file:/path schemes
  // never produce clickable external or document links.
  const unsafePrefixArb = fc.constantFrom(
    JS_SCHEME,
    JS_SCHEME_MIXED,
    '&#106;avascript:',
    'j&#97;vascript:',
    '&#x09;javascript:',
    'data:text/html,',
    'DATA:text/plain,',
    '&#100;ata:text/html,',
    'vbscript:',
    '&#118;bscript:',
    '&#102;ile:///',
    '&#x66;ile:///',
    'f&#105;le:///',
    'file&#58;///',
    'file:&#47;&#47;/',
    '&#70;ILE:///',
    '&#47;',
    '&#x2f;',
    '&#46;/',
    '&#126;/',
    '&#103;tmux-file:',
  );

  fc.assert(
    fc.property(labelArb, unsafePrefixArb, tailArb, fc.boolean(), (label, prefix, tail, angleBracket) => {
      const rawDest = `${prefix}${tail}`;
      const md = angleBracket ? `[${label}](<${rawDest}>)` : `[${label}](${rawDest})`;
      const links = collectLinks(parseBlocks(md));
      for (const link of links) {
        expect(documentReference(link.href)).toBeNull();
        expect(CLICKABLE_EXTERNAL.test(link.href)).toBe(false);
      }
      // Also verify angle-bracket autolink form never activates unsafe schemes.
      const autoLinks = collectLinks(parseBlocks(`<${rawDest}>`));
      for (const link of autoLinks) {
        expect(documentReference(link.href)).toBeNull();
        expect(CLICKABLE_EXTERNAL.test(link.href)).toBe(false);
      }
    }),
    fcOpts,
  );

  // Positive control: ordinary literal file:/// and / document refs still resolve identically.
  fc.assert(
    fc.property(labelArb, tailArb, (label, tail) => {
      const cleanTail = tail.replace(/^\/+/, '') || 'report.md';
      const fileMd = `[${label}](file:///tmp/${cleanTail})`;
      const pathMd = `[${label}](/tmp/${cleanTail})`;
      const fileLinks = collectLinks(parseBlocks(fileMd));
      const pathLinks = collectLinks(parseBlocks(pathMd));
      expect(fileLinks).toHaveLength(1);
      expect(documentReference(fileLinks[0].href)?.path).toBe(`/tmp/${cleanTail}`);
      expect(pathLinks).toHaveLength(1);
      expect(documentReference(pathLinks[0].href)?.path).toBe(`/tmp/${cleanTail}`);
    }),
    fcOpts,
  );

  // Property (c): HTML comments inside fenced code blocks (``` and ~~~) survive untouched
  // while comments outside fenced blocks are stripped.
  const commentTextArb = fc
    .array(fc.constantFrom(...'abcdefghijklmnopqrstuvwxyz0123456789 _-:/=<>'.split('')), {minLength: 1, maxLength: 30})
    .map(cs => cs.join('').replace(/--/g, '-'));
  const fenceArb = fc.constantFrom('```', '````', '~~~', '~~~~');
  const langArb = fc.constantFrom('', 'html', 'xml', 'md', 'ts');

  fc.assert(
    fc.property(
      fenceArb,
      langArb,
      commentTextArb,
      commentTextArb,
      commentTextArb,
      fc.boolean(),
      (fence, lang, beforeComment, insideComment, afterComment, multiline) => {
        const inner = multiline
          ? `<!--\n${insideComment}\n-->\n<div>ok</div>`
          : `<!-- ${insideComment} -->\n<div>ok</div>`;
        const doc = `<!-- ${beforeComment} -->\n${fence}${lang}\n${inner}\n${fence}\n<!-- ${afterComment} -->`;
        const blocks = parseBlocks(doc);
        const codeBlocks = blocks.filter(b => b.t === 'code');
        expect(codeBlocks).toHaveLength(1);
        expect(codeBlocks[0]).toEqual({t: 'code', lang, text: inner});
        expect(stripComments(doc)).toContain(inner);
      },
    ),
    fcOpts,
  );
});
