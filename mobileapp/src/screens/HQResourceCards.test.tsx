import React from 'react';
import renderer, { act } from 'react-test-renderer';
import { Text } from 'react-native';
import type { ResourceReport } from '../api/client';
import { demoHQWorkspace } from '../ui/demoHQWorkspace';
import { DisclosureChevron } from '../ui/DisclosureChevron';
import { SIcon } from '../ui/SettingsIcons';
import { ERRORED_COLOR, StatusColor, paletteFor } from '../ui/theme';
import { HQResourceCards } from './HQResourceCards';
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
  'machine %s warning is visible in Board rather than the token card',
  (tier, color) => {
    const board = mount({ tier, warn_key: 'disk-low', disk_free_gb: 20 });
    expect(text(board)).toContain(
      'Local resources · disk getting low · 20GB free',
    );
    const warning = board.findAllByProps({ testID: 'hq-resource-warning' })[0];
    expect(warning.findByType(SIcon).props.color).toBe(color);
    expect(board.props.accessibilityLabel).toContain('Local resources');
    const usage = tree.root.findAllByProps({ testID: 'hq-resource-usage' })[0];
    expect(text(usage)).not.toContain('disk getting low');
  },
);

test('a retained resource warning stays labelled as a previous reading after refresh failure', () => {
  const board = mount({ tier: 'red', warn_key: 'memory-critical' }, true, true);
  const warning = board.findAllByProps({ testID: 'hq-resource-warning' })[0];
  expect(text(warning)).toContain('本机资源 · 内存告急');
  expect(text(warning)).toContain('上次记录 · 刷新失败');
  expect(board.props.accessibilityLabel).toContain('上次记录');
});

test.each([undefined, { disk_free_gb: 1, warn: 'unclassified message' }])(
  'missing or unwarned machine readings do not invent a warning or healthy verdict',
  machine => {
    const board = mount(machine);
    expect(
      board.findAllByProps({ testID: 'hq-resource-warning' }),
    ).toHaveLength(0);
    expect(text(board)).not.toContain('Local resources');
    expect(text(board)).not.toContain('All clear');
  },
);
