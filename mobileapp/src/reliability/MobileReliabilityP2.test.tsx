import React from 'react';
import {Alert, Linking, TouchableOpacity} from 'react-native';
import Clipboard from '@react-native-clipboard/clipboard';
import renderer, {act} from 'react-test-renderer';
import {paletteFor} from '../ui/theme';
import {DesktopTranscriptError, type GtmuxClient} from '../api/client';
import type {Agent} from '../api/types';
import * as qrMod from '../pairing/qr';

let mockAgentsValue: any = null;
let mockAppValue: any = null;
const mockSelect = jest.fn();

jest.mock('../state/AgentsContext', () => ({
  useAgents: () => mockAgentsValue,
  useAgentsOptional: () => mockAgentsValue,
}));

jest.mock('../state/AppContext', () => ({
  useApp: () => mockAppValue,
}));

jest.mock('../state/WorkspaceContext', () => ({
  useWorkspace: () => ({select: mockSelect}),
}));

jest.mock('../screens/serverReachability', () => ({
  useReachability: () => ({}),
  rowStatus: () => ({tone: 'ok', text: 'Connected'}),
}));

jest.mock('../screens/useRouteChoices', () => ({
  useRouteChoices: () => ({
    routes: [
      {id: 'direct', label: 'Direct', ms: 12, current: true},
      {id: 'relay', label: 'Relay', ms: 48, current: false},
    ],
    loading: false,
    measuring: false,
    error: false,
    measuredAt: 1700000000000,
    load: jest.fn(async () => undefined),
    markCurrent: jest.fn(),
  }),
}));

import {Composer} from '../ui/Composer';
import {AttachSheet} from '../ui/AttachSheet';
import {NativeTerm} from '../ui/NativeTerm';
import {ServersScreen} from '../screens/ServersScreen';
import {useDesktopTranscript} from '../state/useDesktopTranscript';
import {ManageMacScreen} from '../screens/ManageMacScreen';
import {ChatView} from '../ui/ChatView';
import {RouteScreen} from '../screens/RouteScreen';
import {HQConsoleView} from '../screens/HQScreen';
import {demoBoard, demoPaneText} from '../ui/demoData';

const flush = async (turns = 8) => {
  for (let i = 0; i < turns; i++) {
    await act(async () => {
      await Promise.resolve();
    });
  }
};

beforeEach(() => {
  jest.useFakeTimers();
  jest.clearAllMocks();
  mockAgentsValue = null;
  mockAppValue = null;
});

afterEach(() => {
  jest.useRealTimers();
  jest.restoreAllMocks();
});

test('MRU-003 Composer.paste catches Clipboard.getString rejection and NativeTerm catches Linking.openURL rejection', async () => {
  jest.useRealTimers();
  mockAppValue = {pal: paletteFor('dark'), lang: 'en'};
  (Clipboard.getString as jest.Mock).mockRejectedValueOnce(new Error('clipboard unavailable'));
  const openUrlSpy = jest.spyOn(Linking, 'openURL').mockRejectedValue(new Error('cannot open url'));

  let composerTree!: renderer.ReactTestRenderer;
  await act(async () => {
    composerTree = renderer.create(
      <Composer pal={paletteFor('dark')} lang="en" onSend={jest.fn()} />,
    );
  });
  const attachSheet = composerTree.root.findByType(AttachSheet);
  await act(async () => {
    await attachSheet.props.onPaste();
  });
  act(() => {
    composerTree.unmount();
  });

  let termTree!: renderer.ReactTestRenderer;
  await act(async () => {
    termTree = renderer.create(
      <NativeTerm text="see https://example.invalid/docs now" fontSize={13} lang="en" />,
    );
  });
  const linkNode = termTree.root.findAll(n => typeof n.props?.onPress === 'function' && String(n.props?.children || '').includes('example.invalid'))[0];
  expect(linkNode).toBeTruthy();
  await act(async () => {
    linkNode.props.onPress();
    await Promise.resolve();
  });
  expect(openUrlSpy).toHaveBeenCalledWith('https://example.invalid/docs');
  act(() => {
    termTree.unmount();
  });
});

