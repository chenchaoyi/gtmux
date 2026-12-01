import React from 'react';
import {Alert, StyleSheet, TouchableOpacity} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import AsyncStorage from '@react-native-async-storage/async-storage';
import {DetailView} from './DetailScreen';
import {useApp} from '../state/AppContext';
import {useAgents} from '../state/AgentsContext';
import {paletteFor} from '../ui/theme';
import {toAgent} from '../api/types';
import {SessionDisplayMenu} from '../ui/SessionDisplayMenu';
import {SessionToolsMenu} from '../ui/SessionToolsMenu';
import {HistoryModal} from '../ui/HistoryModal';
import {clearScopeHistory, emptyStore, pushHistory} from '../state/history';
import {
  TERMINAL_LAYOUT_KEY,
  DIFF_WRAP_KEY,
  restoreTerminalLayout,
  restoreDiffWrap,
} from '../ui/fontSettings';
import {TestIds} from '../constants/testIds';

jest.mock('../state/AppContext', () => ({useApp: jest.fn()}));
jest.mock('../state/AgentsContext', () => ({
  useAgents: jest.fn(),
  useAgentsOptional: jest.fn(),
}));
jest.mock('../ui/ChatView', () => ({ChatView: () => null}));
jest.mock('../trace/TraceModal', () => ({TraceModal: () => null}));

let tree: renderer.ReactTestRenderer | undefined;
const storage = new Map<string, string>();

beforeEach(() => {
  jest.useFakeTimers();
  jest.clearAllMocks();
  storage.clear();
  jest.spyOn(AsyncStorage, 'getItem').mockImplementation(async (k: string) => storage.get(k) ?? null);
  jest.spyOn(AsyncStorage, 'setItem').mockImplementation(async (k: string, v: string) => {
    storage.set(k, v);
  });
});

afterEach(() => {
  if (tree) {
    act(() => tree!.unmount());
    tree = undefined;
  }
  jest.clearAllTimers();
  jest.useRealTimers();
  jest.restoreAllMocks();
});

