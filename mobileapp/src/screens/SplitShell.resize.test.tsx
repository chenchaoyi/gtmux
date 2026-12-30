import AsyncStorage from '@react-native-async-storage/async-storage';
import {KeyBus} from '../keys/bus';
import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {BackHandler, Button as MockButton, StyleSheet, Text as MockText} from 'react-native';
import {NavigationContext} from '@react-navigation/native';
import {WorkspaceProvider} from '../state/WorkspaceContext';
import {
  shouldCommitEdgeBackGesture,
  shouldTriggerEdgeBackGesture,
  SplitShell,
} from './SplitShell';

let mockWide = false;
const mockAgent: any = {pane_id: '%1', session: 'work', window: '0', pane: '1', loc: 'work:0.1', agent: 'Codex', source: 'tmux'};
jest.mock('../ui/layout', () => ({
  ...jest.requireActual('../ui/layout'),
  useSizeClass: () => (mockWide ? 'regular' : 'compact'),
  sidebarWidth: () => 280,
  hqInspectorFits: () => false,
}));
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
  useApp: () => ({t: (x: string) => x, lang: 'en', pal: {bg: '#fff', fg2: '#222', fg3: '#666', surface: '#f5f5f5', divider: '#ddd', divLoud: '#ccc', rowSelected: '#eee'}}),
}));
jest.mock('./RadarPanel', () => ({
  RadarPanel: () => {
    const {select} = require('../state/WorkspaceContext').useWorkspace();
    return <MockButton title="Open" onPress={() => select({kind: 'pane', agent: mockAgent})} />;
  },
}));
jest.mock('./DetailScreen', () => ({
  DetailView: ({onBack}: any) => {
    const [draft, setDraft] = require('react').useState('initial');
    return (
      <>
        <MockText>{draft}</MockText>
        <MockButton title="Edit" onPress={() => setDraft('draft and reader state')} />
        <MockButton title="Back" onPress={onBack} />
      </>
    );
  },
}));
jest.mock('./HQScreen', () => ({HQView: () => null}));
jest.mock('./PaneBrowserScreen', () => ({PaneBrowserView: () => null}));
jest.mock('../ui/Icons', () => ({SidebarIcon: () => null}));

function Harness() {
  return (
    <WorkspaceProvider mode={mockWide ? 'regular' : 'compact'} navigate={jest.fn()} inlineSelection>
      <SplitShell />
    </WorkspaceProvider>
  );
}

beforeEach(() => {
  mockWide = false;
});

test('resizing keeps the mounted detail state and back/reopen remains usable', () => {
  let tree!: renderer.ReactTestRenderer;
  act(() => { tree = renderer.create(<Harness />); });
  const press = (title: string) => act(() => tree.root.findAllByType(MockButton).find(x => x.props.title === title)!.props.onPress());
  press('Open');
  press('Edit');
  mockWide = true;
  act(() => tree.update(<Harness />));
  expect(tree.root.findAllByType(MockText).some(x => x.props.children === 'draft and reader state')).toBe(true);
  mockWide = false;
  act(() => tree.update(<Harness />));
  expect(tree.root.findAllByType(MockText).some(x => x.props.children === 'draft and reader state')).toBe(true);
  press('Back');
  press('Open');
  expect(tree.root.findAllByType(MockText).some(x => x.props.children === 'draft and reader state')).toBe(true);
  act(() => tree.unmount());
});

test('folding after the wide workspace chooses its first session keeps that reader visible', () => {
  let tree!: renderer.ReactTestRenderer;
  act(() => { tree = renderer.create(<Harness />); });
  mockWide = true;
  act(() => tree.update(<Harness />));
  expect(tree.root.findAllByType(MockText).some(x => x.props.children === 'initial')).toBe(true);
  mockWide = false;
  act(() => tree.update(<Harness />));
  expect(StyleSheet.flatten(tree.root.findByProps({testID: 'workspace-reader'}).props.style).display).not.toBe('none');
  expect(StyleSheet.flatten(tree.root.findByProps({testID: 'workspace-list'}).props.style).display).toBe('none');
  act(() => tree.unmount());
});

test('returning to the compact list survives expanding and folding the workspace', () => {
  let tree!: renderer.ReactTestRenderer;
  act(() => { tree = renderer.create(<Harness />); });
  const press = (title: string) => act(() => tree.root.findAllByType(MockButton).find(x => x.props.title === title)!.props.onPress());
  press('Open');
  press('Back');
  expect(StyleSheet.flatten(tree.root.findByProps({testID: 'workspace-list'}).props.style).display).not.toBe('none');
  mockWide = true;
  act(() => tree.update(<Harness />));
  mockWide = false;
  act(() => tree.update(<Harness />));
  expect(StyleSheet.flatten(tree.root.findByProps({testID: 'workspace-list'}).props.style).display).not.toBe('none');
  expect(StyleSheet.flatten(tree.root.findByProps({testID: 'workspace-reader'}).props.style).display).toBe('none');
  act(() => tree.unmount());
});

