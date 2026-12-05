import {parseInline, parseBlocks} from './markdown';

describe('parseInline', () => {
  it('parses bold, italic, code, links and plain text', () => {
    expect(parseInline('plain')).toEqual([{t: 'text', s: 'plain'}]);
    expect(parseInline('a **b** c')).toEqual([
      {t: 'text', s: 'a '},
      {t: 'b', s: 'b'},
      {t: 'text', s: ' c'},
    ]);
    expect(parseInline('use `npm i`')).toEqual([
      {t: 'text', s: 'use '},
      {t: 'code', s: 'npm i'},
    ]);
    expect(parseInline('see [docs](https://x.io)')).toEqual([
      {t: 'text', s: 'see '},
      {t: 'link', s: 'docs', href: 'https://x.io'},
    ]);
    expect(parseInline('*em*')).toEqual([{t: 'i', s: 'em'}]);
  });

  it('bold wins over italic at the same spot', () => {
    expect(parseInline('**x**')).toEqual([{t: 'b', s: 'x'}]);
  });

  // CommonMark code spans: a run of N backticks closes only on a run of exactly N. The
  // knowledge entry the user marked up wrote ``step 1) run `echo X` ``, and pairing single
  // backticks set the rest of its paragraph in monospace.
  describe('code spans', () => {
    // Only a space at BOTH ends is padding; this one ends in a space only, so it stays.
    it('a double-backtick span holds a single backtick', () => {
      expect(parseInline('like ``step 1) run `echo X` ``: ran')).toEqual([
        {t: 'text', s: 'like '},
        {t: 'code', s: 'step 1) run `echo X` '},
        {t: 'text', s: ': ran'},
      ]);
    });

    it('the rest of that paragraph stays prose, each later span on its own', () => {
      const line = 'a body like ``run `echo X` ``: the echo ran. It claimed `"$(…)"` was safe; it had no `)` or `\'` in it.';
      expect(parseInline(line).filter(n => n.t === 'code').map(n => n.s)).toEqual(['run `echo X` ', '"$(…)"', ')', "'"]);
      expect(parseInline(line).filter(n => n.t === 'text').map(n => n.s).join('|')).toContain(': the echo ran. It claimed ');
    });

    it('a backtick with no partner is plain text, and later spans still parse', () => {
      expect(parseInline('a ` b')).toEqual([{t: 'text', s: 'a ` b'}]);
      expect(parseInline('a `` b `c` d')).toEqual([
        {t: 'text', s: 'a `` b '},
        {t: 'code', s: 'c'},
        {t: 'text', s: ' d'},
      ]);
    });

    it('a span of only spaces keeps them; a space at both ends is padding', () => {
      expect(parseInline('` `')).toEqual([{t: 'code', s: ' '}]);
      expect(parseInline('`` `a` ``')).toEqual([{t: 'code', s: '`a`'}]);
    });
  });

  it('does NOT italicize snake_case identifiers (no underscore emphasis)', () => {
    expect(parseInline('call my_func_name now')).toEqual([{t: 'text', s: 'call my_func_name now'}]);
  });
});

