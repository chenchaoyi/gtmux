import {NativeModules, Platform} from 'react-native';
import PushNotificationIOS from '@react-native-community/push-notification-ios';
import {Agent} from '../api/types';
import {PairedMac} from '../pairing/qr';
import {sourceForPush} from '../pairing/store';
import {isWorkerRow, summarizeActivityTally} from '../state/activityItems';
import {LiveActivity, resetLiveActivityTrackingForTesting} from '../native/liveActivity';
import {resetLaunchNotificationForTesting, setupPush} from './index';
import {
  resetLaunchNotificationForTesting as resetAndroidLaunch,
  setupPush as setupAndroidPush,
} from './index.android';
import {alertBannerColorKey, formatAlertBannerText, parsePaneDeepLink} from './deepLink';

const mockIOSListeners: Record<string, (e: any) => void> = {};

jest.mock('react-native', () => {
  const actualPlatform = {OS: 'ios'};
  return {
    Platform: actualPlatform,
    AppState: {addEventListener: jest.fn(() => ({remove: jest.fn()}))},
    NativeEventEmitter: jest.fn().mockImplementation(() => ({
      addListener: jest.fn((name: string, cb: (e: any) => void) => {
        mockIOSListeners[name] = cb;
        return {remove: jest.fn()};
      }),
    })),
    NativeModules: {
      LiveActivityModule: {
        areEnabled: jest.fn(async () => true),
        getPushToken: jest.fn(async () => ''),
        getPushTokenForServer: jest.fn(async () => 'tok-srv-1'),
        getPushToStartToken: jest.fn(async () => 'pts-token-1'),
        start: jest.fn(async () => 'act-1'),
        update: jest.fn(),
        end: jest.fn(),
        endForServer: jest.fn(),
      },
      GtmuxNotificationResponses: {
        drain: jest.fn(async () => []),
        acknowledge: jest.fn(),
        setActiveTarget: jest.fn(),
        registerRichCategories: jest.fn(),
      },
      PushNotifications: {
        token: jest.fn(async () => null),
        cachedToken: jest.fn(async () => 'cached-fcm'),
        initial: jest.fn(async () => null),
        badge: jest.fn(),
        setActiveTarget: jest.fn(),
        syncStatusNotification: jest.fn(),
        clearStatusNotification: jest.fn(),
      },
    },
  };
});

jest.mock('react-native-keychain', () => ({
  setGenericPassword: jest.fn(async () => true),
  getGenericPassword: jest.fn(async () => false),
}));

jest.mock('@react-native-community/push-notification-ios', () => ({
  __esModule: true,
  default: {
    addEventListener: jest.fn(),
    removeEventListener: jest.fn(),
    setNotificationCategories: jest.fn(),
    requestPermissions: jest.fn(async () => ({})),
    checkPermissions: jest.fn(cb => cb({authorizationStatus: 2})),
    getInitialNotification: jest.fn(async () => null),
    FetchResult: {NoData: 'noData'},
  },
}));

const makeAgent = (over: Partial<Agent>): Agent =>
  ({
    pane_id: '%1',
    session: 'work',
    window: '',
    pane: '',
    loc: 'work:0.0',
    agent: 'Claude Code',
    status: 'working',
    task: '',
    latest: false,
    activity: false,
    source: 'tmux',
    ...over,
  }) as Agent;

beforeEach(() => {
  (Platform as {OS: string}).OS = 'ios';
  resetLiveActivityTrackingForTesting();
  resetLaunchNotificationForTesting();
  resetAndroidLaunch();
  jest.clearAllMocks();
});

