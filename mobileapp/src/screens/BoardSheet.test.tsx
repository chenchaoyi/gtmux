import React from 'react';
import {Alert, RefreshControl, Text, StyleSheet} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {BoardStructured, HQBoard, normalizeHQBoard} from '../api/client';
import {Agent} from '../api/types';
import {BoardSheet, boardMdColors, boardSemanticTones} from './BoardSheet';
import {parseBoardSections} from './boardSections';
import {paletteFor} from '../ui/theme';

// A board shaped like the real one: two `##` sections, the second holding many `###`
// entries. The one this was reported against had 4 and 26.
// Bodies of a realistic length: on the real board an entry is a paragraph and a list,
// which is exactly why opening all 26 at once was the expensive thing.
const entries = (n: number) =>
  Array.from(
    {length: n},
    (_, i) =>
      `### 2026-08-${String(i + 1).padStart(2, '0')} 条目 ${i}\n正文 ${i}\n\n` +
      `- 做了 ${i} 的第一件事\n- 做了 ${i} 的第二件事\n- 做了 ${i} 的第三件事\n`,
  ).join('\n');
const BOARD = `# gtmux HQ— 态势板\n\n## ① 现状\n\n| pane | 在做什么 |\n|---|---|\n| %7 | 答题 |\n\n## ② 交接记录\n\n${entries(26)}`;

type Tree = renderer.ReactTestRenderer;
// Numbers count too: the section's entry-count bubble renders as one.
const strings = (t: Tree): (string | number)[] =>
  t.root
    .findAllByType(Text)
    .flatMap(x => ([] as unknown[]).concat(x.props.children as unknown[]))
    .filter((c): c is string | number => typeof c === 'string' || typeof c === 'number');

const nodeCount = (t: Tree) => t.root.findAllByType(Text).length;

function mount(md = BOARD) {
  let tree!: Tree;
  act(() => {
    tree = renderer.create(
      <BoardSheet
        visible
        sections={parseBoardSections(md)}
        age="50m ago"
        pal={paletteFor('dark')}
        zh={false}
        onClose={() => {}}
      />,
    );
  });
  return tree;
}

const press = (t: Tree, id: string) =>
  act(() => {
    t.root.findByProps({testID: id}).props.onPress();
  });

describe('the outline reaches the level the entries live on', () => {
  it('lists every ### entry of a section, not just the section', () => {
    // The defect: `## ② 交接记录` was ONE row. Open it and you got a 26,000-character
    // wall; leave it shut and the sheet was a screen of void.
    const t = mount();
    press(t, 'hq-board-section-1');
    const s = strings(t);
    expect(s).toContain('② 交接记录');
    expect(s).toContain('2026-08-01 条目 0');
    expect(s).toContain('2026-08-26 条目 25');
  });

  it('shows an entry’s heading without its body until you open it', () => {
    const t = mount();
    press(t, 'hq-board-section-1');
    expect(strings(t)).not.toContain('正文 0');
    press(t, 'hq-board-entry-1-0');
    expect(strings(t)).toContain('正文 0');
    // And only that one.
    expect(strings(t)).not.toContain('正文 1');
  });

  it('costs a fraction of what rendering the whole section did', () => {
    // This is the answer to the lag, and the reason there is no loading state: the work
    // is not being hidden behind a spinner, it is not being done. Node count is the
    // proxy for layout cost — the ratio is what matters, not jest's absolute numbers.
    const t = mount();
    press(t, 'hq-board-section-1');
    const outline = nodeCount(t);
    press(t, 'hq-board-entry-1-0');
    const withOne = nodeCount(t);

    let all = 0;
    for (let i = 0; i < 26; i++) press(t, `hq-board-entry-1-${i}`);
    all = nodeCount(t);

    expect(outline * 3).toBeLessThan(all);
    expect(withOne).toBeLessThan(outline * 2);
  });

  it('counts a section by its OWN content first, by its entries only when it has none', () => {
    const s = strings(mount());
    expect(s).toContain(26); // ② has no body of its own → its 26 entries
    expect(s).toContain(1); // ① is a one-row table
  });

  it('does not let sub-headings hide the number the title just promised', () => {
    // Measured on the real board: 「① 现状 — 在跑的 pane」 leads with a 13-row table of
    // panes AND carries four sub-headings. Counting the sub-headings turned that 13
    // into a 4 — a bubble about the document's structure, beside a title asking about
    // running panes.
    const md =
      '## ① 现状 — 在跑的 pane\n\n| pane | 在做什么 |\n|---|---|\n' +
      '| %7 | a |\n| %8 | b |\n| %9 | c |\n\n' +
      '### 附注 A\naaa\n\n### 附注 B\nbbb\n';
    const s = strings(mount(md));
    expect(s).toContain(3); // the table's rows
    expect(s).not.toContain(2); // NOT the two sub-headings
  });
});

