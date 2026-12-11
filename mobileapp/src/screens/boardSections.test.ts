import {readFileSync} from 'node:fs';
import {resolve} from 'node:path';
import {parseBoardSections, sectionCount, askItems, askHead, askQuote, boardOutline, findAsk} from './boardSections';

describe('parseBoardSections', () => {
  it('splits at ## and keeps the heading text', () => {
    const s = parseBoardSections('## One\nalpha\n\n## Two\nbeta\n');
    expect(s.map(x => x.title)).toEqual(['One', 'Two']);
    expect(s[0].body).toBe('alpha');
    expect(s[1].body).toBe('beta');
  });

  it('keeps content that comes before the first heading', () => {
    const s = parseBoardSections('intro line\n\n## One\nalpha\n');
    expect(s[0].title).toBe('');
    expect(s[0].body).toBe('intro line');
    expect(s[1].title).toBe('One');
  });

  it('does not split on a ## inside a fenced code block', () => {
    // The board quotes shell and JSON constantly. Splitting on a comment would cut a
    // section in half at a line that is not a heading at all.
    const md = '## One\n```sh\n## not a heading\necho hi\n```\nstill section one\n\n## Two\nb';
    const s = parseBoardSections(md);
    expect(s.map(x => x.title)).toEqual(['One', 'Two']);
    expect(s[0].body).toContain('## not a heading');
    expect(s[0].body).toContain('still section one');
  });

  it('nests ### entries under their ## section', () => {
    // The board is TWO `##` sections holding 4 and 26 `###` entries, so stopping the
    // outline at `##` gave a reader two rows: a 26,000-character wall when open, a
    // screen of void when shut.
    const s = parseBoardSections('## One\nlead-in\n### A\naaa\n### B\nbbb\n');
    expect(s).toHaveLength(1);
    expect(s[0].body).toBe('lead-in'); // the section's OWN text, ending where A begins
    expect(s[0].children.map(c => c.title)).toEqual(['A', 'B']);
    expect(s[0].children[0].body).toBe('aaa');
    expect(s[0].children[1].body).toBe('bbb');
  });

  it('does not repeat a child body inside its parent', () => {
    // Rendering both would draw every entry twice and pay the full cost this split
    // exists to avoid.
    const s = parseBoardSections('## One\n### A\naaa\n');
    expect(s[0].body).toBe('');
    expect(s[0].children[0].body).toBe('aaa');
  });

  it('gives a child a key distinct from every other row', () => {
    const s = parseBoardSections('## Same\n### Same\na\n\n## Same\n### Same\nb');
    const keys = [...s.map(x => x.key), ...s.flatMap(x => x.children.map(c => c.key))];
    expect(new Set(keys).size).toBe(keys.length);
  });

  it('ignores a ### with no ## above it, rather than dropping its text', () => {
    const s = parseBoardSections('### orphan\ntext');
    expect(s[0].title).toBe('');
    expect(s[0].body).toContain('### orphan');
  });

  it('does not nest on a ### inside a fence', () => {
    const s = parseBoardSections('## One\n```md\n### not an entry\n```\ntail');
    expect(s[0].children).toHaveLength(0);
    expect(s[0].body).toContain('### not an entry');
  });

  it('preserves the AUTHOR order and never sorts', () => {
    // The board is not chronological: a pinned handoff sits at the top and the newest
    // progress is appended at the bottom. Re-ordering would misrepresent both.
    const s = parseBoardSections('## 2026-08-13 handoff\na\n\n## 2026-08-12\nb\n\n## 2026-08-13 later\nc');
    expect(s.map(x => x.title)).toEqual(['2026-08-13 handoff', '2026-08-12', '2026-08-13 later']);
  });

  it('gives every section a distinct key even when titles repeat', () => {
    const s = parseBoardSections('## Same\na\n\n## Same\nb');
    expect(s[0].key).not.toBe(s[1].key);
  });

  it('handles a board with no headings at all', () => {
    const s = parseBoardSections('just prose\nmore prose');
    expect(s).toHaveLength(1);
    expect(s[0].title).toBe('');
    expect(s[0].body).toBe('just prose\nmore prose');
  });

  it('is empty for an empty board, rather than one blank section', () => {
    expect(parseBoardSections('')).toEqual([]);
    expect(parseBoardSections('\n\n  \n')).toEqual([]);
  });
});

describe('the document title', () => {
  // The sheet has its own header saying "Situation board / 态势板". The file's `# ` title
  // rendered directly under it as a second, larger one.
  it('is dropped from the preamble', () => {
    const secs = parseBoardSections('# gtmux HQ— 态势板\n\nYour durable posture.\n\n## ① 现状\n\nrow');
    expect(secs[0].body).toBe('Your durable posture.');
    expect(secs[0].body).not.toContain('态势板');
  });

  it('leaves a section heading alone — only the preamble can hold a document title', () => {
    const secs = parseBoardSections('## ① 现状\n\n# not a document title\n\nrow');
    expect(secs[0].body).toContain('# not a document title');
  });

  it('drops a preamble that was nothing but the title', () => {
    const secs = parseBoardSections('# 态势板\n\n## ① 现状\n\nrow');
    expect(secs.map(s => s.title)).toEqual(['① 现状']);
  });
});

