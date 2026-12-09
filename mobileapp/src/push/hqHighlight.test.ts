import {DeviceEventEmitter, NativeModules, Platform} from 'react-native';
import PushNotificationIOS from '@react-native-community/push-notification-ios';
import type {Agent} from '../api/types';
import {resetLaunchNotificationForTesting as resetIOSLaunch, setupPush as setupIOSPush} from './index';
import {
  resetLaunchNotificationForTesting as resetAndroidLaunch,
  setupPush as setupAndroidPush,
} from './index.android';
import {openWorkspacePane, parseHQHighlightTarget} from '../../App';
import {clearPendingHQDestinationForTesting} from '../screens/HQWorkspaceView';

const androidNative = {
  token: jest.fn(),
  initial: jest.fn(),
  badge: jest.fn(),
  addListener: jest.fn(),
  removeListeners: jest.fn(),
};

const makeAgent = (over: Partial<Agent>): Agent =>
  ({
    pane_id: '%1',
    session: 'work',
    window: '',
    pane: '',
    loc: 'work:0.0',
    agent: 'Codex',
    status: 'working',
    task: '',
    latest: false,
    activity: false,
    source: 'tmux',
    ...over,
  }) as Agent;

beforeEach(() => {
  jest.clearAllMocks();
  resetIOSLaunch();
  resetAndroidLaunch();
  clearPendingHQDestinationForTesting();
  (PushNotificationIOS as any).FetchResult = {NoData: 'noData'};
  NativeModules.PushNotifications = androidNative;
  androidNative.token.mockResolvedValue(null);
  androidNative.initial.mockResolvedValue(null);
});

afterEach(() => {
  delete NativeModules.PushNotifications;
  DeviceEventEmitter.removeAllListeners('onPushToken');
  DeviceEventEmitter.removeAllListeners('onPushTap');
  DeviceEventEmitter.removeAllListeners('onPushReply');
});