describe('parseBlocks', () => {
  it('parses headings, paragraphs, lists, code fences and hr', () => {
    const src = '# Title\n\nintro line\n\n- one\n- two\n\n```js\ncode();\n```\n\n---\n> quote';
    const b = parseBlocks(src);
    expect(b[0]).toEqual({t: 'h', level: 1, spans: [{t: 'text', s: 'Title'}]});
    expect(b[1]).toEqual({t: 'p', spans: [{t: 'text', s: 'intro line'}]});
    expect(b[2]).toEqual({
      t: 'ul',
      items: [[{t: 'text', s: 'one'}], [{t: 'text', s: 'two'}]],
    });
    expect(b[3]).toEqual({t: 'code', lang: 'js', text: 'code();'});
    expect(b[4]).toEqual({t: 'hr'});
    expect(b[5]).toEqual({t: 'quote', spans: [{t: 'text', s: 'quote'}]});
  });

  it('keeps fenced code verbatim (no inline parsing inside)', () => {
    const b = parseBlocks('```\na = **not bold**\n```');
    expect(b[0]).toEqual({t: 'code', lang: '', text: 'a = **not bold**'});
  });

  it('parses ordered lists', () => {
    const b = parseBlocks('1. first\n2. second');
    expect(b[0]).toEqual({t: 'ol', start: 1, items: [[{t: 'text', s: 'first'}], [{t: 'text', s: 'second'}]]});
  });

  // The bug behind "every item renders as 1." (reported 2026-08-09 against a chat message
  // whose terminal original read 1, 2, 3, 4, 5): an item's wrapped prose ENDED the list, so
  // each numbered line became its own single-item block and the renderer's `i + 1` restarted
  // at 1 every time. A list item owns its continuation lines.
  it('a list item absorbs its continuation lines instead of ending the list', () => {
    const b = parseBlocks('1. first item\n   wrapped prose under it\n2. second item\n3. third');
    expect(b).toHaveLength(1);
    expect(b[0]).toEqual({
      t: 'ol',
      start: 1,
      items: [
        [{t: 'text', s: 'first item wrapped prose under it'}],
        [{t: 'text', s: 'second item'}],
        [{t: 'text', s: 'third'}],
      ],
    });
  });

  it('bulleted items absorb continuations too', () => {
    const b = parseBlocks('- first\n  more of first\n- second');
    expect(b).toHaveLength(1);
    expect(b[0]).toEqual({
      t: 'ul',
      items: [[{t: 'text', s: 'first more of first'}], [{t: 'text', s: 'second'}]],
    });
  });

  // A list that genuinely starts at 3 renders 3, 4, 5 — the renderer counts from `start`.
  it('keeps the first item\'s number as the start', () => {
    const b = parseBlocks('3. third\n4. fourth');
    expect(b[0]).toEqual({t: 'ol', start: 3, items: [[{t: 'text', s: 'third'}], [{t: 'text', s: 'fourth'}]]});
  });

  // Continuation must not swallow the NEXT block — a blank line, a heading, a fence or a
  // table after an item all still end the list.
  it('a block starter after an item ends the list', () => {
    expect(parseBlocks('1. only\n\na separate paragraph').map(x => x.t)).toEqual(['ol', 'p']);
    expect(parseBlocks('1. only\n## a heading').map(x => x.t)).toEqual(['ol', 'h']);
    expect(parseBlocks('1. only\n```\ncode\n```').map(x => x.t)).toEqual(['ol', 'code']);
    expect(parseBlocks('- a\n1. b').map(x => x.t)).toEqual(['ul', 'ol']);
  });

  it('parses a GitHub pipe table with alignment and inline cells', () => {
    const src = '| Name | Qty |\n|:-----|----:|\n| `a`  | 1   |\n| b    | 22  |';
    const b = parseBlocks(src);
    expect(b[0]).toEqual({
      t: 'table',
      align: ['left', 'right'],
      header: [[{t: 'text', s: 'Name'}], [{t: 'text', s: 'Qty'}]],
      rows: [
        [[{t: 'code', s: 'a'}], [{t: 'text', s: '1'}]],
        [[{t: 'text', s: 'b'}], [{t: 'text', s: '22'}]],
      ],
    });
  });

  it('center alignment via :-:', () => {
    const b = parseBlocks('| a | b |\n| :-: | --- |\n| 1 | 2 |');
    expect((b[0] as any).align).toEqual(['center', 'left']);
  });

  it('does NOT treat a bare --- as a table (stays an hr)', () => {
    const b = parseBlocks('text\n\n---');
    expect(b[1]).toEqual({t: 'hr'});
  });

  it('a paragraph immediately followed by a table does not swallow it', () => {
    const b = parseBlocks('intro\n| a | b |\n|---|---|\n| 1 | 2 |');
    expect(b[0]).toEqual({t: 'p', spans: [{t: 'text', s: 'intro'}]});
    expect((b[1] as any).t).toBe('table');
  });
});

// HQ writes for a reader, and `<br>` is the one bit of HTML that survives wherever else
// its board might be read. The parser had no node for it, so the tag arrived as literal
// text AND the break it asked for was lost — a passage meant as short lines rendered as
// one wall, which is exactly what the board looked like on the phone.
describe('inline markup the board actually uses', () => {
  it('turns <br> into a break, and never shows the tag', () => {
    const spans = parseInline('done<br>next');
    expect(spans.map(s => s.t)).toEqual(['text', 'br', 'text']);
    expect(spans.map(s => s.s).join('')).not.toContain('br');
  });

  it('accepts the self-closing spellings too', () => {
    for (const tag of ['<br/>', '<br />', '<BR>']) {
      expect(parseInline('a' + tag + 'b').map(s => s.t)).toEqual(['text', 'br', 'text']);
    }
  });

  it('strikes out ~~text~~ instead of printing the tildes', () => {
    const spans = parseInline('~~handled~~ now');
    expect(spans[0]).toEqual({t: 'del', s: 'handled'});
    expect(spans.map(s => s.s).join('')).not.toContain('~');
  });

  it('leaves a lone tilde alone', () => {
    expect(parseInline('~/config').map(s => s.t)).toEqual(['text']);
  });
});