test('LAN-M01 summarizeActivityTally aligns newest waiter headline, excludes statusOnlyDesktop, and counts errored/bg/running', () => {
  const desktopStatusOnly = makeAgent({
    pane_id: '',
    source: 'native',
    client: 'chatgpt_desktop',
    follow: {hq: false, notify: false, state: 'available'},
    status: 'waiting',
    since: 9999,
  } as unknown as Partial<Agent>);
  const olderWait = makeAgent({pane_id: '%1', session: 'alpha', status: 'waiting', task: 'Old prompt', since: 100, agent: 'Claude Code'});
  const newerWait = makeAgent({pane_id: '%2', session: 'beta', status: 'waiting', task: 'New prompt', since: 500, agent: 'Codex'});
  const errRow = makeAgent({pane_id: '%3', session: 'err', status: 'idle', error: true, task: 'Build failed', since: 400, agent: 'Gemini'});
  const bgRow = makeAgent({pane_id: '%4', session: 'bg', status: 'idle', bg: true, task: 'Watcher', since: 300, agent: 'OpenCode'});
  const runRow = makeAgent({pane_id: '%5', session: 'run', status: 'running', task: 'Dev server', since: 200, agent: 'Antigravity'});

  expect(isWorkerRow(desktopStatusOnly)).toBe(false);

  const summary = summarizeActivityTally([desktopStatusOnly, olderWait, newerWait, errRow, bgRow, runRow]);
  expect(summary.waiting).toBe(2);
  expect(summary.errored).toBe(1);
  expect(summary.bg).toBe(1);
  expect(summary.running).toBe(1);
  expect(summary.waitingSession).toBe('beta');
  expect(summary.waitingTitle).toBe('New prompt');
  expect(summary.waitingPane).toBe('%2');
  expect(summary.waitingAgent).toBe('codex');
  expect(summary.items[0]).toEqual({title: 'New prompt', status: 'waiting', since: 500, paneId: '%2', agent: 'codex'});
  expect(summary.items[2].status).toBe('error');
  expect(summary.more).toBe(2);
});

test('LAN-M01 LiveActivity cold-start stop and listeners never depend on JS started memory flag', async () => {
  // Even without a prior start() in this process, stop() and empty sync() reach native end().
  LiveActivity.stop();
  expect(NativeModules.LiveActivityModule.end).toHaveBeenCalledTimes(1);

  LiveActivity.sync(0, 0, 0, '', '', [], 0, 'Studio', {serverId: 'srv-1'});
  expect(NativeModules.LiveActivityModule.endForServer).toHaveBeenCalledWith('Studio', 'srv-1');

  const onTok = jest.fn();
  const unsubTok = LiveActivity.onPushToken(onTok, 'Studio', 'srv-1');
  await new Promise(resolve => setImmediate(resolve));
  expect(onTok).toHaveBeenCalledWith({token: 'tok-srv-1', server: 'Studio', serverId: 'srv-1'});
  unsubTok();

  const onPts = jest.fn();
  const unsubPts = LiveActivity.onPushToStartToken(onPts);
  await new Promise(resolve => setImmediate(resolve));
  expect(onPts).toHaveBeenCalledWith('pts-token-1');
  unsubPts();

  const onState = jest.fn();
  const unsubState = LiveActivity.onActivityStateChange(onState);
  mockIOSListeners.onActivityStateChange?.({state: 'dismissed', server: 'Studio', serverId: 'srv-1'});
  expect(onState).toHaveBeenCalledWith({state: 'dismissed', server: 'Studio', serverId: 'srv-1'});
  unsubState();
});

