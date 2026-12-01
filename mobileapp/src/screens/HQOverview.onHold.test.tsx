import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {Text, TouchableOpacity} from 'react-native';
import {HQOverview} from './HQOverview';
import {matterStatus, workspaceCounts} from './hqWorkspaceModel';
import {demoHQWorkspace} from '../ui/demoHQWorkspace';
import {paletteFor} from '../ui/theme';
import type {HQMatter} from '../api/hqWorkspace';

const textOf = (tree: renderer.ReactTestRenderer) =>
  tree.root.findAllByType(Text).map(n => [n.props.children].flat(Infinity).join('')).join(' | ');

test('HCS-004 Mobile HQOverview and workspaceCounts separate active Following from default-collapsed On hold', () => {
  const data = demoHQWorkspace(true);
  const activeMatter: HQMatter = {
    id: 'active-1',
    title: 'Active hook error fix',
    state: 'open',
    updated_at: data.overview.generated_at - 60,
    revision: 2,
    participants: [],
  };
  const externalHeld: HQMatter = {
    id: 'held-ext-1',
    title: 'Historical Antigravity icon',
    state: 'open',
    updated_at: data.overview.generated_at - 3600,
    revision: 5,
    participants: [],
    responsibility: {
      hold: {kind: 'external', condition: 'Waiting for device check', next_check: data.overview.generated_at + 7200, extensions: 2},
    },
  };
  const pausedHeld: HQMatter = {
    id: 'held-paused-1',
    title: 'Deferred MRN migration',
    state: 'open',
    updated_at: data.overview.generated_at - 7200,
    revision: 1,
    participants: [],
    responsibility: {
      hold: {kind: 'paused', condition: 'Paused by user'},
    },
  };

  data.matters = [activeMatter, externalHeld, pausedHeld];
  data.overview.needs_input = [];
  data.overview.human_input = [];
  data.overview.awaiting_hq = [];
  data.overview.following = [{matter_id: 'active-1'}];
  data.overview.on_hold = [{matter_id: 'held-ext-1'}, {matter_id: 'held-paused-1'}];
  data.overview.recent = [];

  const counts = workspaceCounts(data);
  expect(counts.following).toBe(1);
  expect(counts.onHold).toBe(2);
  expect(matterStatus(externalHeld, true)).toBe('等待外部');
  expect(matterStatus(externalHeld, false)).toBe('Waiting externally');
  expect(matterStatus(pausedHeld, true)).toBe('已暂缓');
  expect(matterStatus(pausedHeld, false)).toBe('Paused');

  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <HQOverview data={data} pal={paletteFor('light')} zh onMatter={jest.fn()} />,
    );
  });

  // Active matter is visible under Following; held matters are hidden behind collapsed On hold toggle.
  const collapsed = textOf(tree);
  expect(collapsed).toContain('Active hook error fix');
  expect(collapsed).toContain('等待与暂缓');
  expect(collapsed).toContain('2 项等待外部或已暂缓');
  expect(collapsed).not.toContain('Historical Antigravity icon');
  expect(collapsed).not.toContain('Deferred MRN migration');

  const toggle = tree.root.findAllByType(TouchableOpacity).find(n => n.props.testID === 'hq-overview-toggle-on-hold')!;
  expect(toggle).toBeDefined();
  expect(toggle.props.accessibilityState.expanded).toBe(false);

  act(() => toggle.props.onPress());
  const expanded = textOf(tree);
  expect(expanded).toContain('Historical Antigravity icon');
  expect(expanded).toContain('Deferred MRN migration');

  act(() => tree.unmount());
});