test('MRU-003 ServersScreen.importRemote does not retry spent enroll code on Keychain pair failure and guards unmount', async () => {
  const alertSpy = jest.spyOn(Alert, 'alert').mockImplementation(() => {});
  const pairMock = jest.fn().mockRejectedValueOnce(new Error('keychain locked'));
  const mintMock = jest.fn().mockResolvedValue({enrollCode: 'ONE-TIME-CODE', expiresInSec: 120});
  const enrollSpy = jest.spyOn(qrMod, 'enrollAndSave').mockImplementation(async (res, _dev, save) => {
    await save({url: res.url, token: 'issued-token', name: res.name, scope: 'owner'});
  });

  mockAppValue = {
    servers: [{url: 'https://office.example', token: 't1', name: 'Office Mac'}],
    activeUrl: 'https://office.example',
    selectServer: jest.fn(async () => undefined),
    pair: pairMock,
    removeServer: jest.fn(async () => undefined),
    renameServer: jest.fn(async () => undefined),
    reorderServers: jest.fn(async () => undefined),
    disconnect: jest.fn(async () => undefined),
    pushEnabled: true,
    pushKinds: {waiting: true, done: true},
    pushSync: {},
    setServerPushEnabled: jest.fn(async () => undefined),
    pal: paletteFor('dark'),
    lang: 'en',
    t: (k: string) => k,
  };
  mockAgentsValue = {
    conn: 'live',
    serverModeRev: 0,
    client: {
      serverMode: jest.fn(async () => ({state: 'off'})),
      remotes: jest.fn(async () => ({
        local: {name: 'Office Mac'},
        remotes: [
          {
            id: 'srv-b',
            name: 'Studio Mac',
            url: 'https://studio-primary.example',
            alts: ['https://studio-alt.example'],
          },
        ],
      })),
      mintRemoteEnrollCode: mintMock,
    },
  };

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<ServersScreen />);
  });
  await flush(6);

  const importBtn = tree.root.find(n => n.props.testID === 'import-remote-srv-b' && typeof n.props.onPress === 'function');
  await act(async () => {
    await importBtn.props.onPress();
  });
  await flush(4);

  // Enroll redemption ran ONCE on primary URL; Keychain failure did NOT retry the spent code on alt URL.
  expect(enrollSpy).toHaveBeenCalledTimes(1);
  expect(pairMock).toHaveBeenCalledTimes(1);
  expect(alertSpy).toHaveBeenCalledWith('Import failed', 'keychain locked');

  // Unmounting while mintRemoteEnrollCode is pending suppresses alerts and state updates.
  let resolveMint!: (v: any) => void;
  mintMock.mockImplementationOnce(() => new Promise(resolve => { resolveMint = resolve; }));
  alertSpy.mockClear();
  act(() => {
    importBtn.props.onPress();
  });
  act(() => {
    tree.unmount();
  });
  await act(async () => {
    resolveMint(null);
    await Promise.resolve();
  });
  expect(alertSpy).not.toHaveBeenCalled();
});

test('MRU-003 useDesktopTranscript clears ETag on 401 and 403 so recovery fetch does not stay empty on 304', async () => {
  const desktopTranscript = jest.fn()
    .mockResolvedValueOnce({etag: '"etag-1"', unchanged: false, turns: [{prompt: 'hi', response: 'hello'}], dropped: 0})
    .mockRejectedValueOnce(new DesktopTranscriptError(401))
    .mockResolvedValueOnce({etag: '"etag-2"', unchanged: false, turns: [{prompt: 'hi', response: 'recovered'}], dropped: 0});
  const client = {desktopTranscript} as unknown as GtmuxClient;

  let latest: ReturnType<typeof useDesktopTranscript> | undefined;
  function Probe() {
    latest = useDesktopTranscript(client, 'sess-1', true, 'home-1');
    return null;
  }

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<Probe />);
  });
  await flush(4);
  expect(latest?.turns).toHaveLength(1);

  // Second poll hits 401 -> clears turns and resets etag to undefined.
  await act(async () => {
    jest.advanceTimersByTime(2000);
  });
  await flush(4);
  expect(latest?.error).toBe(401);
  expect(latest?.turns).toEqual([]);

  // Third poll MUST send etag === undefined (not stale '"etag-1"').
  await act(async () => {
    jest.advanceTimersByTime(2000);
  });
  await flush(4);
  expect(desktopTranscript).toHaveBeenNthCalledWith(3, 'sess-1', undefined, expect.anything(), 'home-1');
  expect(latest?.turns).toEqual([{prompt: 'hi', response: 'recovered'}]);

  act(() => {
    tree.unmount();
  });
});

