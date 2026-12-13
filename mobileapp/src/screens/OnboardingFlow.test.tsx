import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {BackHandler, Dimensions, StyleSheet, Text} from 'react-native';
import Clipboard from '@react-native-clipboard/clipboard';
import {PairingScreen} from './PairingScreen';
import {ScanScreen} from './ScanScreen';
import {TestIds} from '../constants/testIds';
import {makeT} from '../i18n';
import {paletteFor} from '../ui/theme';
import {useApp} from '../state/AppContext';
import {checkServer} from '../pairing/deadline';

jest.mock('./ScanScreen', () => ({ScanScreen: jest.fn(() => null)}));
jest.mock('../state/AppContext', () => ({useApp: jest.fn()}));
jest.mock('../pairing/deadline', () => ({checkServer: jest.fn(), PAIR_STEP_MS: 1000}));

let mockApp: any;
let backListeners: Array<() => boolean>;
let tree: renderer.ReactTestRenderer | null = null;
const realFetch = globalThis.fetch;

const byId = (id: string) => tree!.root.findByProps({testID: id});
const queryById = (id: string) => tree!.root.findAll(n => n.props.testID === id);
const allTexts = () =>
  tree!.root
    .findAllByType(Text)
    .map(n => (Array.isArray(n.props.children) ? n.props.children.join('') : String(n.props.children ?? '')))
    .join(' ');
const flush = async () => {
  await act(async () => {
    for (let i = 0; i < 8; i++) await Promise.resolve();
  });
};

beforeEach(() => {
  backListeners = [];
  jest.spyOn(BackHandler, 'addEventListener').mockImplementation((_event, handler) => {
    backListeners.push(handler as () => boolean);
    return {
      remove: () => {
        backListeners = backListeners.filter(h => h !== handler);
      },
    } as any;
  });
  (Clipboard.setString as jest.Mock).mockClear();
  (ScanScreen as unknown as jest.Mock).mockClear();
  (checkServer as jest.Mock).mockReset().mockResolvedValue('ok');
  mockApp = {
    lang: 'en',
    langPref: 'system',
    setLangPref: jest.fn(),
    themePref: 'system',
    setThemePref: jest.fn(),
    t: makeT('en'),
    pal: paletteFor('dark'),
    pair: jest.fn().mockResolvedValue(undefined),
    activeUrl: null,
  };
  (useApp as jest.Mock).mockImplementation(() => mockApp);
  globalThis.fetch = jest.fn().mockResolvedValue({
    ok: true,
    status: 200,
    json: () => Promise.resolve({token: 'enrolled-tok', scope: 'owner', serverName: 'Mac Studio'}),
  }) as any;
  Dimensions.set({window: {width: 390, height: 844, scale: 3, fontScale: 1}, screen: {width: 390, height: 844, scale: 3, fontScale: 1}});
});

afterEach(() => {
  act(() => {
    tree?.unmount();
  });
  tree = null;
  globalThis.fetch = realFetch;
  jest.restoreAllMocks();
});

test('first-run opens Welcome Hero with Get Started, View demo, and quick Language/Appearance sheet', async () => {
  const onDemo = jest.fn();
  await act(async () => {
    tree = renderer.create(<PairingScreen firstRun onDemo={onDemo} />);
  });
  expect(queryById(TestIds.pairing.getStarted).length).toBeGreaterThan(0);
  expect(queryById(TestIds.pairing.scan).length).toBe(0);
  expect(allTexts()).toContain('View demo');

  // Toggle quick preferences popover and change language and appearance.
  act(() => byId(TestIds.pairing.quickPrefs).props.onPress());
  expect(queryById('pairing-quick-prefs-sheet').length).toBeGreaterThan(0);
  act(() => byId('pairing-pref-lang-zh').props.onPress());
  act(() => byId('pairing-pref-theme-light').props.onPress());
  expect(mockApp.setLangPref).toHaveBeenCalledWith('zh');
  expect(mockApp.setThemePref).toHaveBeenCalledWith('light');

  // Returning users with existing servers jump directly to Connect choices.
  act(() => tree!.unmount());
  const onCancel = jest.fn();
  await act(async () => {
    tree = renderer.create(<PairingScreen firstRun={false} onCancel={onCancel} />);
  });
  expect(queryById(TestIds.pairing.getStarted).length).toBe(0);
  expect(queryById(TestIds.pairing.scan).length).toBeGreaterThan(0);
  expect(queryById(TestIds.pairing.manual).length).toBeGreaterThan(0);
});