test('LAN-M02 sourceForPush disambiguates duplicate Mac names via serverId and setupPush handles gtmux-test, REPLY, SNOOZE, and Android independence', async () => {
  const macA: PairedMac = {url: 'https://a.example', token: 'ta', name: 'MacBook Pro', scope: 'owner', serverId: 'srv-a'};
  const macB: PairedMac = {url: 'https://b.example', token: 'tb', name: 'MacBook Pro', scope: 'owner', serverId: 'srv-b'};
  expect(sourceForPush([macA, macB], 'MacBook Pro')).toBeNull();
  expect(sourceForPush([macA, macB], 'MacBook Pro', 'srv-b')).toEqual(macB);

  const listeners: Record<string, (v: any) => void> = {};
  (PushNotificationIOS.addEventListener as jest.Mock).mockImplementation((name, cb) => {
    listeners[name] = cb;
  });

  const onTap = jest.fn();
  const onReply = jest.fn();
  const teardown = await setupPush(onTap, jest.fn(), onReply);
  expect(NativeModules.GtmuxNotificationResponses.registerRichCategories).toHaveBeenCalled();

  // gtmux-test tap is ignored.
  listeners.notification({
    getData: () => ({pane: 'gtmux-test', server: 'MacBook Pro', serverId: 'srv-a', userInteraction: true, gtmuxResponseId: 'test-1'}),
    getActionIdentifier: () => undefined,
    finish: jest.fn(),
  });
  expect(onTap).not.toHaveBeenCalled();

  // Native session tap (empty pane, non-empty sessionId) dispatches with meta.
  listeners.notification({
    getData: () => ({pane: '', sessionId: 'sess-9', homeId: 'home-1', server: 'MacBook Pro', serverId: 'srv-b', userInteraction: true, gtmuxResponseId: 'nat-1'}),
    getActionIdentifier: () => undefined,
    finish: jest.fn(),
  });
  expect(onTap).toHaveBeenCalledWith('', 'MacBook Pro', {serverId: 'srv-b', sessionId: 'sess-9', homeId: 'home-1'});

  // Inline REPLY forwards userText with enter=true and promptId.
  listeners.notification({
    getData: () => ({pane: '%7', server: 'MacBook Pro', serverId: 'srv-b', promptId: 'pid-99', userText: 'ship it', userInteraction: true, gtmuxResponseId: 'rep-1'}),
    getActionIdentifier: () => 'REPLY',
    finish: jest.fn(),
  });
  expect(onReply).toHaveBeenCalledWith('%7', 'MacBook Pro', 'ship it', {enter: true, action: 'REPLY', serverId: 'srv-b', promptId: 'pid-99'});

  // SNOOZE_30M forwards snooze action.
  listeners.notification({
    getData: () => ({pane: '%7', server: 'MacBook Pro', serverId: 'srv-a', userInteraction: true, gtmuxResponseId: 'snz-1'}),
    getActionIdentifier: () => 'SNOOZE_30M',
    finish: jest.fn(),
  });
  expect(onReply).toHaveBeenCalledWith('%7', 'MacBook Pro', '', {action: 'SNOOZE_30M', serverId: 'srv-a'});
  teardown();

  // Android setupPush runs initial() independently even when token() fails, and honors AbortSignal.
  (Platform as {OS: string}).OS = 'android';
  (NativeModules.PushNotifications.token as jest.Mock).mockRejectedValueOnce(new Error('fcm down'));
  (NativeModules.PushNotifications.initial as jest.Mock).mockResolvedValueOnce({
    pane: '%12',
    server: 'Studio',
    serverId: 'srv-a',
  });
  const androidTap = jest.fn();
  const androidTeardown = await setupAndroidPush(androidTap, jest.fn(), jest.fn(), true, new AbortController().signal);
  expect(androidTap).toHaveBeenCalledWith('%12', 'Studio', {serverId: 'srv-a'});
  androidTeardown();

  const aborted = new AbortController();
  aborted.abort();
  const neverCalled = jest.fn();
  await setupAndroidPush(neverCalled, jest.fn(), jest.fn(), true, aborted.signal);
  expect(neverCalled).not.toHaveBeenCalled();
});

test('LAN-M03 parsePaneDeepLink and error alert banner formatting', () => {
  expect(parsePaneDeepLink('gtmux://pane?server=Studio&serverId=srv-1&pane=%257')).toEqual({
    pane: '%7',
    server: 'Studio',
    serverId: 'srv-1',
  });
  expect(parsePaneDeepLink('gtmux://usage')).toBeNull();
  expect(parsePaneDeepLink('gtmux://pane?pane=bad')).toBeNull();

  const t = (k: 'alertWaiting' | 'alertDone' | 'alertError' | 'anAgent') =>
    ({alertWaiting: 'needs you', alertDone: 'finished', alertError: 'hit an error', anAgent: 'agent'})[k];
  expect(alertBannerColorKey('error')).toBe('error');
  expect(
    formatAlertBannerText(
      {pane: '%4', kind: 'error', agent: 'Codex', loc: 'dev:0.0', task: 'deploy', error_text: 'rate limited'},
      t,
    ),
  ).toBe('Codex hit an error · rate limited');
});
