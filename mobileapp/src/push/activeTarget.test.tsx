import React from 'react';
import renderer, {act} from 'react-test-renderer';
import type {Agent} from '../api/types';
import type {Selection} from '../state/WorkspaceContext';
import {visibleNotificationPane} from './activeTarget';

const mockSetActiveNotificationTarget = jest.fn();
let mockWorkspaceState: {
  select: jest.Mock;
  selection: Selection | null;
  inlineReaderVisible: boolean;
} = {
  select: jest.fn(),
  selection: null,
  inlineReaderVisible: false,
};
let mockAppState = {
  mac: {url: 'https://studio.example', token: 'tok', name: 'Studio', macName: 'Studio Mac', serverId: 'srv-studio'},
  activeUrl: 'https://studio.example',
  lang: 'en',
};

jest.mock('../push', () => ({
  setActiveNotificationTarget: (...args: unknown[]) => mockSetActiveNotificationTarget(...args),
  setupPush: jest.fn(async () => () => {}),
}));
jest.mock('../state/AgentsContext', () => ({
  AgentsProvider: ({children}: {children: React.ReactNode}) => children,
  useAgents: () => ({agents: []}),
}));
jest.mock('../state/AppContext', () => ({
  AppProvider: ({children}: {children: React.ReactNode}) => children,
  useApp: () => mockAppState,
}));
jest.mock('../state/WorkspaceContext', () => ({
  WorkspaceProvider: ({children}: {children: React.ReactNode}) => children,
  sizeClassTransitionAction: () => ({kind: 'noop'}),
  useWorkspace: () => mockWorkspaceState,
}));

import {WorkspacePushConsumer} from '../../App';

const paneAgent = {
  pane_id: '%12',
  session: 'work',
  window: '0',
  pane: '0',
  loc: 'work:0.0',
  agent: 'Claude Code',
  status: 'waiting',
  task: '',
  latest: true,
  activity: false,
  source: 'tmux',
} as Agent;

const nativeAgent = {
  ...paneAgent,
  pane_id: '',
  session_id: 'native-sess-42',
  source: 'native',
} as Agent;

const hqAgent = {
  ...paneAgent,
  pane_id: '%99',
  role: 'supervisor',
  agent: 'HQ',
} as Agent;

function makeNavRef(initial?: {name: string; params?: Record<string, unknown>}) {
  let ready = Boolean(initial);
  let route = initial;
  const listeners: Record<string, Set<() => void>> = {ready: new Set(), state: new Set()};
  return {
    isReady: () => ready,
    getCurrentRoute: () => route,
    addListener: (event: string, cb: () => void) => {
      if (!listeners[event]) listeners[event] = new Set();
      listeners[event].add(cb);
      return () => listeners[event].delete(cb);
    },
    setRoute: (next?: {name: string; params?: Record<string, unknown>}) => {
      ready = Boolean(next);
      route = next;
      listeners.state.forEach(cb => cb());
    },
  };
}

beforeEach(() => {
  mockSetActiveNotificationTarget.mockClear();
  mockWorkspaceState = {
    select: jest.fn(),
    selection: {kind: 'pane', agent: paneAgent},
    inlineReaderVisible: false,
  };
});

