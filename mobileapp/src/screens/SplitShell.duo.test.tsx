import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {Button as MockButton, StyleSheet, View as MockView} from 'react-native';
import {WindowMetricsProvider} from '../ui/windowMetrics';
import {HingeProvider} from '../duo/HingeContext';
import {HingeState, UNAVAILABLE_HINGE_STATE} from '../duo/posture';
import {WorkspaceProvider} from '../state/WorkspaceContext';
import {SplitShell} from './SplitShell';

const mockAgent: any = {pane_id: '%1', session: 'work', window: '0', pane: '1', loc: 'work:0.1', agent: 'Codex', source: 'tmux'};

jest.mock('../state/AgentsContext', () => ({
  useAgents: () => ({
    agents: [mockAgent],
    read: {hasValue: true, refreshing: false, error: null},
    conn: 'live',
    isGuest: false,
    shareStale: false,
    refresh: jest.fn(),
  }),
}));
jest.mock('../state/AppContext', () => ({
  useApp: () => ({
    t: (x: string) => x,
    lang: 'en',
    pal: {bg: '#fff', fg2: '#222', fg3: '#666', surface: '#f5f5f5', divider: '#ddd', divLoud: '#ccc', rowSelected: '#eee'},
  }),
}));
jest.mock('./RadarPanel', () => ({
  RadarPanel: () => <MockView testID="mock-radar-panel" />,
}));
jest.mock('./DetailScreen', () => ({
  DetailView: ({onDuoWorkbenchChange}: any) => (
    <>
      <MockButton title="EnterDuo" onPress={() => onDuoWorkbenchChange?.(true)} />
      <MockButton title="ExitDuo" onPress={() => onDuoWorkbenchChange?.(false)} />
    </>
  ),
}));
jest.mock('./HQScreen', () => ({HQView: () => null}));
jest.mock('./PaneBrowserScreen', () => ({PaneBrowserView: () => null}));
jest.mock('../ui/Icons', () => ({SidebarIcon: () => null}));

function Harness({hinge}: {hinge: HingeState}) {
  return (
    <WindowMetricsProvider>
      <HingeProvider override={hinge}>
        <WorkspaceProvider mode="regular" navigate={jest.fn()} inlineSelection>
          <SplitShell />
        </WorkspaceProvider>
      </HingeProvider>
    </WindowMetricsProvider>
  );
}

test('SplitShell keeps standard 280pt sidebar on non-foldable 951x669 canvas and aligns to crease on flat-landscape Duo', () => {
  let tree!: renderer.ReactTestRenderer;
  act(() => { tree = renderer.create(<Harness hinge={UNAVAILABLE_HINGE_STATE} />); });
  act(() => {
    tree.root.findAllByType(MockView).find(n => n.props.testID === 'window-metrics-root')!.props.onLayout({
      nativeEvent: {layout: {x: 0, y: 0, width: 951, height: 669}},
    });
  });

  // Ordinary iPad/tablet at 951x669: standard 280pt sidebar, no Duo crease gutter.
  expect(StyleSheet.flatten(tree.root.findByProps({testID: 'workspace-list'}).props.style).width).toBe(280);
  expect(tree.root.findAllByProps({testID: 'duo-split-crease-gutter'})).toHaveLength(0);

  // Unfolded iPhone Duo at 951x669: sidebar aligns to physical center crease (468pt + 16pt gutter).
  act(() => { tree.update(<Harness hinge={{available: true, status: 'fullyOpen', angle: Math.PI}} />); });
  expect(StyleSheet.flatten(tree.root.findByProps({testID: 'workspace-list'}).props.style).width).toBe(468);
  expect(StyleSheet.flatten(tree.root.findByProps({testID: 'duo-split-crease-gutter'}).props.style).width).toBe(16);

  // Entering Dual-Screen Workbench hides sidebar cleanly; exiting restores crease-aligned sidebar.
  act(() => tree.root.findAllByType(MockButton).find(b => b.props.title === 'EnterDuo')!.props.onPress());
  expect(tree.root.findAllByProps({testID: 'workspace-list'})).toHaveLength(0);
  expect(tree.root.findAllByProps({testID: 'duo-split-crease-gutter'})).toHaveLength(0);

  act(() => tree.root.findAllByType(MockButton).find(b => b.props.title === 'ExitDuo')!.props.onPress());
  expect(StyleSheet.flatten(tree.root.findByProps({testID: 'workspace-list'}).props.style).width).toBe(468);
  expect(StyleSheet.flatten(tree.root.findByProps({testID: 'duo-split-crease-gutter'}).props.style).width).toBe(16);
  act(() => tree.unmount());
});
