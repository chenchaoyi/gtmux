import React from 'react';
import {Alert, Platform, Text, TouchableOpacity} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {paletteFor} from '../ui/theme';
import type {Agent} from '../api/types';
import {GtmuxClient} from '../api/client';
import type {TerminalKeyController} from '../ui/terminalKeys';

let mockAgentsOverride: any = null;
let mockAppOverride: any = null;
const mockWorkspaceSelect = jest.fn();
const mockLiveActivityStop = jest.fn();
const mockLiveActivitySync = jest.fn();
const mockSubscribe = jest.fn((..._args: any[]) => jest.fn());
let capturedPushHandlers: {
  onTap?: (pane: string, server?: string, meta?: any) => void;
  onToken?: (t: string) => void;
  onQuickReply?: (pane: string, server: string | undefined, text: string, meta?: any) => Promise<void> | void;
} = {};
const mockSetupPush = jest.fn(async (onTap: any, onToken: any, onQuickReply: any, ..._rest: any[]) => {
  capturedPushHandlers = {onTap, onToken, onQuickReply};
  return jest.fn();
});
const mockLoadServers = jest.fn();
const mockSaveServers = jest.fn(async (..._args: any[]) => undefined);
const mockNativeTermProps = jest.fn();
let capturedUsageSheetProps: any = null;

jest.mock('../state/AgentsContext', () => {
  const actual = jest.requireActual('../state/AgentsContext');
  return {
    ...actual,
    useAgents: () => (mockAgentsOverride ?? actual.useAgents()),
    useAgentsOptional: () => (mockAgentsOverride ?? actual.useAgentsOptional()),
  };
});

jest.mock('../state/AppContext', () => {
  const actual = jest.requireActual('../state/AppContext');
  return {
    ...actual,
    useApp: () => (mockAppOverride ?? actual.useApp()),
  };
});

jest.mock('../state/WorkspaceContext', () => {
  const actual = jest.requireActual('../state/WorkspaceContext');
  return {
    ...actual,
    useWorkspace: () => ({select: mockWorkspaceSelect}),
  };
});

jest.mock('../native/liveActivity', () => ({
  LiveActivity: {
    sync: (...args: any[]) => mockLiveActivitySync(...args),
    stop: (...args: any[]) => mockLiveActivityStop(...args),
    stopServer: jest.fn(),
    currentPushToken: jest.fn(),
  },
  apnsEnv: () => 'sandbox',
}));

jest.mock('../api/events', () => ({
  subscribe: (...args: any[]) => mockSubscribe(...args),
}));

const mockLoadPushToken = jest.fn<Promise<string | null>, []>(async () => null);
const mockGetPushToken = jest.fn<string | null, []>(() => null);

jest.mock('../push', () => ({
  setupPush: (onTap: any, onToken: any, onQuickReply: any, ...rest: any[]) => mockSetupPush(onTap, onToken, onQuickReply, ...rest),
  setBadge: jest.fn(),
  setActiveNotificationTarget: jest.fn(),
  loadPushToken: () => mockLoadPushToken(),
  getPushToken: () => mockGetPushToken(),
}));

jest.mock('../pairing/store', () => ({
  ...jest.requireActual('../pairing/store'),
  loadServers: (...args: any[]) => mockLoadServers(...args),
  saveServers: (...args: any[]) => mockSaveServers(...args),
}));

jest.mock('../ui/NativeTerm', () => {
  const ReactActual = require('react');
  const {Text: RNText} = require('react-native');
  return {
    TERM_BG: '#17171a',
    NativeTerm: (props: any) => {
      mockNativeTermProps(props);
      return ReactActual.createElement(RNText, {testID: 'mock-native-term'}, props.text);
    },
  };
});

jest.mock('../screens/UsageSheet', () => ({
  UsageSheet: (props: any) => {
    capturedUsageSheetProps = props;
    return null;
  },
}));

jest.mock('../screens/RadarPanel', () => ({
  RadarPanel: () => null,
}));

jest.mock('../screens/ServersScreen', () => ({
  ServersScreen: () => null,
}));

jest.mock('../usage/UsageWidgetBridge', () => ({
  UsageWidgetBridge: () => null,
  useUsageWidgetContext: () => undefined,
}));