test('MRU-003 ManageMacScreen guards run() with busyRef/mountedRef and load() with loadSeq', async () => {
  let resolveFirstLoad!: (v: any) => void;
  let resolveFirstWrite!: (v: any) => void;
  const shareConfig = jest.fn()
    .mockImplementationOnce(() => new Promise(resolve => { resolveFirstLoad = resolve; }))
    .mockResolvedValue({enabled: true, links: []});
  const devices = jest.fn(async () => ({devices: [], guests: []}));
  const setShareEnabled = jest.fn(() => new Promise(resolve => { resolveFirstWrite = resolve; }));

  mockAppValue = {
    pal: paletteFor('dark'),
    lang: 'en',
    mac: {url: 'https://mac.example', token: 'tok', name: 'Office Mac'},
    t: (k: string) => k,
  };
  mockAgentsValue = {
    client: {
      shareConfig,
      devices,
      setShareEnabled,
      serverMode: jest.fn(async () => ({state: 'off'})),
    },
    agents: [],
    conn: 'live',
    serverModeRev: 0,
  };

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<ManageMacScreen navigation={{goBack: jest.fn()}} />);
  });
  await flush(2);

  // Trigger a second load (e.g. via client identity change or write finish) and verify stale first load does not overwrite newer state.
  const shareSwitch = tree.root.findAll(n => typeof n.props?.onValueChange === 'function')[0];
  expect(shareSwitch).toBeTruthy();

  // Rapid double invocation of setShareEnabled before React state commits busy=true: synchronous busyRef drops the second call!
  act(() => {
    shareSwitch.props.onValueChange(true);
    shareSwitch.props.onValueChange(false);
  });
  expect(setShareEnabled).toHaveBeenCalledTimes(1);

  // Finish the write (which triggers a fresh load with seq=2).
  await act(async () => {
    resolveFirstWrite(undefined);
  });
  await flush(6);

  // Now resolve the stale first load (seq=1) with enabled=false: loadSeq must discard it!
  await act(async () => {
    resolveFirstLoad({enabled: false, links: []});
  });
  await flush(4);
  const switchAfter = tree.root.findAll(n => typeof n.props?.onValueChange === 'function')[0];
  expect(switchAfter.props.value).toBe(true);

  act(() => {
    tree.unmount();
  });
});

test('MRU-004 ChatView assigns unique keys to same-timestamp same-kind HQ act bursts without duplicate key warnings', async () => {
  const errSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
  const agent = {pane_id: '%1', agent: 'Codex', role: 'supervisor', status: 'idle', source: 'tmux'} as Agent;
  const dupActs = [
    {ts: 1700000100, kind: 'gtmux:audit:send', verb: 'dispatched', target: '%2', detail: 'first'},
    {ts: 1700000100, kind: 'gtmux:audit:send', verb: 'dispatched', target: '%3', detail: 'second'},
    {ts: 1700000100, kind: 'gtmux:audit:send', verb: 'dispatched', target: '%4', detail: 'third'},
  ];
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <ChatView
        agent={agent}
        lines={[]}
        status="idle"
        fontSize={13}
        pal={paletteFor('dark')}
        lang="en"
        turns={[{prompt: 'status?', response: 'checking', time: '2023-11-14T22:14:00Z'}]}
        acts={dupActs}
        loading={false}
      />,
    );
  });
  // Expand the folded burst to mount all three same-ts/same-kind ActLine rows.
  const foldBtn = tree.root.findAllByProps({testID: 'chat-act-fold'}).find(n => typeof n.props.onPress === 'function');
  if (foldBtn) {
    act(() => {
      foldBtn.props.onPress();
    });
  }
  const keyWarnings = errSpy.mock.calls.filter(args => String(args[0]).includes('same key'));
  expect(keyWarnings).toHaveLength(0);
  act(() => {
    tree.unmount();
  });
});

test('MRU-004 demoData uses HQ wording without banned supervisor or chief of staff terms', () => {
  expect(demoPaneText('%1')).not.toMatch(/chief of staff/i);
  const zhBoard = demoBoard(true);
  const enBoard = demoBoard(false);
  expect(zhBoard.text).not.toContain('舰队中控');
  expect(enBoard.text).not.toMatch(/fleet supervisor/i);
});