describe('CUA-001 autolinks and bare HTTP(S) URLs', () => {
  it('parses CommonMark angle-bracket HTTP(S) and mailto autolinks while stripping < > and keeping raw queries', () => {
    expect(
      parseInline('直接打开安装：<https://builds.ccy.dev/install/ba9e2b4fae23e01d4184c814bbef4550247d4b1813f3cd49874a7c9c438e7518>'),
    ).toEqual([
      {t: 'text', s: '直接打开安装：'},
      {
        t: 'link',
        s: 'https://builds.ccy.dev/install/ba9e2b4fae23e01d4184c814bbef4550247d4b1813f3cd49874a7c9c438e7518',
        href: 'https://builds.ccy.dev/install/ba9e2b4fae23e01d4184c814bbef4550247d4b1813f3cd49874a7c9c438e7518',
      },
    ]);
    expect(parseInline('query <https://example.test/view?q=qa&copy=1> and <mailto:ops@example.test?subject=hi>')).toEqual([
      {t: 'text', s: 'query '},
      {t: 'link', s: 'https://example.test/view?q=qa&copy=1', href: 'https://example.test/view?q=qa&copy=1'},
      {t: 'text', s: ' and '},
      {t: 'link', s: 'mailto:ops@example.test?subject=hi', href: 'mailto:ops@example.test?subject=hi'},
    ]);
  });

  it('parses bare HTTP(S) URLs in Chinese/English prose while trimming trailing punctuation and keeping balanced brackets', () => {
    expect(parseInline('打开https://builds.ccy.dev/install/abc，或见（https://en.wikipedia.org/wiki/Tmux_(software)）。')).toEqual([
      {t: 'text', s: '打开'},
      {t: 'link', s: 'https://builds.ccy.dev/install/abc', href: 'https://builds.ccy.dev/install/abc'},
      {t: 'text', s: '，或见（'},
      {
        t: 'link',
        s: 'https://en.wikipedia.org/wiki/Tmux_(software)',
        href: 'https://en.wikipedia.org/wiki/Tmux_(software)',
      },
      {t: 'text', s: '）。'},
    ]);
    expect(parseInline('(https://example.com/a(b)c) [http://[::1]:3000/home].')).toEqual([
      {t: 'text', s: '('},
      {t: 'link', s: 'https://example.com/a(b)c', href: 'https://example.com/a(b)c'},
      {t: 'text', s: ') ['},
      {t: 'link', s: 'http://[::1]:3000/home', href: 'http://[::1]:3000/home'},
      {t: 'text', s: '].'},
    ]);
    expect(parseInline('请点击https://builds.ccy.dev/install/xyz直接安装')).toEqual([
      {t: 'text', s: '请点击'},
      {t: 'link', s: 'https://builds.ccy.dev/install/xyz', href: 'https://builds.ccy.dev/install/xyz'},
      {t: 'text', s: '直接安装'},
    ]);
  });

  it('keeps inline code, scheme-prefixed tokens, placeholders, and non-HTTP/mailto angle brackets inert', () => {
    const line =
      'Keep `https://api.example.com/v1`, git+https://github.com/org/repo, myhttps://bad.test, https://, https://..., <https://...>, <file:///tmp/a>, <javascript:alert(1)>, and <div> plain.';
    const spans = parseInline(line);
    expect(spans.filter(n => n.t === 'link')).toEqual([]);
    expect(spans.filter(n => n.t === 'code')).toEqual([{t: 'code', s: 'https://api.example.com/v1'}]);
  });

  it('suppresses autolinks inside link labels when allowAutolinks is false', () => {
    expect(parseInline('https://example.com **bold**', {allowAutolinks: false})).toEqual([
      {t: 'text', s: 'https://example.com '},
      {t: 'b', s: 'bold'},
    ]);
  });
});