import {AgentsProvider} from '../state/AgentsContext';
import {HQWorkspaceView, clearPendingHQDestinationForTesting, requestHQDestination} from '../screens/HQWorkspaceView';
import {HQConsoleView} from '../screens/HQScreen';
import {DetailView} from '../screens/DetailScreen';
import {LiveTerminalModal} from '../ui/LiveTerminalModal';
import {Composer} from '../ui/Composer';
import {ChatView} from '../ui/ChatView';
import {SendFailedBar} from '../ui/SendFailedBar';
import {demoHQMatter, demoHQWorkspace} from '../ui/demoHQWorkspace';
import App from '../../App';

const ComposerFn = (Composer as unknown as {type: React.ComponentType<any>}).type;

const flush = async (turns = 8) => {
  for (let i = 0; i < turns; i++) {
    await act(async () => {
      await Promise.resolve();
    });
  }
};

function makeKeyControl(): TerminalKeyController {
  return {
    cap: {
      version: 1,
      can_input: true,
      context: {boot: 'b1', pane_binding: 'p1', expires_at: Math.floor(Date.now() / 1000) + 120, proof: 'ok'},
      retry_seconds: 120,
      actions: [],
      keys: [],
      legacy_events: {},
    },
    legacy: jest.fn(() => true),
    digit: jest.fn(),
    busy: false,
    uncertain: false,
    message: '',
    lastKey: '',
    refresh: jest.fn(async () => undefined),
    fire: jest.fn(),
    retry: jest.fn(),
    resume: jest.fn(),
    canRetry: false,
    isBlocked: jest.fn(() => false),
  };
}

beforeEach(() => {
  jest.useFakeTimers();
  jest.clearAllMocks();
  mockAgentsOverride = null;
  mockAppOverride = null;
  capturedPushHandlers = {};
  capturedUsageSheetProps = null;
  clearPendingHQDestinationForTesting();
});

afterEach(() => {
  jest.useRealTimers();
  jest.restoreAllMocks();
});

test('MRU-001 AgentsProvider unmount preserves Live Activities on server switch', async () => {
  const fetchSpy = jest.spyOn(global, 'fetch' as any).mockResolvedValue({
    ok: true,
    status: 200,
    headers: {get: () => null},
    json: async () => [],
  } as any);
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <AgentsProvider base="https://mac-a.example" token="tok-a" name="Mac A" serverId="srv-a">
        <Text>ok</Text>
      </AgentsProvider>,
    );
  });
  await flush(4);
  act(() => {
    tree.unmount();
  });
  expect(mockLiveActivityStop).not.toHaveBeenCalled();
  fetchSpy.mockRestore();
});

test('MRU-001 HQWorkspaceView cold hq:matter deep-link survives initial mount without reset', async () => {
  const workspace = demoHQWorkspace(false);
  const matterId = workspace.matters[0].id;
  const hqMatter = jest.fn(async (id: string) => demoHQMatter(id, false));
  mockAppOverride = {pal: paletteFor('light'), lang: 'en'};
  mockAgentsOverride = {
    isGuest: false,
    agents: [],
    client: {
      base: 'https://mac.example',
      hqWorkspace: jest.fn(async () => workspace),
      hqMatter,
      hqBoard: jest.fn(async () => ({exists: true, updated_at: 1000, text: 'board'})),
      hqKnowledge: jest.fn(async () => ({entries: [], topics: [], promotions: {pending: 0}, candidates: {pending: 0}})),
      usage: jest.fn(async () => null),
    },
  };
  const hq = {role: 'supervisor', agent: 'Codex', session_id: 'hq', pane_id: '%1'} as Agent;

  requestHQDestination({kind: 'matter', id: matterId});

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<HQWorkspaceView agent={hq} renderConsole={() => <Text>console</Text>} />);
  });
  await flush(8);
  expect(hqMatter).toHaveBeenCalledWith(matterId, 0, expect.anything());
  act(() => {
    tree.unmount();
  });
});

