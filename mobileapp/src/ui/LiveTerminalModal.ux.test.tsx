import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {LiveTerminalModal} from './LiveTerminalModal';
import {KnowledgeSheet} from '../screens/KnowledgeSheet';
import {HQMatterSheet} from '../screens/HQMatterSheet';
import {paletteFor} from './theme';
import type {GtmuxClient} from '../api/client';

jest.mock('./NativeTerm', () => {
  const ReactActual = require('react');
  const {Text} = require('react-native');
  return {
    TERM_BG: '#17171a',
    NativeTerm: ({text}: {text: string}) => ReactActual.createElement(Text, {testID: 'mock-native-term'}, text),
  };
});

const mockMatterClient = {
  base: 'https://synthetic.invalid',
  hqMatter: jest.fn(async () => ({
    matter: {
      id: 'm1',
      title: 'Synthetic matter',
      status: 'active',
      updated_at: 100,
      participants: [],
      decisions: [],
      refs: [],
    },
    messages: [],
    warnings: [],
    timeline: [],
    relays: [],
  })),
};
const mockAgentsValue = {
  client: mockMatterClient,
  agents: [],
  conn: 'connected',
  demo: false,
  isGuest: false,
};
const mockWorkspaceValue = {select: jest.fn()};

jest.mock('../state/AgentsContext', () => ({
  useAgents: () => mockAgentsValue,
}));

jest.mock('../state/WorkspaceContext', () => ({
  useWorkspace: () => mockWorkspaceValue,
}));

test('WMU-003 LiveTerminalModal resets stale buffer across target switches and surfaces stale refresh retry; modal sheets wrap SafeAreaView', async () => {
  let failNext = false;
  const paneA = jest.fn(async () => {
    if (failNext) throw new Error('offline');
    return {id: '%1', text: 'pane-A-output', cols: 80};
  });
  const paneB = jest.fn(async () => ({id: '%2', text: 'pane-B-output', cols: 100}));
  const clientA = {pane: paneA} as unknown as GtmuxClient;
  const clientB = {pane: paneB} as unknown as GtmuxClient;
  const pal = paletteFor('dark');
  let tree!: renderer.ReactTestRenderer;

  await act(async () => {
    tree = renderer.create(
      <LiveTerminalModal
        visible
        paneId="%1"
        title="Pane A"
        client={clientA}
        canInput={false}
        pal={pal}
        lang="en"
        onClose={() => {}}
      />,
    );
  });
  expect(tree.root.findByProps({testID: 'mock-native-term'}).props.children).toBe('pane-A-output');

  // When a refresh fails while holding previous output, surface non-blocking Retry banner.
  failNext = true;
  await act(async () => {
    tree.root.findByProps({testID: 'live-terminal-refresh'}).props.onPress();
  });
  expect(tree.root.findByProps({testID: 'live-terminal-stale-error'})).toBeTruthy();
  expect(tree.root.findByProps({testID: 'live-terminal-retry'})).toBeTruthy();

  // Switching target/server resets prior pane buffer and stale error state cleanly.
  failNext = false;
  await act(async () => {
    tree.update(
      <LiveTerminalModal
        visible
        paneId="%2"
        title="Pane B"
        client={clientB}
        canInput={false}
        pal={pal}
        lang="en"
        onClose={() => {}}
      />,
    );
  });
  expect(tree.root.findByProps({testID: 'mock-native-term'}).props.children).toBe('pane-B-output');
  expect(tree.root.findAllByProps({testID: 'live-terminal-stale-error'})).toHaveLength(0);
  act(() => tree.unmount());

  // KnowledgeSheet and HQMatterSheet modals both wrap content in SafeAreaView.
  let ksTree!: renderer.ReactTestRenderer;
  await act(async () => {
    ksTree = renderer.create(
      <KnowledgeSheet
        visible
        index={{entries: [], topics: [], promotions: {pending: 0}, candidates: {pending: 0}}}
        nowSecs={1000}
        pal={pal}
        zh={false}
        onClose={() => {}}
        loadEntry={jest.fn(async () => ({id: 'a', topic: 'pitfalls', title: 'A', body: '', source: '', at: 1}))}
        act={jest.fn(async () => ({ok: true as const}))}
      />,
    );
  });
  expect(ksTree.root.findByProps({testID: 'knowledge-sheet-safe-area'})).toBeTruthy();
  act(() => ksTree.unmount());

  let hmTree!: renderer.ReactTestRenderer;
  await act(async () => {
    hmTree = renderer.create(
      <HQMatterSheet id="m1" pal={pal} zh={false} onClose={() => {}} onTalk={() => {}} />,
    );
  });
  expect(hmTree.root.findByProps({testID: 'hq-matter-sheet-safe-area'})).toBeTruthy();
  act(() => hmTree.unmount());
});
