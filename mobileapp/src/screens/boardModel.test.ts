import {BoardStructured} from '../api/client';
import {Agent} from '../api/types';
import {askItems, boardOutline, findAsk, parseBoardSections} from './boardSections';
import {
  decisionToAskItem,
  extractBoardLivePanes,
  extractPaneId,
  filterBoardLivePanes,
  filterBoardOutline,
  filterStructuredBoard,
  MAX_AUTO_EXPAND_CHILDREN,
  partitionBoardPanes,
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

describe('structured board helpers', () => {
  const sampleStructured: BoardStructured = {
    version: 1,
    freshness: {updated_at: 1000, age_sec: 120, stale: false, bytes: 500, lines: 20, oversize: false},
    fleet: {
      total_live: 4,
      waiting: 1,
      working: 1,
      errored: 0,
      idle: 1,
      shell: 1,
      tracked_panes: 4,
      decisions: 1,
      open_proposals: 0,
      active_matters: 2,
      drift_untracked: 0,
      drift_gone: 0,
    },
    decisions: [
      {id: 'd1', number: 1, group: 'Release', headline: 'Ship v1.2', detail: 'I recommend shipping.', has_suggestion: true},
    ],
    panes: [
      {id: 'p-idle', pane_id: '%9', loc: 'docs:0.0', doing: 'Docs', headline: 'Drafted', live_present: true, live_status: 'idle', category: 'idle'},
      {id: 'p-shell', pane_id: '%5', loc: 'shell:0.0', doing: 'Logs', headline: 'tail -f', live_present: true, live_status: 'running', category: 'shell'},
      {id: 'p-attn', pane_id: '%7', loc: 'api:0.0', doing: 'Auth', state: 'Waiting on approval', headline: 'Waiting', live_present: true, live_status: 'waiting', category: 'attention'},
      {id: 'p-act', pane_id: '%11', loc: 'web:0.0', doing: 'UI', headline: 'Building', live_present: true, live_status: 'working', category: 'active'},
    ],
    reaped: [
      {id: 'p-reap', pane_id: '%2', loc: 'old:0.0', doing: 'Cleanup', headline: 'Done', live_present: false, category: 'reaped', is_reaped: true},
    ],
    handoffs: [
      {
        id: 'g1',
        title: 'Today',
        entries: [{id: 'e1', time: '09:00', headline: 'Merged auth PR', body: 'Verified with go test.'}],
      },
    ],
    standing: [{id: 's1', label: 'Rule', body: 'Keep main green.'}],
  };

  test('partitions and priority-sorts primary, shell, and reaped panes', () => {
    const parts = partitionBoardPanes(sampleStructured);
    expect(parts.primaryPanes.map(p => p.pane_id)).toEqual(['%7', '%11', '%9']);
    expect(parts.shellPanes.map(p => p.pane_id)).toEqual(['%5']);
    expect(parts.reapedPanes.map(p => p.pane_id)).toEqual(['%2']);
  });

  test('filters by pill and auto-expands matching panes, drawers, and handoff entries during search', () => {
    const attnOnly = filterStructuredBoard(sampleStructured, 'attention', '');
    expect(attnOnly.decisions).toHaveLength(1);
    expect(attnOnly.primaryPanes.map(p => p.pane_id)).toEqual(['%7']);
    expect(attnOnly.handoffs).toHaveLength(0);

    const searchShell = filterStructuredBoard(sampleStructured, 'all', 'tail -f');
    expect(searchShell.shellPanes.map(p => p.pane_id)).toEqual(['%5']);
    expect(searchShell.autoExpandShell).toBe(true);
    expect(searchShell.autoExpandPaneIds.has('p-shell')).toBe(true);

    const searchHandoff = filterStructuredBoard(sampleStructured, 'all', 'go test');
    expect(searchHandoff.autoExpandHandoffGroupIds.has('g1')).toBe(true);
    expect(searchHandoff.autoExpandHandoffEntryIds.has('e1')).toBe(true);

    expect(decisionToAskItem(sampleStructured.decisions[0])).toEqual(
      expect.objectContaining({n: '1', suggests: true, group: 'Release'}),
    );
  });
});