test('MRU-001 HQScreen flushes pending UsageSheet pane jump on unmount on iOS', async () => {
  const origOS = Platform.OS;
  Object.defineProperty(Platform, 'OS', {configurable: true, value: 'ios'});
  try {
    const hq: any = {pane_id: '%1', session_id: 'hq-s', home_id: 'home', agent: 'Codex', status: 'idle', role: 'supervisor'};
    const worker: any = {pane_id: '%7', session: 'api', window: '0', pane: '0', loc: 'api:0.0', agent: 'Claude Code', status: 'working', source: 'tmux'};
    const mockClient = {
      base: 'https://synthetic.invalid',
      tasks: jest.fn(async () => []),
      digest: jest.fn(async () => []),
      usage: jest.fn(async () => null),
      hqBoard: jest.fn(async () => ({exists: false})),
      hqKnowledge: jest.fn(async () => ({entries: [], topics: [], promotions: {pending: 0}, candidates: {pending: 0}})),
      hqEvents: jest.fn(async () => []),
      pane: jest.fn(async () => ({text: ''})),
      transcript: jest.fn(async () => ({turns: []})),
      sendResult: jest.fn(async () => ({ok: true})),
      runCommandResult: jest.fn(async () => ({ok: true})),
    };
    mockAppOverride = {pal: paletteFor('dark'), lang: 'en', fontPref: 'auto', returnSends: false};
    mockAgentsOverride = {client: mockClient, agents: [hq, worker], conn: 'live', demo: false, isGuest: false};

    let tree!: renderer.ReactTestRenderer;
    await act(async () => {
      tree = renderer.create(<HQConsoleView agent={hq} workspaceMode />);
    });
    await flush(6);
    expect(capturedUsageSheetProps).toBeTruthy();
    act(() => {
      capturedUsageSheetProps.onOpenPane('%7');
    });
    expect(mockWorkspaceSelect).not.toHaveBeenCalled();
    act(() => {
      tree.unmount();
    });
    expect(mockWorkspaceSelect).toHaveBeenCalledWith({kind: 'pane', agent: worker});
  } finally {
    Object.defineProperty(Platform, 'OS', {configurable: true, value: origOS});
  }
});

test('MRU-001 App keeps RootPushListener mounted across mac null and non-null and reads latest lang', async () => {
  const alertSpy = jest.spyOn(Alert, 'alert').mockImplementation(() => {});
  const snoozeSpy = jest.spyOn(GtmuxClient.prototype, 'snoozePush').mockResolvedValue({ok: false, status: 404, unsupported: true});
  const setServerPushEnabled = jest.fn(async () => undefined);
  const server = {url: 'https://mac-a.example', token: 'tok', name: 'Mac A', serverId: 'srv-a', pushEnabled: true};
  let currentAppState: any = {
    ready: true,
    pal: paletteFor('dark'),
    lang: 'en',
    scheme: 'dark',
    t: (k: string) => k,
    mac: null,
    activeUrl: null,
    servers: [server],
    pushEnabled: true,
    pushKinds: {waiting: true, done: true},
    setPushToken: jest.fn(),
    setServerPushEnabled,
    selectServer: jest.fn(async () => undefined),
    rememberAddresses: jest.fn(async () => undefined),
    rememberServerId: jest.fn(async () => undefined),
    followMove: jest.fn(async () => undefined),
    removeServer: jest.fn(async () => undefined),
  };
  mockAppOverride = currentAppState;
  mockLoadServers.mockResolvedValue({servers: [server], activeUrl: null});

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<App />);
  });
  await flush(4);
  expect(mockSetupPush).toHaveBeenCalledTimes(1);

  // Trigger 30-minute snooze while disconnected (mac === null) against an older 404 server.
  await act(async () => {
    await capturedPushHandlers.onQuickReply?.('%1', 'Mac A', '', {action: 'SNOOZE_30M', serverId: 'srv-a'});
  });
  expect(snoozeSpy).toHaveBeenCalledWith(30 * 60, undefined);
  expect(setServerPushEnabled).toHaveBeenCalledWith('https://mac-a.example', false);

  // Transition mac from null -> non-null and switch lang to 'zh'.
  currentAppState = {...currentAppState, mac: server, activeUrl: server.url, lang: 'zh'};
  mockAppOverride = currentAppState;
  await act(async () => {
    tree.update(<App />);
  });
  await flush(4);
  // RootPushListener must NOT remount across mac null <-> non-null.
  expect(mockSetupPush).toHaveBeenCalledTimes(1);

  // Unmatched tap reads updated lang ('zh') via ref, not stale mount closure ('en').
  act(() => {
    capturedPushHandlers.onTap?.('%9', 'Unknown Mac', {serverId: 'unknown'});
  });
  expect(alertSpy).toHaveBeenCalledWith('无法确认这条通知来自哪台已保存的服务器');

  // The 30-minute snooze timer survived the mac null -> non-null transition.
  await act(async () => {
    jest.advanceTimersByTime(30 * 60_000);
  });
  expect(setServerPushEnabled).toHaveBeenCalledWith('https://mac-a.example', true);

  act(() => {
    tree.unmount();
  });
});