describe('what the reader opened stays open', () => {
  it('survives a poll that re-parses an unchanged board', () => {
    // The board is polled every few minutes. Re-seeding on each new array snapped shut
    // whatever was open, mid-read, for no reason the reader could see.
    const t = mount();
    press(t, 'hq-board-section-1');
    press(t, 'hq-board-entry-1-3');
    expect(strings(t)).toContain('正文 3');

    act(() => {
      t.update(
        <BoardSheet
          visible
          sections={parseBoardSections(BOARD)} // a NEW array, same content
          age="51m ago"
          pal={paletteFor('dark')}
          zh={false}
          onClose={() => {}}
        />,
      );
    });
    expect(strings(t)).toContain('正文 3');
  });

  it('opens the pinned first section on arrival, and only that one', () => {
    // It is the handoff HQ pins for whoever reads next, not merely the earliest entry.
    const s = strings(mount());
    expect(s).toContain('答题'); // ①'s table is rendered
    expect(s).not.toContain('2026-08-01 条目 0'); // ② is not
  });

  it('lets you close the pinned section, and it stays closed', () => {
    const t = mount();
    press(t, 'hq-board-section-0');
    expect(strings(t)).not.toContain('答题');
    act(() => {
      t.update(
        <BoardSheet
          visible
          sections={parseBoardSections(BOARD)}
          age="52m ago"
          pal={paletteFor('dark')}
          zh={false}
          onClose={() => {}}
        />,
      );
    });
    expect(strings(t)).not.toContain('答题');
  });
});

describe('the sheet itself', () => {
  it('says how old the board is, and that it is read-only', () => {
    expect(strings(mount())).toEqual(expect.arrayContaining(['50m ago', ' · ', 'read-only']));
  });

  it('has a labelled way out, not a bare glyph', () => {
    expect(strings(mount())).toContain('Done');
  });

  it('renders a board with no headings at all rather than nothing', () => {
    expect(strings(mount('just prose, no headings'))).toContain('just prose, no headings');
  });
});

// board-ask-reply: the commander's items are rows with a way out, and the way out asks
// the right question — "do as you suggest" only where HQ suggested something.
describe('the commander\'s items', () => {
  const ASK = `# 板\n\n## ① 现状\n\n### 还等你定的\n\n**一句话就能定的**\n\n1. 折中还是纯指路 —— 我建议折中。\n2. 三层切法认不认 —— 我认。\n\n**要你动手的**\n\n5. 🔴 挂上检查 —— 只有你能配。\n\n## ② 交接记录\n\n### 2026-09-14 条目\n正文\n`;

  it('renders one row per item, grouped, with inline reply/accept actions when a handler is given', () => {
    const onTell = jest.fn();
    let tree!: Tree;
    act(() => {
      tree = renderer.create(
        <BoardSheet visible sections={parseBoardSections(ASK)} age="8m ago" pal={paletteFor('dark')} zh onClose={() => {}} onTell={onTell} />,
      );
    });
    const rows = ['1', '2', '5'].map(n => tree.root.findByProps({testID: `hq-board-ask-${n}`}));
    expect(rows).toHaveLength(3);
    const texts = strings(tree);
    expect(texts).toContain('一句话就能定的');
    expect(texts).toContain('要你动手的');
    expect(texts.filter(s => s === '回复 HQ')).toHaveLength(3);
    expect(texts.filter(s => s === '按建议办')).toHaveLength(1);
    expect(texts.join('')).not.toMatch(/[›▸▾]/);
  });

  it('offers inline "do as you suggest" only for an item that suggests, without Alert truncation', () => {
    const spy = jest.spyOn(Alert, 'alert').mockImplementation(() => {});
    const onTell = jest.fn();
    let tree!: Tree;
    act(() => {
      tree = renderer.create(
        <BoardSheet visible sections={parseBoardSections(ASK)} age="8m ago" pal={paletteFor('dark')} zh onClose={() => {}} onTell={onTell} />,
      );
    });
    press(tree, 'hq-board-decision-accept-1');
    expect(onTell).toHaveBeenCalledWith(expect.objectContaining({n: '1', suggests: true}), 'accept');
    expect(tree.root.findAllByProps({testID: 'hq-board-decision-accept-5'})).toHaveLength(0);
    press(tree, 'hq-board-decision-reply-5');
    expect(onTell).toHaveBeenLastCalledWith(expect.objectContaining({n: '5'}), 'compose');
    expect(spy).not.toHaveBeenCalled();
    spy.mockRestore();
  });

  it('stays read-only without a handler, and a section with no items renders as before', () => {
    let tree!: Tree;
    act(() => {
      tree = renderer.create(
        <BoardSheet visible sections={parseBoardSections(ASK)} age="8m ago" pal={paletteFor('dark')} zh onClose={() => {}} />,
      );
    });
    expect(strings(tree).filter(s => s === '回复 HQ')).toHaveLength(0);
    const PROSE = `# 板\n\n## ① 现状\n\n### 还等你定的\n\n这一节只有一段话，没有编号的条目。\n\n## ② 交接记录\n\n### 2026-09-14 条目\n正文\n`;
    act(() => {
      tree = renderer.create(
        <BoardSheet visible sections={parseBoardSections(PROSE)} age="8m ago" pal={paletteFor('dark')} zh onClose={() => {}} onTell={() => {}} />,
      );
    });
    expect(tree.root.findAllByProps({testID: 'hq-board-ask'}).length).toBeGreaterThan(0);
    expect(strings(tree).filter(s => s === '回复 HQ')).toHaveLength(0);
  });
});


