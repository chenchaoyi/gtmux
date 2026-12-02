import {Agent} from '../api/types';
import {askItems, boardOutline, findAsk, parseBoardSections} from './boardSections';
import {
  extractBoardLivePanes,
  extractPaneId,
  filterBoardLivePanes,
  filterBoardOutline,
  MAX_AUTO_EXPAND_CHILDREN,
} from './boardModel';

const SAMPLE_BOARD = [
  '# 态势板',
  '',
  '## ① 现状 — 在跑的 pane',
  '| pane | loc | 在做什么 | 状态 |',
  '|---|---|---|---|',
  '| %33 | HQ:0.0 | 中控 | 运行中 |',
  '| %12 | Duo:0.0 | 双屏适配 | 工作中 |',
  '| %7 | Site:0.0 | 部署网站 | 等你确认 |',
  '| %99 | Closed:0.0 | 已关闭 | 已回收 |',
  '',
  '### 还等你定的',
  '1. 是否发布 v1.0.228 — 我建议发布。',
  '2. 是否清理旧分支。',
  '',
  '## ② 交接记录',
  '### 2026-12-02 午后接班',
  '推进了 Duo Phase 3 和本地预览。',
  '',
  '### 2026-12-01 晚间归档',
  '修复了 doctor 文案。',
].join('\n');

describe('extractPaneId', () => {
  test('matches single pane heads and rejects retired or grouped heads', () => {
    expect(extractPaneId('%12')).toBe('%12');
    expect(extractPaneId('`%7`')).toBe('%7');
    expect(extractPaneId('已回收 %25')).toBeNull();
    expect(extractPaneId('%4,%6,%9')).toBeNull();
    expect(extractPaneId('notes')).toBeNull();
  });
});

describe('extractBoardLivePanes', () => {
  test('extracts live non-supervisor panes referenced on board and sorts waiting first', () => {
    const sections = parseBoardSections(SAMPLE_BOARD);
    const agents = [
      {pane_id: '%33', session: 'Gtmux HQ', agent: 'Codex', status: 'working', role: 'supervisor', source: 'tmux'},
      {pane_id: '%12', session: 'gtmux duo', agent: 'Claude', status: 'working', source: 'tmux'},
      {pane_id: '%7', session: 'website', agent: 'Codex', status: 'waiting', source: 'tmux'},
      {pane_id: '%50', session: 'unmentioned', agent: 'Claude', status: 'idle', source: 'tmux'},
    ] as Agent[];

    expect(extractBoardLivePanes(sections, agents)).toEqual([
      {paneId: '%7', label: 'website', status: 'waiting', errored: false},
      {paneId: '%12', label: 'gtmux duo', status: 'working', errored: false},
    ]);
  });

  test('ignores URL percent-encodings, native agents, and captures errored-idle state', () => {
    const sections = parseBoardSections(
      '## ① 现状\nLink https://example.com/a%20b?x=%25 and live pane %12 and errored %8.\n',
    );
    const agents = [
      {pane_id: '%20', session: 'should-not-match', agent: 'Claude', status: 'working', source: 'tmux'},
      {pane_id: '%25', session: 'also-url-encoded', agent: 'Claude', status: 'working', source: 'tmux'},
      {pane_id: '%12', session: 'native-only', agent: 'Claude', status: 'working', source: 'native'},
      {pane_id: '%8', session: 'broken', agent: 'Codex', status: 'idle', error: 'crashed', source: 'tmux'},
    ] as Agent[];
    expect(extractBoardLivePanes(sections, agents)).toEqual([
      {paneId: '%8', label: 'broken', status: 'idle', errored: true},
    ]);
  });
});

describe('filterBoardOutline', () => {
  test('filters decisions, sections, and ### entries case-insensitively and returns auto-expand keys', () => {
    const sections = parseBoardSections(SAMPLE_BOARD);
    const ask = findAsk(sections);
    const items = ask ? askItems(ask.body) : [];
    const outline = boardOutline(sections);

    const hitEntry = filterBoardOutline(outline, ask, items, 'doctor');
    expect(hitEntry.askItems).toHaveLength(0);
    expect(hitEntry.outline).toHaveLength(1);
    expect(hitEntry.outline[0].title).toBe('② 交接记录');
    expect(hitEntry.outline[0].children.map(c => c.title)).toEqual(['2026-12-01 晚间归档']);
    expect(hitEntry.autoOpenKeys.has(hitEntry.outline[0].key)).toBe(true);
    expect(hitEntry.autoOpenKeys.has(hitEntry.outline[0].children[0].key)).toBe(true);

    // Multi-term matching matches across section title and entry body.
    const multiHit = filterBoardOutline(outline, ask, items, '交接 duo');
    expect(multiHit.outline).toHaveLength(1);
    expect(multiHit.outline[0].children.map(c => c.title)).toEqual(['2026-12-02 午后接班']);

    const hitAsk = filterBoardOutline(outline, ask, items, 'V1.0.228');
    expect(hitAsk.askItems.map(i => i.n)).toEqual(['1']);
    expect(hitAsk.outline).toHaveLength(0);

    const empty = filterBoardOutline(outline, ask, items, '   ');
    expect(empty.askItems).toHaveLength(2);
    expect(empty.outline).toHaveLength(2);
    expect(empty.autoOpenKeys.size).toBe(0);
  });

  test('caps child auto-expansion when many entries match a broad query and filters live panes', () => {
    const manyEntries = Array.from({length: MAX_AUTO_EXPAND_CHILDREN + 3}, (_, i) =>
      `### Entry ${i}\nshared keyword item ${i}`,
    ).join('\n\n');
    const sections = parseBoardSections(`## ② Archive\n${manyEntries}`);
    const outline = boardOutline(sections);

    const broad = filterBoardOutline(outline, null, [], 'shared');
    expect(broad.outline).toHaveLength(1);
    expect(broad.outline[0].children).toHaveLength(MAX_AUTO_EXPAND_CHILDREN + 3);
    // Parent section opens, but children stay folded to avoid synchronous mount stalls.
    expect(broad.autoOpenKeys.has(broad.outline[0].key)).toBe(true);
    expect(broad.autoOpenKeys.size).toBe(1);

    const panes = [
      {paneId: '%7', label: 'website', status: 'waiting' as const},
      {paneId: '%12', label: 'gtmux duo', status: 'working' as const},
    ];
    expect(filterBoardLivePanes(panes, 'duo %12')).toEqual([panes[1]]);
  });
});