test('visibleNotificationPane gates active suppression on actual route and SplitShell reader visibility', () => {
  // Compact phone stack: Radar list never suppresses, even when a stale selection exists.
  expect(
    visibleNotificationPane({
      routeName: 'Radar',
      inlineSplit: false,
      inlineReaderVisible: false,
      selection: {kind: 'pane', agent: paneAgent},
    }),
  ).toBe('');

  // Compact phone stack: Detail and HQ routes suppress only the visible pane/session.
  expect(
    visibleNotificationPane({
      routeName: 'Detail',
      routeParams: {agent: nativeAgent},
      inlineSplit: false,
      inlineReaderVisible: false,
      selection: {kind: 'pane', agent: paneAgent},
    }),
  ).toBe('native-sess-42');
  expect(
    visibleNotificationPane({
      routeName: 'HQ',
      routeParams: {agent: hqAgent},
      inlineSplit: false,
      inlineReaderVisible: false,
      selection: {kind: 'hq', agent: hqAgent},
    }),
  ).toBe('%99');

  // SplitShell compact showList=true hides reader -> must NOT suppress.
  expect(
    visibleNotificationPane({
      routeName: 'Radar',
      inlineSplit: true,
      inlineReaderVisible: false,
      selection: {kind: 'pane', agent: paneAgent},
    }),
  ).toBe('');

  // SplitShell with reader visible on Radar suppresses active pane or HQ.
  expect(
    visibleNotificationPane({
      routeName: 'Radar',
      inlineSplit: true,
      inlineReaderVisible: true,
      selection: {kind: 'pane', agent: paneAgent},
    }),
  ).toBe('%12');
  expect(
    visibleNotificationPane({
      routeName: 'Radar',
      inlineSplit: true,
      inlineReaderVisible: true,
      selection: {kind: 'hq', agent: hqAgent},
    }),
  ).toBe('%99');

  // Secondary/overlay stack screens never suppress notifications.
  for (const overlay of ['Settings', 'Servers', 'ManageMac', 'Panes', 'Route', 'AccessHistory', 'Diag', undefined]) {
    expect(
      visibleNotificationPane({
        routeName: overlay,
        inlineSplit: true,
        inlineReaderVisible: true,
        selection: {kind: 'pane', agent: paneAgent},
      }),
    ).toBe('');
  }
});

test('WorkspacePushConsumer clears foreground suppression on Radar list and Settings and restores it on visible Detail/SplitShell', async () => {
  const navRef = makeNavRef({name: 'Radar'});
  const handoff = {pending: null, request: jest.fn(), take: jest.fn(() => false)};

  // Compact phone on Radar with a prior selection: must clear suppression (not report %12).
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<WorkspacePushConsumer navRef={navRef} handoff={handoff} inlineSplit={false} />);
  });
  expect(mockSetActiveNotificationTarget).toHaveBeenLastCalledWith('', '', '');

  // Navigating into Detail makes %12 visible -> report active target.
  await act(async () => {
    navRef.setRoute({name: 'Detail', params: {agent: paneAgent}});
  });
  expect(mockSetActiveNotificationTarget).toHaveBeenLastCalledWith('srv-studio', 'Studio Mac', '%12');

  // Navigating to Settings covers the reader -> clear active target.
  await act(async () => {
    navRef.setRoute({name: 'Settings'});
  });
  expect(mockSetActiveNotificationTarget).toHaveBeenLastCalledWith('', '', '');

  // Inline SplitShell on Radar with showList=true (inlineReaderVisible=false) -> still cleared.
  mockWorkspaceState = {...mockWorkspaceState, inlineReaderVisible: false};
  await act(async () => {
    navRef.setRoute({name: 'Radar'});
    tree.update(<WorkspacePushConsumer navRef={navRef} handoff={handoff} inlineSplit={true} />);
  });
  expect(mockSetActiveNotificationTarget).toHaveBeenLastCalledWith('', '', '');

  // Inline SplitShell shows reader (inlineReaderVisible=true) -> report active target.
  mockWorkspaceState = {...mockWorkspaceState, inlineReaderVisible: true};
  await act(async () => {
    tree.update(<WorkspacePushConsumer navRef={navRef} handoff={handoff} inlineSplit={true} />);
  });
  expect(mockSetActiveNotificationTarget).toHaveBeenLastCalledWith('srv-studio', 'Studio Mac', '%12');

  // Opening ManageMac over SplitShell clears suppression again.
  await act(async () => {
    navRef.setRoute({name: 'ManageMac'});
  });
  expect(mockSetActiveNotificationTarget).toHaveBeenLastCalledWith('', '', '');

  await act(async () => {
    tree.unmount();
  });
  expect(mockSetActiveNotificationTarget).toHaveBeenLastCalledWith('', '', '');
});