describe('clear board disclosures', () => {
  it('omits empty decision headings and does not repeat lifted decisions in the outline', () => {
    const empty = mount('## Current\ncontent\n\n### Still waiting on you\n\n## History\nnotes');
    expect(strings(empty)).not.toContain('Still waiting on you');
    const filled = mount('## Current\ncontent\n\n### Still waiting on you\n1. Choose a route.');
    const headers = filled.root.findAll(n => typeof n.props.onPress === 'function' && n.props.accessibilityLabel === 'Still waiting on you');
    expect(headers).toHaveLength(0);
    expect(filled.root.findAllByProps({testID: 'hq-board-ask'}).length).toBeGreaterThan(0);
  });

  it('has whole-row buttons with readable labels and expanded state', () => {
    const t = mount();
    const section = t.root.findByProps({testID: 'hq-board-section-1'});
    expect(section.props.accessibilityLabel).toBe('② 交接记录');
    expect(section.props.accessibilityRole).toBe('button');
    expect(section.props.accessibilityState.expanded).toBe(false);
    expect(StyleSheet.flatten(section.props.style).minHeight).toBeGreaterThanOrEqual(44);
    press(t, 'hq-board-section-1');
    expect(t.root.findByProps({testID: 'hq-board-section-1'}).props.accessibilityState.expanded).toBe(true);
    const entry = t.root.findByProps({testID: 'hq-board-entry-1-0'});
    expect(StyleSheet.flatten(entry.props.style).minHeight).toBeGreaterThanOrEqual(44);
    expect(entry.props.accessibilityState.expanded).toBe(false);
    press(t, 'hq-board-entry-1-0');
    expect(t.root.findByProps({testID: 'hq-board-entry-1-0'}).props.accessibilityState.expanded).toBe(true);
  });

  it('keeps the open entry when another entry is inserted ahead of it on a poll', () => {
    const t = mount();
    press(t, 'hq-board-section-1');
    press(t, 'hq-board-entry-1-3');
    const changed = BOARD.replace('### 2026-08-01', '### New handover\nNew body\n\n### 2026-08-01');
    act(() => t.update(<BoardSheet visible sections={parseBoardSections(changed)} age="now" pal={paletteFor('dark')} zh={false} onClose={() => {}} />));
    expect(strings(t)).toContain('正文 3');
    expect(strings(t)).not.toContain('正文 2');
    expect(strings(t)).not.toContain('New body');
  });
});