test('MRU-002 DetailScreen catches rejected runCommandResult and ignores stale identity or unmount', async () => {
  const agentA: any = {
    pane_id: '%1',
    session: 'work',
    session_id: 'sess-a',
    window: '0',
    pane: '0',
    loc: 'work:0.0',
    agent: 'Codex',
    status: 'working',
    task: '',
    source: 'tmux',
  };
  let rejectSecond!: (e: Error) => void;
  const runCommandResult = jest.fn()
    .mockRejectedValueOnce(new Error('network drop'))
    .mockImplementationOnce(() => new Promise((_, rej) => { rejectSecond = rej; }));
  const mockClient = {
    base: 'https://synthetic.invalid',
    sendResult: jest.fn(async () => ({ok: true})),
    runCommandResult,
    pane: jest.fn(async () => ({text: 'ready', cols: 80})),
    transcript: jest.fn(async () => ({turns: [], dropped: 0})),
    panes: jest.fn(async () => []),
    options: jest.fn(async () => []),
    tasks: jest.fn(async () => []),
    theme: jest.fn(async () => null),
  };
  mockAgentsOverride = {client: mockClient, agents: [agentA], conn: 'live', isGuest: false, inputPanes: [], demo: false};
  mockAppOverride = {pal: paletteFor('dark'), lang: 'en', fontPref: 'auto', mac: {name: 'Mac'}, returnSends: false, defaultDetailMode: 'chat'};

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<DetailView agent={agentA} initialMode="chat" />);
  });
  await flush(6);

  // Active rejection transitions receipt to failed and records outcome-unconfirmed.
  let result: any;
  await act(async () => {
    result = await tree.root.findByType(ComposerFn).props.onRunCommand({kind: 'command', slash: '/compact', send_id: 'cmd-1'});
  });
  await flush(4);
  expect(result).toMatchObject({ok: false, code: 'outcome-unconfirmed'});
  const receipts = tree.root.findByType(ChatView).props.commandReceipts;
  expect(receipts).toEqual(expect.arrayContaining([expect.objectContaining({id: 'cmd-1', status: 'failed'})]));
  expect(tree.root.findAllByType(SendFailedBar)).toHaveLength(1);

  // Start a second command and unmount before rejection settles: must resolve cleanly without throwing.
  let stalePromise!: Promise<any>;
  act(() => {
    stalePromise = tree.root.findByType(ComposerFn).props.onRunCommand({kind: 'command', slash: '/status', send_id: 'cmd-2'});
  });
  act(() => {
    tree.unmount();
  });
  rejectSecond(new Error('late failure'));
  await expect(stalePromise).resolves.toBeUndefined();
});