test('PHP2-005 iOS and Android push tap handlers accept hq-highlight notifications and route to target pane, session, or HQ screen', async () => {
  // 1. iOS push handler accepts hq-highlight with hq:* pane, empty pane, %pane, and native sessionId.
  (Platform as {OS: string}).OS = 'ios';
  const iosListeners: Record<string, (v: any) => void> = {};
  (PushNotificationIOS.addEventListener as jest.Mock).mockImplementation((name, cb) => {
    iosListeners[name] = cb;
  });

  const iosTap = jest.fn();
  const stopIOS = await setupIOSPush(iosTap, jest.fn(), jest.fn());

  iosListeners.notification({
    getData: () => ({
      kind: 'hq-highlight',
      pane: 'hq:proposal:prop-1',
      server: 'Studio',
      serverId: 'srv-1',
      userInteraction: true,
      gtmuxResponseId: 'ios-hq-1',
    }),
    getActionIdentifier: () => undefined,
    finish: jest.fn(),
  });
  expect(iosTap).toHaveBeenCalledWith('hq:proposal:prop-1', 'Studio', {
    serverId: 'srv-1',
    kind: 'hq-highlight',
  });

  iosListeners.notification({
    getData: () => ({
      kind: 'hq-highlight',
      pane: '',
      server: 'Studio',
      serverId: 'srv-1',
      userInteraction: true,
      gtmuxResponseId: 'ios-hq-2',
    }),
    getActionIdentifier: () => undefined,
    finish: jest.fn(),
  });
  expect(iosTap).toHaveBeenCalledWith('hq:overview', 'Studio', {
    serverId: 'srv-1',
    kind: 'hq-highlight',
  });

  iosListeners.notification({
    getData: () => ({
      kind: 'hq-highlight',
      pane: '%9',
      server: 'Studio',
      serverId: 'srv-1',
      userInteraction: true,
      gtmuxResponseId: 'ios-hq-3',
    }),
    getActionIdentifier: () => undefined,
    finish: jest.fn(),
  });
  expect(iosTap).toHaveBeenCalledWith('%9', 'Studio', {
    serverId: 'srv-1',
    kind: 'hq-highlight',
  });
  stopIOS();

  // 2. Android push handler accepts hq:* and empty-pane hq-highlight while still rejecting invalid pane names.
  (Platform as {OS: string}).OS = 'android';
  const androidTap = jest.fn();
  const stopAndroid = await setupAndroidPush(androidTap, jest.fn(), jest.fn());

  DeviceEventEmitter.emit('onPushTap', {
    kind: 'hq-highlight',
    pane: 'hq:matter:m-42',
    server: 'Studio',
    serverId: 'srv-1',
  });
  expect(androidTap).toHaveBeenLastCalledWith('hq:matter:m-42', 'Studio', {
    serverId: 'srv-1',
    kind: 'hq-highlight',
  });

  DeviceEventEmitter.emit('onPushTap', {
    kind: 'hq-highlight',
    pane: '',
    server: 'Studio',
    serverId: 'srv-1',
  });
  expect(androidTap).toHaveBeenLastCalledWith('hq:overview', 'Studio', {
    serverId: 'srv-1',
    kind: 'hq-highlight',
  });

  DeviceEventEmitter.emit('onPushTap', {
    kind: 'hq-highlight',
    pane: '%12',
    server: 'Studio',
    serverId: 'srv-1',
  });
  expect(androidTap).toHaveBeenLastCalledWith('%12', 'Studio', {
    serverId: 'srv-1',
    kind: 'hq-highlight',
  });

  const beforeInvalid = androidTap.mock.calls.length;
  DeviceEventEmitter.emit('onPushTap', {
    pane: 'not-a-valid-pane',
    server: 'Studio',
    serverId: 'srv-1',
  });
  expect(androidTap).toHaveBeenCalledTimes(beforeInvalid);
  stopAndroid();

  // 3. App deep-link routing opens HQ for hq:* / empty-pane hq-highlight, and target pane/session when present.
  expect(parseHQHighlightTarget('hq:overview', 'hq-highlight')).toEqual({kind: 'overview'});
  expect(parseHQHighlightTarget('hq:matter:m-42', 'hq-highlight')).toEqual({kind: 'matter', id: 'm-42'});
  expect(parseHQHighlightTarget('hq:proposal:prop-1', 'hq-highlight')).toEqual({kind: 'proposal', id: 'prop-1'});
  expect(parseHQHighlightTarget('', 'hq-highlight')).toEqual({kind: 'overview'});
  expect(parseHQHighlightTarget('%9', 'hq-highlight')).toBeNull();

  const hqAgent = makeAgent({pane_id: '%1', role: 'supervisor', agent: 'Codex', session: 'hq'});
  const worker9 = makeAgent({pane_id: '%9', session: 'feature-x'});
  const nativeSess = makeAgent({
    pane_id: '',
    source: 'native',
    session_id: 'sess-9',
    home_id: 'home-1',
    can_read_conversation: true,
  });
  const select = jest.fn();

  openWorkspacePane([hqAgent, worker9, nativeSess], select, 'en', 'hq:proposal:prop-1', undefined, undefined, 'hq-highlight');
  expect(select).toHaveBeenLastCalledWith({kind: 'hq', agent: hqAgent});

  openWorkspacePane([hqAgent, worker9, nativeSess], select, 'en', 'hq:matter:m-42', undefined, undefined, 'hq-highlight');
  expect(select).toHaveBeenLastCalledWith({kind: 'hq', agent: hqAgent});

  openWorkspacePane([hqAgent, worker9, nativeSess], select, 'en', '', undefined, undefined, 'hq-highlight');
  expect(select).toHaveBeenLastCalledWith({kind: 'hq', agent: hqAgent});

  openWorkspacePane([hqAgent, worker9, nativeSess], select, 'en', '%9', undefined, undefined, 'hq-highlight');
  expect(select).toHaveBeenLastCalledWith({kind: 'pane', agent: worker9});

  openWorkspacePane([hqAgent, worker9, nativeSess], select, 'en', '', 'sess-9', 'home-1', 'hq-highlight');
  expect(select).toHaveBeenLastCalledWith({kind: 'pane', agent: nativeSess});
});
