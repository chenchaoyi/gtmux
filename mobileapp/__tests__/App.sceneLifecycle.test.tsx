import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {Dimensions, NativeModules, StyleSheet, View} from 'react-native';
import PushNotificationIOS from '@react-native-community/push-notification-ios';
import App from '../App';
import {useApp} from '../src/state/AppContext';
import {loadServers, saveServers, ServerStore} from '../src/pairing/store';
import {resetLaunchNotificationForTesting} from '../src/push';
import {Debug} from '../src/debug';
import {RadarPanel} from '../src/screens/RadarPanel';

jest.mock('react-native-safe-area-context/src/NativeSafeAreaProvider', () => ({NativeSafeAreaProvider: 'NativeSafeAreaProvider'}));
jest.mock('react-native-safe-area-context', () => ({
  ...jest.requireActual('react-native-safe-area-context/jest/mock').default,
  ...jest.requireActual('react-native-safe-area-context/src/SafeAreaContext'),
}));
jest.mock('@react-navigation/native-stack', () => ({
  createNativeStackNavigator: () => ({
    Navigator: ({children}: any) => children,
    Screen: ({name, component: Component}: any) => name === 'Radar' ? <Component /> : null,
  }),
}));
jest.mock('../src/pairing/store', () => ({
  ...jest.requireActual('../src/pairing/store'), loadServers: jest.fn(), saveServers: jest.fn(),
}));
jest.mock('../src/state/AgentsContext', () => ({
  AgentsProvider: ({children, base}: any) => {
    mockApp = require('../src/state/AppContext').useApp();
    require('react').useEffect(() => {mockMounts.push(base); return () => {mockUnmounts.push(base);};}, [base]);
    return children;
  },
  useAgents: () => ({
    agents: mockAgents,
    client: {
      usage: jest.fn().mockResolvedValue(null),
      host: jest.fn().mockResolvedValue({ok: true, info: {capabilities: {desktop_focus: true}}}),
      shareStatus: jest.fn().mockResolvedValue({all: true, input: true}),
    },
    connected: true,
    error: null,
    isGuest: false,
    demo: false,
    refresh: jest.fn(),
  }),
}));
jest.mock('../src/screens/DetailScreen', () => ({
  DetailScreen: () => null,
  DetailView: ({agent}: any) => {
    const {activeUrl} = require('../src/state/AppContext').useApp();
    require('react').useEffect(() => { mockOpened.push([activeUrl, agent.pane_id]); }, [activeUrl, agent.pane_id]);
    return null;
  },
}));
jest.mock('../src/usage/UsageWidgetBridge', () => ({
  UsageWidgetBridge: () => null,
  useUsageWidgetContext: () => { mockApp = require('../src/state/AppContext').useApp(); },
}));
jest.mock('@react-navigation/native', () => {
  const R = require('react');
  const ref = jest.requireActual('@react-navigation/core').createNavigationContainerRef();
  return {
    NavigationContainer: ({children}: any) => {
      const {activeUrl} = require('../src/state/AppContext').useApp();
      R.useLayoutEffect(() => {
        ref.current = {
          isReady: () => true,
          getCurrentRoute: () => ({name: 'Radar'}),
          dispatch: jest.fn(),
          navigate: (route: string, params: any) => mockNavigate(activeUrl, route, params),
          addListener: (name: string, cb: () => void) => {
            if (name === 'ready') mockReadyListeners.add(cb);
            return () => mockReadyListeners.delete(cb);
          },
        };
        for (const cb of mockReadyListeners) cb();
        return () => {ref.current = null; mockReadyListeners.clear();};
      }, [activeUrl]);
      return children;
    },
    StackActions: {popToTop: () => ({type: 'POP_TO_TOP'})},
    useNavigationContainerRef: () => ref,
    NavigationContext: R.createContext(undefined),
    useNavigation: () => ({navigate: jest.fn(), goBack: jest.fn()}),
    DefaultTheme: {colors: {}},
    DarkTheme: {colors: {}},
  };
});

const home = {url: 'https://home.test', token: 'fixture', name: 'Home'};
const office = {url: 'https://office.test', token: 'fixture', name: 'Office'};
const studio = {url: 'https://studio.test', token: 'fixture', name: 'Studio'};

let mockApp: ReturnType<typeof useApp>;
let mockAgents: any[] = [];
const mockMounts: string[] = [];
const mockUnmounts: string[] = [];
const mockOpened: Array<[string | null, string]> = [];
const mockNavigate = jest.fn();
const mockReadyListeners = new Set<() => void>();
const listeners: Record<string, (value: any) => void> = {};
const saves: {store: ServerStore; resolve: () => void; reject: (error: Error) => void}[] = [];
const nativeBefore = NativeModules.GtmuxNotificationResponses;
const debugBefore = {...Debug};
const originalWindow = Dimensions.get('window');
let tree: renderer.ReactTestRenderer | undefined;