// The bubble beside a heading used to carry `body.split('\n').length` — the number of
// lines the author typed, blanks included. On the real board that read "154" beside a
// section whose content is a twelve-row table.
describe('sectionCount', () => {
  const table = [
    'some prose first',
    '',
    '| pane | loc | 在做什么 |',
    '|---|---|---|',
    '| `%7` | infra:0.0 | 答了第四问 |',
    '| `%10` | infra:1.0 | 发 changelog |',
    '| `%46` | dup:0.0 | 查重复 |',
    '',
    '**船数 17**',
  ].join('\n');

  test('a table reports its rows, not its lines', () => {
    expect(sectionCount(table)).toBe(3);
  });

  test('a bulleted section reports its bullets', () => {
    expect(sectionCount('- one\n- two\n  continued\n- three\n')).toBe(3);
  });

  test('prose with nothing countable gets no bubble at all', () => {
    // An honest absence beats a confident irrelevance.
    expect(sectionCount('just a paragraph\n\nand another one\n')).toBeNull();
    expect(sectionCount('')).toBeNull();
  });
});

describe('askItems', () => {
  const body = `这些进不了 gtmux tasks --pending，所以只活在这一段里。

**一句话就能定的（\`%9\` 那条线）**

1. 折中还是纯指路 —— 我建议折中。devcli generate-skills 只把描述搬进 skill，
   方法描述根本不进去。
2. 资源分三层的切法认不认 —— 我认。

**要你动手的**

5. 🔴 在 代码平台给 PR 检查挂上 ./devcli-infra/scripts/check —— 只有你能配。

**小的**

8. 🟢 PR #795 关不关 —— 我建议关，可逆。
`;
  it('reads the numbered items under their groups, and knows which carry a recommendation', () => {
    const items = askItems(body);
    expect(items.map(i => i.n)).toEqual(['1', '2', '5', '8']);
    expect(items[0].group).toBe('一句话就能定的（`%9` 那条线）');
    expect(items[0].text).toContain('方法描述根本不进去');
    expect(items[0].suggests).toBe(true);
    expect(items[1].suggests).toBe(false);
    expect(items[2].group).toBe('要你动手的');
    expect(items[2].head).toBe('在 代码平台给 PR 检查挂上 ./devcli-infra/scripts/check —— 只有你能配。');
    expect(items[3].suggests).toBe(true);
  });
  it('quotes an item back to HQ by number and head, in the reader’s language', () => {
    const [first] = askItems(body);
    expect(askQuote(first, true)).toBe(
      '> **【态势板 · 待定 #1】**折中还是纯指路 —— 我建议折中。devcli generate-skills 只把描述搬进 skill，\n\n我的回复：',
    );
    expect(askQuote(first, false).startsWith('> **[Situation Board · Decision #1]** ')).toBe(true);
    expect(askQuote(first, false).endsWith('\n\nMy reply: ')).toBe(true);
    expect(askHead('a'.repeat(80)).endsWith('…')).toBe(true);
  });
  it('passes over prose and fences, and an empty section has no items', () => {
    expect(askItems('')).toEqual([]);
    expect(askItems('just a paragraph\n\nand another')).toEqual([]);
    expect(askItems('1. code below\n```\n2. not an item\n```\n').map(i => i.n)).toEqual(['1']);
  });
});


describe('HQ startup runbook examples', () => {
  it.each([
    {
      lang: 'en',
      heading: 'Still waiting on you',
      groups: ['Quick decisions', 'Actions only you can take'],
      head: 'Retry the import? I suggest waiting.',
      detail: 'The input is still being checked.',
      quote: '> **[Situation Board · Decision #2]** Retry the import? I suggest waiting.\n\nMy reply: ',
    },
    {
      lang: 'zh',
      heading: '还等你定的',
      groups: ['一句话就能定的', '要你动手的'],
      head: '现在重试导入吗？我建议先等。',
      detail: '正在核对输入。',
      quote: '> **【态势板 · 待定 #2】**现在重试导入吗？我建议先等。\n\n我的回复：',
    },
  ])('reads the shipped $lang legacy board example', ({lang, heading, groups, head, detail, quote}) => {
    const runbook = resolve(__dirname, '../../../internal/hq/playbook', lang, 'startup.md');
    const example = readFileSync(runbook, 'utf8').match(/^```markdown\n([\s\S]*?)^```$/m)?.[1] ?? '';
    const section = findAsk(parseBoardSections(example));
    expect(section?.title).toBe(heading);

    const items = askItems(section?.body ?? '');
    expect(items.map(item => item.n)).toEqual(['2', '5']);
    expect(items.map(item => item.group)).toEqual(groups);
    expect(items.map(item => item.suggests)).toEqual([true, false]);
    expect(items[0].head).toBe(head);
    expect(items[0].text).toContain(detail);
    expect(askQuote(items[0], lang === 'zh')).toBe(quote);

    const answered = example.replace(/^2\. [^\n]*\n(?:[ \t]+[^\n]*\n)*/m, '');
    const remaining = findAsk(parseBoardSections(answered));
    expect(askItems(remaining?.body ?? '')).toEqual([items[1]]);
    const empty = `## Now\n\n### ${heading}\n`;
    const emptySection = findAsk(parseBoardSections(empty));
    expect(askItems(emptySection?.body ?? '')).toEqual([]);
    expect(boardOutline(parseBoardSections(empty))).toEqual([]);
  });
});


describe('board reader outline', () => {
  it('retains child entries when lifting a top-level decision body', () => {
    const sections = parseBoardSections('## Still waiting on you\n1. Approve the plan\n### Supporting evidence\nVerified source\n');
    const outline = boardOutline(sections);
    expect(outline).toHaveLength(1);
    expect(outline[0].body).toBe('');
    expect(outline[0].children[0].body).toBe('Verified source');
    expect(sections[0].body).toBe('1. Approve the plan');
  });
});