test('MRU-002 HQScreen catches rejected runCommandResult and ignores stale identity or unmount', async () => {
  const hq: any = {pane_id: '%1', session_id: 'hq-a', home_id: 'home', agent: 'Codex', status: 'idle', role: 'supervisor'};
  let rejectSecond!: (e: Error) => void;
  const runCommandResult = jest.fn()
    .mockRejectedValueOnce(new Error('offline'))
    .mockImplementationOnce(() => new Promise((_, rej) => { rejectSecond = rej; }));
  const mockClient = {
    base: 'https://synthetic.invalid',
    tasks: jest.fn(async () => []),
    digest: jest.fn(async () => []),
    usage: jest.fn(async () => null),
    hqBoard: jest.fn(async () => ({exists: false})),
    hqKnowledge: jest.fn(async () => ({entries: [], topics: [], promotions: {pending: 0}, candidates: {pending: 0}})),
    hqEvents: jest.fn(async () => []),
    pane: jest.fn(async () => ({text: ''})),
    transcript: jest.fn(async () => ({turns: []})),
    sendResult: jest.fn(async () => ({ok: true})),
    runCommandResult,
  };
  mockAppOverride = {pal: paletteFor('dark'), lang: 'en', fontPref: 'auto', returnSends: false};
  mockAgentsOverride = {client: mockClient, agents: [hq], conn: 'live', demo: false, isGuest: false};

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<HQConsoleView agent={hq} workspaceMode />);
  });
  await flush(6);

  let result: any;
  await act(async () => {
    result = await tree.root.findByType(ComposerFn).props.onRunCommand({kind: 'command', slash: '/compact', send_id: 'hq-cmd-1'});
  });
  await flush(4);
  expect(result).toMatchObject({ok: false, code: 'outcome-unconfirmed'});
  expect(tree.root.findAllByType(SendFailedBar)).toHaveLength(1);

  let stalePromise!: Promise<any>;
  act(() => {
    stalePromise = tree.root.findByType(ComposerFn).props.onRunCommand({kind: 'command', slash: '/status', send_id: 'hq-cmd-2'});
  });
  act(() => {
    tree.unmount();
  });
  rejectSecond(new Error('late hq failure'));
  await expect(stalePromise).resolves.toBeUndefined();
});

test('MRU-002 LiveTerminalModal preserves cols and cursor across initialText updates during polling', async () => {
  const cursor = {x: 12, up: 1, visible: true};
  const pane = jest.fn(async () => ({
    id: '%33',
    text: 'polled frame 1',
    cols: 120,
    cursor,
  }));
  const client = {pane} as unknown as GtmuxClient;
  const keyControl = makeKeyControl();
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <LiveTerminalModal
        visible
        paneId="%33"
        initialText="initial frame"
        client={client}
        canInput
        keyControl={keyControl}
        pal={paletteFor('dark')}
        lang="en"
        onClose={jest.fn()}
      />,
    );
  });
  await flush(4);
  expect(mockNativeTermProps).toHaveBeenLastCalledWith(
    expect.objectContaining({text: 'polled frame 1', paneCols: 120, cursor}),
  );

  // Simulate parent re-rendering with updated initialText from onPaneText callback.
  await act(async () => {
    tree.update(
      <LiveTerminalModal
        visible
        paneId="%33"
        initialText="polled frame 1"
        client={client}
        canInput
        keyControl={keyControl}
        pal={paletteFor('dark')}
        lang="en"
        onClose={jest.fn()}
      />,
    );
  });
  await flush(2);
  expect(mockNativeTermProps).toHaveBeenLastCalledWith(
    expect.objectContaining({paneCols: 120, cursor}),
  );
  act(() => {
    tree.unmount();
  });
});

test('MRU-002 Composer.sendText aborts cleanly when draftKey changes or unmounts mid-upload', async () => {
  let resolveUpload!: (res: {path: string}) => void;
  const onUpload = jest.fn(() => new Promise<{path: string}>(resolve => { resolveUpload = resolve; }));
  const onSend = jest.fn();
  const docPicker = require('@react-native-documents/picker');
  docPicker.pick.mockResolvedValueOnce([{uri: 'file:///tmp/a.txt', name: 'a.txt', type: 'text/plain'}]);

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <Composer
        pal={paletteFor('dark')}
        lang="en"
        draftKey="mac|%1"
        paneId="%1"
        onSend={onSend}
        onUpload={onUpload}
      />,
    );
  });
  await flush(4);

  // Open compose input and stage a file attachment via AttachSheet.
  const openBtn = tree.root.findAllByType(TouchableOpacity).find(n => n.props.testID === 'composer-type');
  if (openBtn) {
    await act(async () => { openBtn.props.onPress(); });
  }
  const attachSheet = tree.root.findByType(require('../ui/AttachSheet').AttachSheet);
  await act(async () => {
    await attachSheet.props.onFile();
  });
  await flush(4);

  // Trigger send — upload stays pending.
  const sendBtn = tree.root.findByProps({testID: 'composer-send'});
  let sendPromise!: Promise<boolean>;
  act(() => {
    sendPromise = sendBtn.props.onPress();
  });
  await flush(2);
  expect(onUpload).toHaveBeenCalledTimes(1);

  // Switch draftKey before upload settles.
  await act(async () => {
    tree.update(
      <Composer
        pal={paletteFor('dark')}
        lang="en"
        draftKey="mac|%2"
        paneId="%2"
        onSend={onSend}
        onUpload={onUpload}
      />,
    );
  });
  await act(async () => {
    resolveUpload({path: '/uploads/a.txt'});
  });
  await expect(sendPromise).resolves.toBe(false);
  expect(onSend).not.toHaveBeenCalled();

  act(() => {
    tree.unmount();
  });
});