describe('board reading UX upgrades', () => {
  const RICH = [
    '# 态势板',
    '',
    '## ① 现状',
    '| pane | loc | 在做什么 | 状态 |',
    '|---|---|---|---|',
    '| %12 | Duo:0.0 | 双屏适配 | 工作中 |',
    '| %7 | Site:0.0 | 部署网站 | 等你确认 |',
    '',
    '### 还等你定的',
    '1. 确认发版 [方案](/tmp/plan.md) 和 `http://127.0.0.1:4321/preview` — 我建议发。',
    '',
    '## ② 交接记录',
    '### 2026-12-02 午后接班',
    '- 完成了双屏适配',
    '- 完成了本地预览',
    '',
    '### 2026-12-01 晚间归档',
    '- 精简了 doctor 诊断文案',
  ].join('\n');

  const AGENTS = [
    {pane_id: '%12', session: 'gtmux duo', agent: 'Claude', status: 'working', source: 'tmux'},
    {pane_id: '%7', session: 'website', agent: 'Codex', status: 'waiting', source: 'tmux'},
  ] as Agent[];

  it('filters sections, entries, and decisions by search query and restores prior open state on clear', () => {
    let tree!: Tree;
    act(() => {
      tree = renderer.create(
        <BoardSheet
          visible
          sections={parseBoardSections(RICH)}
          age="5m ago"
          pal={paletteFor('dark')}
          zh
          onClose={() => {}}
        />,
      );
    });
    expect(strings(tree)).not.toContain('精简了 doctor 诊断文案');
    const search = tree.root.findByProps({testID: 'hq-board-search'});
    act(() => search.props.onChangeText('doctor'));
    expect(strings(tree)).toContain('精简了 doctor 诊断文案');
    expect(tree.root.findAllByProps({testID: 'hq-board-ask'})).toHaveLength(0);

    act(() => search.props.onChangeText('no-such-keyword-xyz'));
    expect(tree.root.findAllByProps({testID: 'hq-board-no-matches'}).length).toBeGreaterThan(0);

    act(() => tree.root.findByProps({testID: 'hq-board-search-clear'}).props.onPress());
    expect(strings(tree)).not.toContain('精简了 doctor 诊断文案');
    expect(tree.root.findAllByProps({testID: 'hq-board-ask'}).length).toBeGreaterThan(0);
  });

  it('shows waiting-first live pane chips and expanded-row jump button that invoke onOpenPane', () => {
    const onOpenPane = jest.fn();
    let tree!: Tree;
    act(() => {
      tree = renderer.create(
        <BoardSheet
          visible
          sections={parseBoardSections(RICH)}
          age="5m ago"
          pal={paletteFor('dark')}
          zh
          agents={AGENTS}
          onOpenPane={onOpenPane}
          onClose={() => {}}
        />,
      );
    });
    const chips = [
      ...new Set(
        tree.root
          .findAll(n => typeof n.props.testID === 'string' && n.props.testID.startsWith('hq-board-pane-'))
          .map(n => n.props.testID as string),
      ),
    ];
    expect(chips).toEqual(['hq-board-pane-%7', 'hq-board-pane-%12']);
    press(tree, 'hq-board-pane-%7');
    expect(onOpenPane).toHaveBeenCalledWith('%7');

    // Expanding a pane table row reveals the inline jump button.
    press(tree, 'md-stack-row-0');
    press(tree, 'md-stack-open-%12');
    expect(onOpenPane).toHaveBeenLastCalledWith('%12');
  });

  it('toggles expand-all and collapse-all for multi-entry sections, wires RefreshControl, and exposes high-contrast previewable links', () => {
    const onRefresh = jest.fn();
    const openFile = jest.fn();
    const openPreview = jest.fn();
    let tree!: Tree;
    act(() => {
      tree = renderer.create(
        <BoardSheet
          visible
          sections={parseBoardSections(RICH)}
          age="5m ago"
          pal={paletteFor('dark')}
          zh
          onRefresh={onRefresh}
          openFile={openFile}
          openPreview={openPreview}
          onClose={() => {}}
        />,
      );
    });
    expect(boardMdColors(paletteFor('dark')).link).not.toBe(paletteFor('dark').fg2);
    expect(boardMdColors(paletteFor('light')).link).not.toBe(paletteFor('light').fg2);

    const rc = tree.root.findByType(RefreshControl);
    act(() => rc.props.onRefresh());
    expect(onRefresh).toHaveBeenCalledTimes(1);

    // Open section 1 and expand all ### entries, then collapse all.
    press(tree, 'hq-board-section-1');
    expect(strings(tree)).not.toContain('完成了双屏适配');
    press(tree, 'hq-board-expand-all-1');
    expect(strings(tree)).toContain('完成了双屏适配');
    expect(strings(tree)).toContain('精简了 doctor 诊断文案');
    press(tree, 'hq-board-expand-all-1');
    expect(strings(tree)).not.toContain('完成了双屏适配');

    // File and localhost links inside BoardSheet invoke preview handlers.
    const linkPressables = tree.root
      .findAllByType(Text)
      .filter(n => typeof n.props.onPress === 'function');
    for (const node of linkPressables) {
      act(() => node.props.onPress());
    }
    expect(openFile).toHaveBeenCalledWith('/tmp/plan.md');
    expect(openPreview).toHaveBeenCalledWith('http://127.0.0.1:4321/preview');
  });

  it('never renders Open %N buttons for dead, supervisor, or struck-through rows when zero panes are live', () => {
    const DEAD_BOARD = [
      '## ① 现状',
      '| pane | loc | 在做什么 | 状态 |',
      '|---|---|---|---|',
      '| %33 | HQ:0.0 | 中控 | 运行中 |',
      '| %99 | Old:0.0 | 旧任务 | 已回收 |',
      '| ~~%12~~ | Retired:0.0 | 已退役 | 已回收 |',
    ].join('\n');
    const onOpenPane = jest.fn();
    let tree!: Tree;
    act(() => {
      tree = renderer.create(
        <BoardSheet
          visible
          sections={parseBoardSections(DEAD_BOARD)}
          age="5m ago"
          pal={paletteFor('dark')}
          zh
          agents={[
            {pane_id: '%33', session: 'HQ', agent: 'Codex', status: 'working', role: 'supervisor', source: 'tmux'} as Agent,
          ]}
          onOpenPane={onOpenPane}
          onClose={() => {}}
        />,
      );
    });
    // Expand all three table rows and assert zero Open %N buttons appear.
    press(tree, 'md-stack-row-0');
    press(tree, 'md-stack-row-1');
    press(tree, 'md-stack-row-2');
    const jumpBtns = tree.root.findAll(
      n => typeof n.props.testID === 'string' && n.props.testID.startsWith('md-stack-open-'),
    );
    expect(jumpBtns).toHaveLength(0);

    // Even when %12 IS live, a struck-through head row (~~%12~~) must not offer a jump button.
    act(() => {
      tree.update(
        <BoardSheet
          visible
          sections={parseBoardSections(DEAD_BOARD)}
          age="5m ago"
          pal={paletteFor('dark')}
          zh
          agents={AGENTS}
          onOpenPane={onOpenPane}
          onClose={() => {}}
        />,
      );
    });
    const jumpBtnsAfter = tree.root.findAll(
      n => typeof n.props.testID === 'string' && n.props.testID.startsWith('md-stack-open-'),
    );
    expect(jumpBtnsAfter).toHaveLength(0);
  });

  it('allows collapsing auto-expanded sections during search without corrupting pre-search open state, and re-seeds cleanly on reopen', () => {
    const initialSections = parseBoardSections(RICH);
    let tree!: Tree;
    act(() => {
      tree = renderer.create(
        <BoardSheet
          visible
          sections={initialSections}
          age="5m ago"
          pal={paletteFor('dark')}
          zh
          agents={AGENTS}
          onOpenPane={() => {}}
          onClose={() => {}}
        />,
      );
    });

    // Search filters live pane chips (keeps %12 matching 'duo', drops %7).
    const search = tree.root.findByProps({testID: 'hq-board-search'});
    act(() => search.props.onChangeText('duo'));
    expect(tree.root.findAllByProps({testID: 'hq-board-pane-%12'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'hq-board-pane-%7'})).toHaveLength(0);

    // Search auto-expands matching ### entry; tapping it during search collapses it immediately.
    act(() => search.props.onChangeText('双屏适配'));
    expect(strings(tree)).toContain('完成了双屏适配');
    press(tree, 'hq-board-entry-1-0');
    expect(strings(tree)).not.toContain('完成了双屏适配');

    // Clearing search restores pre-search state (section 1 stays closed).
    act(() => tree.root.findByProps({testID: 'hq-board-search-clear'}).props.onPress());
    expect(strings(tree)).not.toContain('完成了双屏适配');

    // Close and reopen with identical `sections` ref, open section 1, then simulate a background poll:
    // re-seeding must have happened on reopen so the subsequent poll does NOT collapse section 1!
    act(() => {
      tree.update(
        <BoardSheet visible={false} sections={initialSections} age="5m ago" pal={paletteFor('dark')} zh onClose={() => {}} />,
      );
    });
    act(() => {
      tree.update(
        <BoardSheet visible sections={initialSections} age="5m ago" pal={paletteFor('dark')} zh onClose={() => {}} />,
      );
    });
    press(tree, 'hq-board-section-1');
    press(tree, 'hq-board-entry-1-0');
    expect(strings(tree)).toContain('完成了双屏适配');

    // Background poll supplies a fresh sections array.
    act(() => {
      tree.update(
        <BoardSheet
          visible
          sections={parseBoardSections(RICH + '\n- 新进展')}
          age="now"
          pal={paletteFor('dark')}
          zh
          onClose={() => {}}
        />,
      );
    });
    expect(strings(tree)).toContain('完成了双屏适配');
  });
});

