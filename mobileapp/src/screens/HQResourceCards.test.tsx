import React from 'react';
import renderer, { act } from 'react-test-renderer';
import { Text } from 'react-native';
import type { BoardStructured, ResourceReport } from '../api/client';
import { demoHQWorkspace } from '../ui/demoHQWorkspace';
import { DisclosureChevron } from '../ui/DisclosureChevron';
import { SIcon } from '../ui/SettingsIcons';
import { ERRORED_COLOR, StatusColor, paletteFor } from '../ui/theme';
import { HQResourceCards } from './HQResourceCards';
import { boardCardExecutiveSummary } from './hqWorkspaceModel';
import type { HQResourceReadings } from './useHQResourceSummaries';

let tree: renderer.ReactTestRenderer;
const open = jest.fn();
const text = (node: renderer.ReactTestInstance) =>
  node
    .findAllByType(Text)
    .map(n => n.props.children)
    .flat()
    .join(' ');
function mount(
  machine?: ResourceReport['machine'],
  failed = false,
  zh = false,
) {
  const readings: HQResourceReadings = {
    board: {
      value: {
        exists: true,
        updated_at: 1000,
        text: '## Current focus\nVerify compatibility before merging.',
      },
    },
    knowledge: {},
    usage: { value: { resource: { machine } }, failed },
  };
  act(() => {
    tree = renderer.create(
      <HQResourceCards
        data={demoHQWorkspace(zh)}
        readings={readings}
        pal={paletteFor('dark')}
        zh={zh}
        wide={false}
        width={390}
        onOpen={open}
      />,
    );
  });
  return tree.root.findAllByProps({ testID: 'hq-resource-board' })[0];
}
afterEach(() => {
  act(() => tree?.unmount());
  open.mockClear();
});

test('Board opens the Board sheet alongside Knowledge and Usage', () => {
  const board = mount();
  expect(text(board)).toContain('Verify compatibility before merging.');
  expect(text(board)).toContain('1 needs input');
  expect(board.props.accessibilityRole).toBe('button');
  expect(board.findAllByType(DisclosureChevron)).toHaveLength(1);
  for (const key of ['board', 'knowledge', 'usage']) {
    const card = tree.root
      .findAllByProps({ testID: 'hq-resource-' + key })
      .find(n => typeof n.props.onPress === 'function')!;
    act(() => card.props.onPress());
    expect(open).toHaveBeenLastCalledWith(key);
  }
});

test('HOB-001 Board card summarizes table-leading board without raw headers, opens on tap, shows on-hold count, and Usage shows quota note', () => {
  const data = demoHQWorkspace(false);
  const proto = data.matters.find(m => m.state === 'open')!;
  data.matters = [
    ...data.matters,
    {
      ...proto,
      id: 'held-1',
      title: 'Waiting on review',
      responsibility: { hold: { kind: 'external-wait' } },
    },
    {
      ...proto,
      id: 'held-2',
      title: 'Paused experiment',
      responsibility: { hold: { kind: 'paused' } },
    },
  ];
  const readings: HQResourceReadings = {
    board: {
      value: {
        exists: true,
        updated_at: data.overview.generated_at - 1800,
        text: [
          '# 态势板',
          '',
          '## ① 现状 — 在跑的 pane',
          '| pane | loc | 在做什么 | 谁派的 | 状态 | 等你定 |',
          '|---|---|---|---|---|---|',
          '| %18 | Gtmux HQ:0.0 | 舰队中控 | 用户启动 | Playbook v73 | |',
          '| %12 | gtmux:0.0 | 修复中 | 用户直派 | working | |',
          '| %7 | web:0.0 | 验收通过 | 用户直派 | idle | |',
        ].join('\n'),
      },
    },
    knowledge: {},
    usage: {
      value: {
        history: { today_out: 2_900_000, week_out: 16_900_000 },
        limits: {
          windows: [
            { label: '5h', pct_used: 16, reset_at: '2026-12-01T18:00:00Z', agent: 'codex' },
            { label: 'week', pct_used: 5, reset_at: '2026-12-08T00:00:00Z', agent: 'antigravity' },
          ],
        },
      },
    },
  };
  act(() => {
    tree = renderer.create(
      <HQResourceCards
        data={data}
        readings={readings}
        pal={paletteFor('dark')}
        zh={false}
        wide={false}
        width={390}
        onOpen={open}
      />,
    );
  });
  const board = tree.root.findAllByProps({ testID: 'hq-resource-board' })[0];
  const boardText = text(board);
  expect(boardText).not.toContain('pane loc');
  expect(boardText).not.toContain('在做什么');
  expect(boardText).toContain('3 tracked panes');
  expect(boardText).toContain('2 on hold');
  act(() => board.props.onPress());
  expect(open).toHaveBeenCalledWith('board');

  const usage = tree.root.findAllByProps({ testID: 'hq-resource-usage' })[0];
  const usageText = text(usage);
  expect(usageText).toContain('today 2.9M');
  expect(usageText).toContain('16%');
  expect(usageText).toContain('5%');
});