beforeEach(() => {
  jest.clearAllMocks();
  resetLaunchNotificationForTesting();
  mockAgents = [];
  saves.length = 0;
  mockMounts.length = 0;
  mockUnmounts.length = 0;
  mockOpened.length = 0;
  mockReadyListeners.clear();
  Dimensions.set({window: {...originalWindow, width: 393, height: 852}, screen: originalWindow});
  (loadServers as jest.Mock).mockResolvedValue({servers: [home, office, studio], activeUrl: home.url});
  (saveServers as jest.Mock).mockImplementation((store: ServerStore) => new Promise<void>((resolve, reject) => saves.push({store, resolve, reject})));
  NativeModules.GtmuxNotificationResponses = {
    drain: jest.fn().mockResolvedValue([]),
    acknowledge: jest.fn(),
    pendingSceneLinks: jest.fn().mockResolvedValue([]),
    acknowledgeSceneLink: jest.fn(),
  };
  Object.assign(Debug, {skipWhatsNew: true, noPush: false, logNet: false, pairUrl: '', pairToken: '', seedServers: '', resetServers: false, shotMode: false});
  (PushNotificationIOS as any).FetchResult = {NoData: 'noData'};
  (PushNotificationIOS.getInitialNotification as jest.Mock).mockResolvedValue(null);
  (PushNotificationIOS.addEventListener as jest.Mock).mockImplementation((name, cb) => { listeners[name] = cb; });
});

afterEach(async () => {
  await act(async () => tree?.unmount());
  tree = undefined;
  NativeModules.GtmuxNotificationResponses = nativeBefore;
  Object.assign(Debug, debugBefore);
  Dimensions.set({window: originalWindow, screen: originalWindow});
  jest.restoreAllMocks();
});

async function mount() {
  await act(async () => { tree = renderer.create(<App />); });
  expect(mockApp.activeUrl).toBe(home.url);
}

async function visual(width = 393, height = 852) {
  await act(async () => {
    tree!.root.findByType('NativeSafeAreaProvider' as never).props.onInsetsChange({
      nativeEvent: {
        frame: {x: 0, y: 0, width, height},
        insets: {top: 59, right: 0, bottom: 34, left: 0},
      },
    });
  });
}

async function rootLayout(width: number, height: number) {
  await act(async () => {
    tree!.root.findAllByType(View).find(n => n.props.testID === 'window-metrics-root')!.props.onLayout({
      nativeEvent: {layout: {x: 0, y: 0, width, height}},
    });
  });
}

async function tap(id: string, server: string, pane = '%12') {
  await act(async () => {
    listeners.notification({
      getData: () => ({pane, server, userInteraction: true, gtmuxResponseId: id}),
      finish: jest.fn(),
    });
  });
}

test('generation-checked cross-server handoff never routes on the old workspace and drops superseded intents', async () => {
  await mount();
  await tap('older-office', 'Office', '%21');
  await tap('newer-studio', 'Studio', '%31');
  expect(saves).toHaveLength(1);
  expect(saves[0].store.activeUrl).toBe(office.url);
  expect(mockNavigate).not.toHaveBeenCalled();

  await act(async () => saves[0].resolve());
  expect(saves).toHaveLength(2);
  expect(mockApp.activeUrl).toBe(office.url);
  await visual();
  expect(mockNavigate).not.toHaveBeenCalled();

  await act(async () => saves[1].resolve());
  expect(mockApp.activeUrl).toBe(studio.url);
  await visual();
  expect(mockNavigate).toHaveBeenCalledTimes(1);
  expect(mockNavigate).toHaveBeenLastCalledWith(
    studio.url,
    'Detail',
    expect.objectContaining({agent: expect.objectContaining({pane_id: '%31'})}),
  );
});

test('failed cross-server selection is discarded and cannot replay on a later manual switch', async () => {
  await mount();
  await tap('failed-office', 'Office', '%21');
  await act(async () => saves[0].reject(new Error('controlled Keychain failure')));
  expect(mockApp.activeUrl).toBe(home.url);
  await visual();
  expect(mockNavigate).not.toHaveBeenCalled();

  let selection!: Promise<void>;
  await act(async () => { selection = mockApp.selectServer(office.url); });
  await act(async () => saves[1].resolve());
  await selection;
  await visual();
  expect(mockNavigate).not.toHaveBeenCalled();
});

test('live root resize switches shell layout even when RN Dimensions stays at phone width', async () => {
  await mount();
  await visual(393, 852);
  expect(tree!.root.findAllByType(RadarPanel).some(n => n.props.variant === 'screen')).toBe(true);
  await rootLayout(951, 669);
  expect(Dimensions.get('window').width).toBe(393);
  const sidebarPanel = tree!.root.findAllByType(RadarPanel).find(n => n.props.variant === 'sidebar');
  expect(sidebarPanel).toBeDefined();
  expect(StyleSheet.flatten(sidebarPanel!.parent!.props.style).width).toBe(280);
});