test('progressive sheet transitions and Android hardware Back unwind guide, step, welcome, and dismiss', async () => {
  await act(async () => {
    tree = renderer.create(<PairingScreen firstRun />);
  });
  act(() => byId(TestIds.pairing.getStarted).props.onPress());
  act(() => byId(TestIds.pairing.scan).props.onPress());
  act(() => byId(TestIds.pairing.guideMacos).props.onPress());
  expect(queryById('pairing-guide-card-macos').length).toBeGreaterThan(0);

  // 1st hardware Back collapses the guide while staying on qr.
  act(() => {
    expect(backListeners[backListeners.length - 1]()).toBe(true);
  });
  expect(queryById('pairing-guide-card-macos').length).toBe(0);
  expect(queryById(TestIds.pairing.guideMacos).length).toBeGreaterThan(0);

  // 2nd hardware Back returns from qr to choose.
  act(() => {
    expect(backListeners[backListeners.length - 1]()).toBe(true);
  });
  expect(queryById(TestIds.pairing.scan).length).toBeGreaterThan(0);

  // 3rd hardware Back returns from choose to welcome on first run.
  act(() => {
    expect(backListeners[backListeners.length - 1]()).toBe(true);
  });
  expect(queryById(TestIds.pairing.getStarted).length).toBeGreaterThan(0);

  // Returning modal dismisses on choose -> Back.
  act(() => tree!.unmount());
  const onCancel = jest.fn();
  await act(async () => {
    tree = renderer.create(<PairingScreen firstRun={false} onCancel={onCancel} />);
  });
  act(() => {
    expect(backListeners[backListeners.length - 1]()).toBe(true);
  });
  expect(onCancel).toHaveBeenCalledTimes(1);
});

test('embedded QR step renders ScanScreen embedded and toggles macOS/Linux copyable setup guide', async () => {
  await act(async () => {
    tree = renderer.create(<PairingScreen firstRun={false} onCancel={jest.fn()} />);
  });
  act(() => byId(TestIds.pairing.scan).props.onPress());

  const scanNode = tree!.root.findByType(ScanScreen);
  expect(scanNode.props.embedded).toBe(true);
  expect(typeof scanNode.props.onSwitchManual).toBe('function');

  // Open macOS guide, copy command, verify feedback, then switch to Linux and collapse.
  act(() => byId(TestIds.pairing.guideMacos).props.onPress());
  expect(queryById('pairing-guide-card-macos').length).toBeGreaterThan(0);
  act(() => byId('pairing-guide-copy-macos-1').props.onPress());
  expect(Clipboard.setString).toHaveBeenCalledWith('gtmux pair');
  expect(allTexts()).toContain('Copied');

  act(() => byId(TestIds.pairing.guideLinux).props.onPress());
  expect(queryById('pairing-guide-card-linux').length).toBeGreaterThan(0);
  act(() => byId('pairing-guide-copy-linux-1').props.onPress());
  expect(Clipboard.setString).toHaveBeenCalledWith('curl -fsSL https://downloads.gtmux.ccy.dev/install.sh | sh');

  // Tapping active Linux pill collapses the card.
  act(() => byId(TestIds.pairing.guideLinux).props.onPress());
  expect(queryById('pairing-guide-card-linux').length).toBe(0);
});

test('smart manual entry auto-detects owner #c= link, hides token input, and applies optional custom host name', async () => {
  await act(async () => {
    tree = renderer.create(<PairingScreen firstRun={false} onCancel={jest.fn()} />);
  });
  act(() => byId(TestIds.pairing.manual).props.onPress());
  expect(queryById(TestIds.pairing.token).length).toBeGreaterThan(0);

  act(() => byId(TestIds.pairing.host).props.onChangeText('https://studio.example/p77/#c=CODE8899'));
  expect(queryById('pairing-link-detected').length).toBeGreaterThan(0);
  expect(queryById(TestIds.pairing.token).length).toBe(0);

  act(() => byId(TestIds.pairing.name).props.onChangeText('Work Studio'));
  act(() => byId(TestIds.pairing.connect).props.onPress());
  await flush();

  expect(globalThis.fetch).toHaveBeenCalledWith('https://studio.example/p77/api/enroll', expect.anything());
  expect(mockApp.pair).toHaveBeenCalledWith(
    expect.objectContaining({
      url: 'https://studio.example/p77',
      token: 'enrolled-tok',
      name: 'Work Studio',
      macName: 'Mac Studio',
      scope: 'owner',
    }),
    expect.any(Function),
  );
});

test('wide iPad viewport uses centered floating card layout while portrait phone docks sheet at bottom', async () => {
  Dimensions.set({window: {width: 820, height: 1180, scale: 2, fontScale: 1}, screen: {width: 820, height: 1180, scale: 2, fontScale: 1}});
  await act(async () => {
    tree = renderer.create(<PairingScreen firstRun={false} onCancel={jest.fn()} />);
  });
  const cardStyle = StyleSheet.flatten(byId('pairing-sheet-container').props.style);
  expect(cardStyle.maxWidth).toBe(440);
  expect(cardStyle.borderRadius).toBe(28);

  act(() => tree!.unmount());
  Dimensions.set({window: {width: 390, height: 844, scale: 3, fontScale: 1}, screen: {width: 390, height: 844, scale: 3, fontScale: 1}});
  await act(async () => {
    tree = renderer.create(<PairingScreen firstRun={false} onCancel={jest.fn()} />);
  });
  const sheetStyle = StyleSheet.flatten(byId('pairing-sheet-container').props.style);
  expect(sheetStyle.borderTopLeftRadius).toBe(28);
  expect(sheetStyle.borderTopRightRadius).toBe(28);
});