test('SPP-005 display persistence helpers and DesktopConversationView controls + DetailScreen detached-HEAD diff & light fullscreen + HistoryModal scoped clear', async () => {
  // 1. Storage helpers for terminal layout and diff wrap.
  expect(restoreTerminalLayout(null)).toBe('fit');
  expect(restoreTerminalLayout('original')).toBe('original');
  expect(restoreDiffWrap(null)).toBe(true);
  expect(restoreDiffWrap('0')).toBe(false);
  expect(restoreDiffWrap('1')).toBe(true);

  const light = paletteFor('light');
  (useApp as jest.Mock).mockReturnValue({
    pal: light,
    lang: 'en',
    fontPref: 'auto',
    defaultDetailMode: 'chat',
    returnSends: false,
  });

  // 2. DesktopConversationView exposes SessionDisplayMenu and Fullscreen toggle.
  const desktopClient = {
    base: 'https://synthetic.invalid',
    desktopTranscript: jest.fn().mockResolvedValue({turns: [], dropped: 0, etag: 'e1'}),
  };
  const desktopAgent = toAgent({
    agent: 'Codex',
    source: 'native',
    client: 'chatgpt_desktop',
    session_id: 'desk-1',
    status: 'idle',
    task: 'Desktop session',
  });
  (useAgents as jest.Mock).mockReturnValue({
    client: desktopClient,
    agents: [desktopAgent],
    conn: 'live',
    isGuest: false,
    inputPanes: [],
  });
  await act(async () => {
    tree = renderer.create(<DetailView agent={desktopAgent} />);
  });
  expect(tree!.root.findAllByType(SessionDisplayMenu)).toHaveLength(1);
  const deskFsBtn = tree!.root.findByProps({testID: TestIds.detail.fullscreen});
  act(() => deskFsBtn.props.onPress());
  expect(tree!.root.findByProps({testID: TestIds.detail.fsExit})).toBeTruthy();
  act(() => tree!.unmount());
  tree = undefined;

  // 3. DetailScreen: detached-HEAD tmux pane (no branch) still exposes Diff,
  //    terminalLayout persists to AsyncStorage, and light Chat fullscreen uses pal.surface.
  await AsyncStorage.setItem(TERMINAL_LAYOUT_KEY, 'original');
  const paneClient = {
    base: 'https://synthetic.invalid',
    transcript: jest.fn().mockResolvedValue({turns: [], dropped: 0, etag: 'e1'}),
    pane: jest.fn().mockResolvedValue({text: '', cols: 80}),
    options: jest.fn().mockResolvedValue([]),
    panes: jest.fn().mockResolvedValue([]),
    tasks: jest.fn().mockResolvedValue([]),
    theme: jest.fn().mockResolvedValue(undefined),
    sendResult: jest.fn(),
  };
  const detachedAgent = toAgent({
    pane_id: '%7',
    source: 'tmux',
    agent: 'Claude Code',
    session_id: 's1',
    status: 'idle',
    branch: '',
  });
  (useAgents as jest.Mock).mockReturnValue({
    client: paneClient,
    agents: [detachedAgent],
    conn: 'live',
    isGuest: false,
    inputPanes: ['%7'],
  });
  await act(async () => {
    tree = renderer.create(<DetailView agent={detachedAgent} initialMode="chat" />);
  });
  const toolsMenu = tree!.root.findByType(SessionToolsMenu);
  expect(typeof toolsMenu.props.onDiff).toBe('function');
  const displayMenu = tree!.root.findByType(SessionDisplayMenu);
  expect(displayMenu.props.layout).toBe('original');
  await act(async () => displayMenu.props.onLayoutChange('fit'));
  expect(await AsyncStorage.getItem(TERMINAL_LAYOUT_KEY)).toBe('fit');

  // Enter light Chat fullscreen and verify floating chrome uses light palette surface.
  act(() => tree!.root.findByProps({testID: TestIds.detail.fullscreen}).props.onPress());
  const fsExit = tree!.root
    .findAllByType(TouchableOpacity)
    .find(n => n.props.testID === TestIds.detail.fsExit)!;
  expect(StyleSheet.flatten(fsExit.props.style).backgroundColor).toBe(light.surface);
  expect(tree!.root.findByType(SessionToolsMenu).props.pal).toBe(light);
  act(() => tree!.unmount());
  tree = undefined;

  // 4. HistoryModal clear offers scoped clear vs all projects, and clearScopeHistory preserves other projects.
  let store = pushHistory(emptyStore(), 'proj-a', 'cmd-a', 1);
  store = pushHistory(store, 'proj-b', 'cmd-b', 2);
  const clearedA = clearScopeHistory(store, 'proj-a');
  expect(clearedA.scopes['proj-a']).toBeUndefined();
  expect(clearedA.scopes['proj-b']?.list).toEqual(['cmd-b']);
  expect(clearedA.recent).toEqual(['cmd-b']);

  const alertSpy = jest.spyOn(Alert, 'alert').mockImplementation(() => {});
  const onClearScope = jest.fn();
  const onClearAll = jest.fn();
  act(() => {
    tree = renderer.create(
      <HistoryModal
        visible
        history={['cmd-a']}
        pal={light}
        lang="en"
        scopeLabel="proj-a"
        onPick={() => {}}
        onDelete={() => {}}
        onClearScope={onClearScope}
        onClear={onClearAll}
        onClose={() => {}}
      />,
    );
  });
  act(() => tree!.root.findByProps({testID: 'history-clear'}).props.onPress());
  expect(alertSpy).toHaveBeenCalledTimes(1);
  const buttons = alertSpy.mock.calls[0][2] as Array<{text?: string; onPress?: () => void}>;
  expect(buttons.map(b => b.text)).toEqual([
    'Clear this project',
    'Clear all projects',
    'Cancel',
  ]);
  buttons[0].onPress?.();
  expect(onClearScope).toHaveBeenCalledTimes(1);
  expect(onClearAll).not.toHaveBeenCalled();
  expect(DIFF_WRAP_KEY).toBe('detail.diffWrap');
});