test('a hidden workspace does not consume Android back on another stack page', () => {
  let listener: (() => boolean) | undefined;
  const subscription = jest.spyOn(BackHandler, 'addEventListener').mockImplementation((_event, callback) => {
    listener = callback as () => boolean;
    return {remove: jest.fn()};
  });
  const navigation = {navigate: jest.fn(), push: jest.fn(), isFocused: () => false};
  let tree!: renderer.ReactTestRenderer;
  act(() => { tree = renderer.create(<NavigationContext.Provider value={navigation as any}><Harness /></NavigationContext.Provider>); });
  act(() => tree.root.findAllByType(MockButton).find(x => x.props.title === 'Open')!.props.onPress());
  expect(listener?.()).toBe(false);
  act(() => tree.unmount());
  subscription.mockRestore();
});

test('MSB-001 shouldUseInlineSplitShell uses native stack on single-screen phones and inline SplitShell on iPad, foldables, and regular windows', () => {
  const {shouldUseInlineSplitShell} = require('../ui/layout');
  expect(shouldUseInlineSplitShell({sizeClass: 'compact', isPad: false, hingeAvailable: false})).toBe(false);
  expect(shouldUseInlineSplitShell({sizeClass: 'compact', isPad: true, hingeAvailable: false})).toBe(true);
  expect(shouldUseInlineSplitShell({sizeClass: 'compact', isPad: false, hingeAvailable: true})).toBe(true);
  expect(shouldUseInlineSplitShell({sizeClass: 'regular', isPad: false, hingeAvailable: false})).toBe(true);
});

test('MSB-002 compact SplitShell supports left-edge swipe-back without hijacking mid-screen gestures', () => {
  expect(shouldTriggerEdgeBackGesture(12, 24, 4, true)).toBe(true);
  expect(shouldTriggerEdgeBackGesture(80, 40, 2, true)).toBe(false);
  expect(shouldTriggerEdgeBackGesture(10, 24, 24, true)).toBe(false);
  expect(shouldTriggerEdgeBackGesture(10, 24, 2, false)).toBe(false);
  expect(shouldCommitEdgeBackGesture(70, 0.1)).toBe(true);
  expect(shouldCommitEdgeBackGesture(32, 0.6)).toBe(true);
  expect(shouldCommitEdgeBackGesture(20, 0.1)).toBe(false);
});

test('DES-001 negotiate compact back using real touch history before responder grant', () => {
  let tree!: renderer.ReactTestRenderer;
  act(() => {tree = renderer.create(<Harness />);});
  try {
    act(() => tree.root.findAllByType(MockButton).find(x => x.props.title === 'Open')!.props.onPress());
    const reader = tree.root.findByProps({testID: 'workspace-reader'}).props;
    const list = () => StyleSheet.flatten(tree.root.findByProps({testID: 'workspace-list'}).props.style);
    expect(list().display).toBe('none');

    // React Native sets x0 only after negotiation. Drive capture and bubble
    // with native coordinates instead of constructing a post-grant state.
    function event(start: number, dx: number, time: number, count = 1) {
      const pageX = start + dx;
      return {
        nativeEvent: {pageX, pageY: 200, touches: Array.from({length: count}, () => ({pageX}))},
        touchHistory: {
          numberActiveTouches: count, indexOfSingleActiveTouch: 0, mostRecentTimeStamp: time,
          touchBank: [{touchActive: true, startPageX: start, startPageY: 200, startTimeStamp: 1,
            previousPageX: start, previousPageY: 200, previousTimeStamp: 1,
            currentPageX: pageX, currentPageY: 200, currentTimeStamp: time}],
        },
      };
    }
    function claim(start: number, secondFinger = false) {
      reader.onStartShouldSetResponderCapture(event(start, 0, 1));
      if (secondFinger) reader.onStartShouldSetResponderCapture(event(start, 0, 2, 2));
      const move = event(start, 36, 3);
      reader.onMoveShouldSetResponderCapture(move);
      return reader.onMoveShouldSetResponder(move);
    }
    expect(claim(120)).toBe(false);
    expect(claim(12, true)).toBe(false);
    expect(claim(12)).toBe(true);
    act(() => {
      reader.onResponderGrant(event(12, 36, 3));
      reader.onResponderMove(event(48, 80, 4));
      reader.onResponderRelease(event(48, 80, 5));
    });
    expect(list().display).not.toBe('none');
  } finally {
    act(() => tree.unmount());
  }
});

test('HSE-006 sidebar hydration respects a newer tablet choice', async () => {
  mockWide = true;
  let restore!: (value: string) => void;
  const stored = jest.spyOn(AsyncStorage, 'getItem').mockImplementationOnce(() => new Promise(resolve => {restore = resolve;}));
  let tree!: renderer.ReactTestRenderer;
  try {
    await act(async () => {tree = renderer.create(<Harness />);});
    act(() => {KeyBus.emit('sidebar.toggle');});
    expect(tree.root.findAllByProps({testID: 'workspace-list'})).toHaveLength(0);
    act(() => {KeyBus.emit('sidebar.toggle');});
    await act(async () => {restore('1');});
    expect(tree.root.findAllByProps({testID: 'workspace-list'}).length).toBeGreaterThan(0);
  } finally {
    stored.mockRestore();
    act(() => tree?.unmount());
  }
});