test('PSS-002 RootPushListener SNOOZE_30M uses host-side /api/push/snooze with alt failover, cancels legacy timers, and stops on authoritative 4xx', async () => {
  const setServerPushEnabled = jest.fn(async () => undefined);
  const server = {
    url: 'https://primary.example',
    alts: ['https://alt.example'],
    token: 'owner-tok',
    name: 'Mac A',
    serverId: 'srv-a',
    pushEnabled: true,
  };
  mockGetPushToken.mockReturnValue('apns-dev-token');
  mockAppOverride = {
    ready: true,
    pal: paletteFor('dark'),
    lang: 'en',
    scheme: 'dark',
    t: (k: string) => k,
    mac: null,
    activeUrl: null,
    servers: [server],
    pushEnabled: true,
    pushKinds: {waiting: true, done: true},
    setPushToken: jest.fn(),
    setServerPushEnabled,
    selectServer: jest.fn(async () => undefined),
    rememberAddresses: jest.fn(async () => undefined),
    rememberServerId: jest.fn(async () => undefined),
    followMove: jest.fn(async () => undefined),
    removeServer: jest.fn(async () => undefined),
  };
  mockLoadServers.mockResolvedValue({servers: [server], activeUrl: null});

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<App />);
  });
  await flush(4);

  const attemptedUrls: string[] = [];
  const snoozeSpy = jest.spyOn(GtmuxClient.prototype, 'snoozePush').mockImplementation(async function (this: GtmuxClient, durationSec: number, token?: string) {
    attemptedUrls.push(this.base);
    expect(durationSec).toBe(1800);
    expect(token).toBe('apns-dev-token');
    if (this.base === 'https://primary.example') {
      throw new Error('network down');
    }
    return {ok: true, status: 200, snoozeUntil: 1700001800, matched: 1};
  });

  // 1) Start with an older 404 legacy snooze timer, then confirm a 200 host-side snooze
  // via alt failover cancels that legacy timer and does NOT call setServerPushEnabled again.
  snoozeSpy.mockResolvedValueOnce({ok: false, status: 404, unsupported: true});
  await act(async () => {
    await capturedPushHandlers.onQuickReply?.('%1', 'Mac A', '', {action: 'SNOOZE_30M', serverId: 'srv-a'});
  });
  expect(setServerPushEnabled).toHaveBeenCalledTimes(1);
  expect(setServerPushEnabled).toHaveBeenCalledWith('https://primary.example', false);

  attemptedUrls.length = 0;
  await act(async () => {
    await capturedPushHandlers.onQuickReply?.('%1', 'Mac A', '', {action: 'SNOOZE_30M', serverId: 'srv-a'});
  });
  expect(attemptedUrls).toEqual(['https://primary.example', 'https://alt.example']);
  expect(setServerPushEnabled).toHaveBeenCalledTimes(1);

  // Advancing past 30m must NOT fire the canceled legacy timer.
  await act(async () => {
    jest.advanceTimersByTime(31 * 60_000);
  });
  expect(setServerPushEnabled).toHaveBeenCalledTimes(1);

  // 2) Authoritative 403 stops immediately without trying alt URLs and without unregistering push.
  attemptedUrls.length = 0;
  snoozeSpy.mockImplementationOnce(async function (this: GtmuxClient) {
    attemptedUrls.push(this.base);
    return {ok: false, status: 403};
  });
  await act(async () => {
    await capturedPushHandlers.onQuickReply?.('%1', 'Mac A', '', {action: 'SNOOZE_30M', serverId: 'srv-a'});
  });
  expect(attemptedUrls).toEqual(['https://primary.example']);
  expect(setServerPushEnabled).toHaveBeenCalledTimes(1);

  act(() => {
    tree.unmount();
  });
});