test('MRU-004 RouteScreen, Composer, HQScreen, and ServersScreen controls meet 44pt touch target floor', async () => {
  // 1. RouteScreen Measure again button has >=44pt touch target via hitSlop.
  mockAppValue = {pal: paletteFor('dark'), lang: 'en', mac: {name: 'Mac'}};
  mockAgentsValue = {client: {moveRoute: jest.fn()}, isGuest: false, conn: 'live'};
  let routeTree!: renderer.ReactTestRenderer;
  await act(async () => {
    routeTree = renderer.create(<RouteScreen navigation={{goBack: jest.fn()}} />);
  });
  const againBtn = routeTree.root.findByProps({testID: 'route-measure-again'});
  expect(againBtn.props.hitSlop).toEqual({top: 14, bottom: 14, left: 12, right: 12});
  act(() => { routeTree.unmount(); });

  // 2. Composer fullscreen Send button has >=44pt minHeight & hitSlop.
  let composerTree!: renderer.ReactTestRenderer;
  await act(async () => {
    composerTree = renderer.create(<Composer pal={paletteFor('dark')} lang="en" onSend={jest.fn()} />);
  });
  const openBtn = composerTree.root.findByProps({testID: 'composer-kbd'});
  await act(async () => { openBtn.props.onPress(); });
  const expandBtn = composerTree.root.findByProps({testID: 'composer-expand'});
  await act(async () => { expandBtn.props.onPress(); });
  const fullSend = composerTree.root.findByProps({testID: 'composer-full-send'});
  const fullSendStyle = Object.assign({}, ...(Array.isArray(fullSend.props.style) ? fullSend.props.style.filter(Boolean) : [fullSend.props.style]));
  expect(fullSendStyle.minHeight).toBeGreaterThanOrEqual(44);
  expect(fullSend.props.hitSlop).toEqual({top: 12, bottom: 12, left: 12, right: 12});
  act(() => { composerTree.unmount(); });

  // 3. HQScreen zone tabs have hitSlop bringing 32pt height to >=44pt.
  const hq: any = {pane_id: '%1', session_id: 'hq', home_id: 'h', agent: 'Codex', status: 'idle', role: 'supervisor'};
  mockAppValue = {pal: paletteFor('dark'), lang: 'en', fontPref: 'auto', returnSends: false};
  mockAgentsValue = {
    client: {
      base: 'https://synthetic.invalid',
      tasks: jest.fn(async () => []),
      digest: jest.fn(async () => []),
      usage: jest.fn(async () => null),
      hqBoard: jest.fn(async () => ({exists: false})),
      hqKnowledge: jest.fn(async () => ({entries: [], topics: [], promotions: {pending: 0}, candidates: {pending: 0}})),
      hqEvents: jest.fn(async () => []),
      pane: jest.fn(async () => ({text: ''})),
      transcript: jest.fn(async () => ({turns: []})),
    },
    agents: [hq],
    conn: 'live',
    demo: false,
    isGuest: false,
  };
  let hqTree!: renderer.ReactTestRenderer;
  await act(async () => {
    hqTree = renderer.create(<HQConsoleView agent={hq} />);
  });
  await flush(4);
  const consoleTab = hqTree.root.findAllByType(TouchableOpacity).find(n => n.props.testID === 'hq-tab-console')!;
  expect(consoleTab.props.hitSlop).toEqual({top: 6, bottom: 6, left: 6, right: 6});
  act(() => { hqTree.unmount(); });

  // 4. ServersScreen Import button has minHeight >= 44.
  mockAppValue = {
    servers: [{url: 'https://office.example', token: 't1', name: 'Office Mac'}],
    activeUrl: 'https://office.example',
    selectServer: jest.fn(),
    pair: jest.fn(),
    removeServer: jest.fn(),
    renameServer: jest.fn(),
    reorderServers: jest.fn(),
    disconnect: jest.fn(),
    pushEnabled: true,
    pushKinds: {waiting: true, done: true},
    pushSync: {},
    setServerPushEnabled: jest.fn(),
    pal: paletteFor('dark'),
    lang: 'en',
    t: (k: string) => k,
  };
  mockAgentsValue = {
    conn: 'live',
    serverModeRev: 0,
    client: {
      serverMode: jest.fn(async () => ({state: 'off'})),
      remotes: jest.fn(async () => ({
        local: {name: 'Office Mac'},
        remotes: [{id: 'srv-c', name: 'Build Box', url: 'https://build.example'}],
      })),
    },
  };
  let serversTree!: renderer.ReactTestRenderer;
  await act(async () => {
    serversTree = renderer.create(<ServersScreen />);
  });
  await flush(4);
  const importBtn = serversTree.root.find(n => n.props.testID === 'import-remote-srv-c' && typeof n.props.onPress === 'function');
  const importStyle = Object.assign({}, ...(Array.isArray(importBtn.props.style) ? importBtn.props.style.filter(Boolean) : [importBtn.props.style]));
  expect(importStyle.minHeight).toBeGreaterThanOrEqual(44);
  act(() => { serversTree.unmount(); });
});