test.each([
  ['amber', ERRORED_COLOR],
  ['red', StatusColor.waiting],
] as const)(
  'SBP-003 machine %s warning renders in its own standalone banner separated from Board and Usage cards',
  (tier, color) => {
    const board = mount({ tier, warn_key: 'disk-low', disk_free_gb: 20 });
    // Decoupled: neither Board nor Usage token card contains the machine warning.
    expect(text(board)).not.toContain('Local resources');
    expect(board.findAllByProps({ testID: 'hq-resource-warning' })).toHaveLength(0);
    expect(board.props.accessibilityLabel).not.toContain('Local resources');

    const usage = tree.root.findAllByProps({ testID: 'hq-resource-usage' })[0];
    expect(text(usage)).not.toContain('disk getting low');

    // Standalone warning banner displays the machine alert and opens Usage on tap.
    const warning = tree.root.findAllByProps({ testID: 'hq-resource-warning' })[0];
    expect(text(warning)).toContain('Local resources · disk getting low · 20GB free');
    expect(warning.findByType(SIcon).props.color).toBe(color);
    act(() => warning.props.onPress());
    expect(open).toHaveBeenLastCalledWith('usage');
  },
);

test('a retained resource warning stays labelled as a previous reading after refresh failure', () => {
  const board = mount({ tier: 'red', warn_key: 'memory-critical' }, true, true);
  expect(text(board)).not.toContain('本机资源');
  const warning = tree.root.findAllByProps({ testID: 'hq-resource-warning' })[0];
  expect(text(warning)).toContain('本机资源 · 内存告急');
  expect(text(warning)).toContain('上次记录 · 刷新失败');
  expect(warning.props.accessibilityLabel).toContain('上次记录');
});

test.each([undefined, { disk_free_gb: 1, warn: 'unclassified message' }])(
  'missing or unwarned machine readings do not invent a warning or healthy verdict',
  machine => {
    const board = mount(machine);
    expect(
      tree.root.findAllByProps({ testID: 'hq-resource-warning' }),
    ).toHaveLength(0);
    expect(text(board)).not.toContain('Local resources');
    expect(text(board)).not.toContain('All clear');
  },
);

test('SBP-003 structured Board card shows Board-specific executive posture and freshness separately from machine alerts', () => {
  const data = demoHQWorkspace(false);
  const structuredWaiting: BoardStructured = {
    version: 1,
    freshness: {
      updated_at: data.overview.generated_at - 540,
      age_sec: 540,
      stale: false,
      bytes: 1200,
      lines: 30,
      oversize: false,
    },
    fleet: {
      total_live: 6,
      waiting: 2,
      working: 1,
      errored: 0,
      idle: 3,
      shell: 0,
      tracked_panes: 6,
      decisions: 3,
      open_proposals: 0,
      active_matters: 2,
      resource_tier: 'amber',
      resource_summary: 'Disk low',
      drift_untracked: 0,
      drift_gone: 0,
    },
    decisions: [
      { id: 'd1', number: 1, headline: 'First decision' },
      { id: 'd2', number: 2, headline: 'Second decision' },
      { id: 'd3', number: 3, headline: 'Third decision' },
    ],
    panes: [],
    handoffs: [
      {
        id: 'hg1',
        title: 'Today',
        entries: [
          { id: 'e1', headline: 'Shipped A' },
          { id: 'e2', headline: 'Shipped B' },
        ],
      },
    ],
    standing: [],
  };

  const readings: HQResourceReadings = {
    board: {
      value: {
        exists: true,
        updated_at: data.overview.generated_at - 540,
        text: '# Board',
        structured: structuredWaiting,
      },
    },
    knowledge: {},
    usage: { value: { resource: { machine: { tier: 'amber', warn_key: 'disk-low', disk_free_gb: 15 } } } },
  };

  act(() => {
    tree = renderer.create(
      <HQResourceCards
        data={data}
        readings={readings}
        pal={paletteFor('light')}
        zh={false}
        wide={false}
        width={390}
        onOpen={open}
      />,
    );
  });

  const board = tree.root.findAllByProps({ testID: 'hq-resource-board' })[0];
  const boardText = text(board);
  expect(boardText).toMatch(/3 waiting on you\s*[·\n]\s*1 active/);
  expect(boardText).toContain('Updated 9m ago · 2 recent handoffs');
  expect(boardText).not.toContain('Local resources');
  expect(
    boardCardExecutiveSummary(structuredWaiting, 'updated 9m ago', false),
  ).toEqual({
    value: '3 waiting on you · 1 active',
    note: 'Updated 9m ago · 2 recent handoffs',
  });
  expect(
    boardCardExecutiveSummary(structuredWaiting, '9m前更新', true),
  ).toEqual({
    value: '3 项待拍板 · 1 个运行中',
    note: '9m前更新 · 2 条近期交接',
  });

  // Quiet structured board shows tracked panes + All clear.
  const quietReadings: HQResourceReadings = {
    board: {
      value: {
        exists: true,
        updated_at: data.overview.generated_at - 120,
        text: '# Board',
        structured: {
          ...structuredWaiting,
          fleet: { ...structuredWaiting.fleet, waiting: 0, working: 0, decisions: 0, tracked_panes: 14 },
          decisions: [],
        },
      },
    },
    knowledge: {},
    usage: { value: {} },
  };
  act(() => {
    tree.update(
      <HQResourceCards
        data={data}
        readings={quietReadings}
        pal={paletteFor('light')}
        zh={false}
        wide={false}
        width={390}
        onOpen={open}
      />,
    );
  });
  const quietBoard = tree.root.findAllByProps({ testID: 'hq-resource-board' })[0];
  expect(text(quietBoard)).toMatch(/14 tracked panes\s*[·\n]\s*All clear/);
});