describe('SBP-003 executive Situation Board', () => {
  const STRUCTURED: BoardStructured = {
    version: 1,
    freshness: {
      updated_at: 1760000000,
      age_sec: 540,
      stale: false,
      bytes: 1840,
      lines: 42,
      oversize: false,
    },
    fleet: {
      total_live: 5,
      waiting: 1,
      working: 1,
      errored: 0,
      idle: 2,
      shell: 1,
      tracked_panes: 4,
      decisions: 2,
      open_proposals: 0,
      active_matters: 3,
      resource_tier: 'amber',
      resource_summary: 'Disk low (18GB)',
      hq_verdict: 'needs_you',
      drift_untracked: 1,
      drift_gone: 0,
    },
    decisions: [
      {
        id: 'dec-1',
        number: 1,
        group: 'Release',
        headline: 'Approve v1.2.0 TestFlight build',
        detail: 'All checks passed; I recommend shipping now.',
        has_suggestion: true,
      },
      {
        id: 'dec-2',
        number: 2,
        group: 'Manual',
        headline: 'Rotate staging token',
        detail: 'Requires manual secret update in dashboard.',
        has_suggestion: false,
      },
    ],
    panes: [
      {
        id: 'p-idle',
        pane_id: '%8',
        loc: 'worker:0.0',
        doing: 'Retry backoff',
        state: 'Backoff landed and verified with jitter tests.',
        headline: 'Backoff landed',
        live_present: true,
        live_status: 'idle',
        live_agent: 'Codex',
        category: 'idle',
      },
      {
        id: 'p-attn',
        pane_id: '%7',
        loc: 'api:0.0',
        doing: 'Auth middleware refactor',
        dispatched_by: 'Direct',
        state: 'Waiting on permission to execute go test ./internal/auth',
        headline: 'Waiting to run auth tests',
        your_call: 'Approve running test suite',
        live_present: true,
        live_status: 'waiting',
        live_agent: 'Claude Code',
        category: 'attention',
      },
      {
        id: 'p-act',
        pane_id: '%11',
        loc: 'web:0.0',
        doing: 'Token check UI',
        state: 'Refactoring header token indicator.',
        headline: 'Refactoring header token indicator',
        live_present: true,
        live_status: 'working',
        live_agent: 'Claude Code',
        category: 'active',
      },
      {
        id: 'p-shell',
        pane_id: '%5',
        loc: 'infra:0.0',
        doing: 'Logs tail',
        state: 'tail -f deploy.log',
        headline: 'tail -f deploy.log',
        live_present: true,
        live_status: 'running',
        category: 'shell',
      },
    ],
    reaped: [
      {
        id: 'p-reaped',
        pane_id: '%2',
        loc: 'cleanup:0.0',
        doing: 'Old migration',
        state: 'Finished and reclaimed',
        headline: 'Finished and reclaimed',
        live_present: false,
        category: 'reaped',
        is_reaped: true,
      },
    ],
    untracked_panes: [
      {
        pane_id: '%21',
        loc: 'scratch:0.0',
        agent: 'Gemini',
        status: 'working',
        task: 'Explore benchmark script',
      },
    ],
    handoffs: [
      {
        id: 'hg-today',
        date: '2026-12-09',
        title: '2026-12-09 Today',
        entries: [
          {
            id: 'he-1',
            time: '02:52',
            headline: 'Landed retry backoff on worker',
            body: 'Detailed verification output for exponential backoff and jitter.',
            panes: ['%8'],
          },
        ],
      },
      {
        id: 'hg-prev',
        date: '2026-12-08',
        title: '2026-12-08 Yesterday',
        entries: [
          {
            id: 'he-2',
            time: '19:15',
            headline: 'Archived legacy telemetry collector',
            body: 'Removed obsolete spool daemon references from docs and tests.',
            panes: ['%7'],
          },
        ],
      },
    ],
    standing: [
      {
        id: 'st-1',
        label: 'Concurrent edit guard',
        body: 'Pause web before editing shared auth contracts.',
      },
    ],
  };

  const BOARD_PAYLOAD: HQBoard = {
    exists: true,
    updated_at: 1760000000,
    text: '# Situation Board\n\nRaw markdown sentinel line.\n',
    structured: STRUCTURED,
  };

  test('SBP-003 shows explicit loading and error states with Retry and never flashes empty', async () => {
    const onRefresh = jest.fn();
    let tree!: Tree;
    await act(async () => {
      tree = renderer.create(
        <BoardSheet
          visible
          board={null}
          sections={[]}
          age=""
          loading
          pal={paletteFor('light')}
          zh={false}
          onRefresh={onRefresh}
          onClose={() => {}}
        />,
      );
      await Promise.resolve();
    });
    expect(tree.root.findAllByProps({testID: 'hq-board-loading'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'hq-board-empty'})).toHaveLength(0);

    // Transition to error state: shows explicit error card with Retry, never empty.
    await act(async () => {
      tree.update(
        <BoardSheet
          visible
          board={null}
          sections={[]}
          age=""
          loading={false}
          error
          pal={paletteFor('light')}
          zh={false}
          onRefresh={onRefresh}
          onClose={() => {}}
        />,
      );
      await Promise.resolve();
    });
    expect(tree.root.findAllByProps({testID: 'hq-board-error'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'hq-board-empty'})).toHaveLength(0);
    press(tree, 'hq-board-retry');
    expect(onRefresh).toHaveBeenCalledTimes(1);

    // Cached board + refresh error shows inline banner while keeping board readable.
    await act(async () => {
      tree.update(
        <BoardSheet
          visible
          board={BOARD_PAYLOAD}
          sections={parseBoardSections(BOARD_PAYLOAD.text!)}
          age="updated 9m ago"
          loading={false}
          error
          pal={paletteFor('light')}
          zh={false}
          onRefresh={onRefresh}
          onClose={() => {}}
        />,
      );
      await Promise.resolve();
    });
    expect(tree.root.findAllByProps({testID: 'hq-board-error-banner'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'hq-board-executive'}).length).toBeGreaterThan(0);
    press(tree, 'hq-board-retry');
    expect(onRefresh).toHaveBeenCalledTimes(2);
    act(() => tree.unmount());
  });

  test('SBP-003 renders executive zones, inline decision accept/reply without Alert, live pane jump, search expansion, and Raw toggle', () => {
    const alertSpy = jest.spyOn(Alert, 'alert').mockImplementation(() => {});
    const onTell = jest.fn();
    const onOpenPane = jest.fn();
    const onAskHQ = jest.fn();
    let tree!: Tree;
    act(() => {
      tree = renderer.create(
        <BoardSheet
          visible
          board={BOARD_PAYLOAD}
          sections={parseBoardSections(BOARD_PAYLOAD.text!)}
          age="updated 9m ago"
          pal={paletteFor('light')}
          zh={false}
          onTell={onTell}
          onOpenPane={onOpenPane}
          onAskHQ={onAskHQ}
          onClose={() => {}}
        />,
      );
    });

    // Zero raw Unicode triangles/chevrons anywhere in rendered text.
    expect(strings(tree).join('')).not.toMatch(/[›▸▾]/);

    // Light & dark WCAG AA semantic tones are distinct from washed-out defaults.
    const lightTones = boardSemanticTones(paletteFor('light'));
    const darkTones = boardSemanticTones(paletteFor('dark'));
    expect(lightTones.dangerFg).toBe('#B91C1C');
    expect(darkTones.dangerFg).toBe('#FCA5A5');

    // KPI strip renders health summary and attention counts.
    const kpiText = strings(tree).join(' ');
    expect(kpiText).toContain('Disk low (18GB)');
    expect(kpiText).toContain('Approve v1.2.0 TestFlight build');

    // Inline decision actions invoke onTell directly without native Alert.
    press(tree, 'hq-board-decision-accept-1');
    expect(onTell).toHaveBeenCalledWith(expect.objectContaining({n: '1', suggests: true}), 'accept');
    expect(tree.root.findAllByProps({testID: 'hq-board-decision-accept-2'})).toHaveLength(0);
    press(tree, 'hq-board-decision-reply-2');
    expect(onTell).toHaveBeenLastCalledWith(expect.objectContaining({n: '2'}), 'compose');
    expect(alertSpy).not.toHaveBeenCalled();

    // Priority ordering in Zone B: %7 (attention) -> %11 (active) -> %8 (idle); shell/reaped tucked collapsed.
    expect(strings(tree)).not.toContain('tail -f deploy.log');
    expect(strings(tree)).not.toContain('Finished and reclaimed');
    press(tree, 'hq-board-jump-%7');
    expect(onOpenPane).toHaveBeenCalledWith('%7');

    // Untracked drift strip jumps directly to untracked pane.
    press(tree, 'hq-board-untracked-%21');
    expect(onOpenPane).toHaveBeenLastCalledWith('%21');

    // Reconcile shortcut prompts HQ when drift exists.
    press(tree, 'hq-board-reconcile');
    expect(onAskHQ).toHaveBeenCalledTimes(1);

    // Latest handoff group is open (headline visible, body collapsed); older group is collapsed.
    expect(strings(tree)).toContain('Landed retry backoff on worker');
    expect(strings(tree)).not.toContain('Detailed verification output for exponential backoff and jitter.');
    expect(strings(tree)).not.toContain('Archived legacy telemetry collector');

    // Search filters AND auto-expands matching pane details and older handoff entries.
    const search = tree.root.findByProps({testID: 'hq-board-search'});
    act(() => search.props.onChangeText('spool daemon'));
    expect(strings(tree)).toContain('Archived legacy telemetry collector');
    expect(strings(tree)).toContain('Removed obsolete spool daemon references from docs and tests.');

    act(() => search.props.onChangeText('go test'));
    expect(strings(tree)).toContain('Waiting on permission to execute go test ./internal/auth');
    expect(strings(tree)).toContain('Approve running test suite');

    // Clear search and test KPI Attention filter pill.
    press(tree, 'hq-board-search-clear');
    press(tree, 'hq-board-kpi-attention');
    expect(tree.root.findAllByProps({testID: 'hq-board-pane-%7'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'hq-board-pane-%8'})).toHaveLength(0);
    press(tree, 'hq-board-filter-all');

    // Toggle to Raw view renders full Markdown text.
    press(tree, 'hq-board-mode-raw');
    expect(tree.root.findAllByProps({testID: 'hq-board-raw'}).length).toBeGreaterThan(0);
    expect(strings(tree)).toContain('Raw markdown sentinel line.');

    // Toggle back to Briefing.
    press(tree, 'hq-board-mode-briefing');
    expect(tree.root.findAllByProps({testID: 'hq-board-executive'}).length).toBeGreaterThan(0);

    alertSpy.mockRestore();
  });

  test('HBNS-002 normalizes null structured slices without crashing while closed in Talk to HQ or when opened', () => {
    const rawUnpatchedServerPayload = {
      exists: true,
      updated_at: 1760000100,
      text: '# Situation Board\n\n## ② Handoff log\n\n### 2026-12-20 Archive note\nCompacted older shifts.\n',
      structured: {
        version: 1,
        freshness: {
          updated_at: 1760000100,
          age_sec: 30,
          stale: false,
          bytes: 400,
          lines: 12,
          oversize: false,
        },
        fleet: {
          total_live: 2,
          waiting: 0,
          working: 1,
          errored: 0,
          idle: 1,
          shell: 0,
          tracked_panes: 1,
          decisions: 0,
          open_proposals: 0,
          active_matters: 0,
          drift_untracked: 0,
          drift_gone: 0,
        },
        decisions: null,
        panes: [
          {
            id: 'p-1',
            pane_id: '%16',
            pane_ids: null,
            loc: 'gtmux:0.0',
            doing: 'Fix HQ crash',
            headline: 'Working',
            live_present: true,
            live_status: 'working',
            category: 'active',
          },
        ],
        reaped: null,
        untracked_panes: null,
        handoffs: [
          {
            id: 'hg-latest',
            date: '2026-12-21',
            title: '2026-12-21 Today',
            entries: [
              {
                id: 'he-live',
                time: '19:45',
                headline: 'Investigated Talk to HQ crash',
                body: 'Found prose handoff entries: null.',
                panes: null,
              },
            ],
          },
          {
            id: 'hg-prose',
            date: '2026-12-20',
            title: '2026-12-20 Archive note',
            entries: null,
            body: 'Compacted older shifts into archive.',
          },
        ],
        standing: null,
        extra_sections: null,
      },
    };

    // 1. ApiClient normalizer coerces every null collection to a safe array.
    const normalized = normalizeHQBoard(rawUnpatchedServerPayload);
    expect(normalized.structured?.decisions).toEqual([]);
    expect(normalized.structured?.standing).toEqual([]);
    expect(normalized.structured?.handoffs[1].entries).toEqual([]);
    expect(normalized.structured?.panes[0].pane_ids).toBeUndefined();

    // 2. Even if raw unnormalized JSON reaches BoardSheet while closed (visible=false, as in Talk to HQ),
    // BoardSheet defers body evaluation completely and never throws.
    let tree!: Tree;
    act(() => {
      tree = renderer.create(
        <BoardSheet
          visible={false}
          board={rawUnpatchedServerPayload as unknown as HQBoard}
          sections={[]}
          age="updated just now"
          pal={paletteFor('dark')}
          zh={false}
          onClose={() => {}}
        />,
      );
    });
    expect(tree.root.findAllByProps({testID: 'hq-board-executive'})).toHaveLength(0);
    expect(nodeCount(tree)).toBe(0);

    // 3. Opening BoardSheet (visible=true) with the raw null-bearing payload renders cleanly and expands prose handoff group.
    act(() => {
      tree.update(
        <BoardSheet
          visible
          board={rawUnpatchedServerPayload as unknown as HQBoard}
          sections={[]}
          age="updated just now"
          pal={paletteFor('dark')}
          zh={false}
          onClose={() => {}}
        />,
      );
    });
    expect(tree.root.findAllByProps({testID: 'hq-board-executive'}).length).toBeGreaterThan(0);
    expect(strings(tree)).toContain('Investigated Talk to HQ crash');
    expect(strings(tree)).toContain('2026-12-20 Archive note');
    press(tree, 'hq-board-handoff-group-hg-prose');
    expect(strings(tree)).toContain('Compacted older shifts into archive.');
    act(() => tree.unmount());
  });
});
