import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {SettingsScreen} from './SettingsScreen';
import {PickerSheet, SettingsGroup, SettingsRow} from '../ui/SettingsRow';
import {paletteFor} from '../ui/theme';
import {TestIds} from '../constants/testIds';
import {Linking, NativeModules, Platform, TouchableOpacity} from 'react-native';

const mockTheme = jest.fn();
let mockAppState: Record<string, any> = {};
let mockAgentsState: Record<string, any> = {};

function resetMocks() {
  mockAppState = {
    t: (key: string) => key,
    lang: 'en',
    pal: paletteFor('light'),
    langPref: 'system',
    setLangPref: jest.fn(),
    mac: null,
    servers: [],
    removeServer: jest.fn(),
    pushEnabled: false,
    setPushEnabled: jest.fn(),
    pushKinds: {waiting: true, done: true},
    setPushKinds: jest.fn(),
    returnSends: true,
    setReturnSends: jest.fn(),
    defaultDetailMode: 'chat',
    setDefaultDetailMode: jest.fn(),
    themePref: 'system',
    setThemePref: mockTheme,
  };
  mockAgentsState = {isGuest: true, conn: 'offline', client: null};
}
resetMocks();

jest.mock('../state/AppContext', () => ({useApp: () => mockAppState}));
jest.mock('../state/AgentsContext', () => ({useAgents: () => mockAgentsState}));
jest.mock('./useRouteChoices', () => ({useRouteChoices: () => ({routes: [], loading: false, error: false, load: jest.fn()})}));
jest.mock('../state/hqMemory', () => ({readCopy: async () => null}));
jest.mock('../native/liveActivity', () => ({LiveActivity: {areEnabled: jest.fn().mockResolvedValue(true)}}));

beforeEach(() => {
  jest.clearAllMocks();
  resetMocks();
});

test('global color scheme lives in Appearance and uses the existing shared preference', async () => {
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {tree = renderer.create(<SettingsScreen navigation={{addListener: () => () => {}, goBack: jest.fn()}} />);});
  try {
    const group = tree.root.findAllByType(SettingsGroup).find(n => n.props.title === 'Appearance')!;
    expect(group).toBeDefined();
    const row = group.findAllByType(SettingsRow).find(n => n.props.label === 'Color scheme')!;
    expect(row.props.testID).toBe(TestIds.settings.appearance);
    const control = row.findByType(TouchableOpacity);
    expect(control.props.testID).toBe(TestIds.settings.appearance);
    expect(control.props.accessibilityLabel).toBe('Color scheme, system');
    expect(row.props.value).toBe('system'); expect(row.props.sub).toContain('throughout the app');
    expect(group.props.pal).toEqual(paletteFor('light'));
    act(() => row.props.onPress());
    const picker = tree.root.findAllByType(PickerSheet).find(n => n.props.visible && n.props.title === 'Appearance')!;
    expect(picker.props.options.map((o: {key: string}) => o.key)).toEqual(['system', 'light', 'dark']);
    for (const key of ['light', 'dark', 'system']) act(() => picker.props.onSelect(key));
    expect(mockTheme.mock.calls.map(c => c[0])).toEqual(['light', 'dark', 'system']);
    for (const other of tree.root.findAllByType(SettingsGroup).filter(n => n !== group)) {
      expect(other.findAllByType(SettingsRow).some(n => n.props.label === 'Color scheme')).toBe(false);
    }
  } finally {act(() => tree.unmount());}
});

test('SET-UX-004 warns when both alert kinds are off, exposes system settings entry, and names active server on removal', async () => {
  const origOS = Platform.OS;
  const openSettingsSpy = jest.spyOn(Linking, 'openSettings').mockResolvedValue();
  const prevPush = NativeModules.PushNotifications;
  try {
    mockAppState = {
      ...mockAppState,
      mac: {name: 'Mac Studio', url: 'https://studio.example', token: 'tok'},
      servers: [{name: 'Mac Studio', url: 'https://studio.example', token: 'tok'}],
      pushEnabled: true,
      pushKinds: {waiting: false, done: false},
    };
    mockAgentsState = {isGuest: false, conn: 'live', client: null};

    // 1. iOS: both alert kinds off -> paused warning, Live Activity row, named server removal.
    Object.defineProperty(Platform, 'OS', {value: 'ios', configurable: true});
    let tree!: renderer.ReactTestRenderer;
    await act(async () => {
      tree = renderer.create(<SettingsScreen navigation={{addListener: () => () => {}, goBack: jest.fn()}} />);
    });
    const pushRow = tree.root.findAllByType(SettingsRow).find(n => n.props.label === 'push')!;
    expect(pushRow.props.sub).toContain('All alert types are off');
    const liveRow = tree.root.findAllByType(SettingsRow).find(n => n.props.testID === TestIds.settings.liveActivity)!;
    expect(liveRow).toBeDefined();
    expect(liveRow.props.value).toBe('On');
    act(() => liveRow.props.onPress());
    expect(openSettingsSpy).toHaveBeenCalledTimes(1);
    const removeRow = tree.root.findAllByType(SettingsRow).find(n => n.props.testID === TestIds.settings.removeServer)!;
    expect(removeRow.props.label).toBe('Remove Mac Studio');
    act(() => tree.unmount());

    // 2. Android permission-denied: disables broken switch and offers System notification settings action.
    Object.defineProperty(Platform, 'OS', {value: 'android', configurable: true});
    NativeModules.PushNotifications = {status: jest.fn().mockResolvedValue({reason: 'permission-denied'})};
    await act(async () => {
      tree = renderer.create(<SettingsScreen navigation={{addListener: () => () => {}, goBack: jest.fn()}} />);
    });
    const androidPushRow = tree.root.findAllByType(SettingsRow).find(n => n.props.label === 'push')!;
    expect(androidPushRow.props.toggleDisabled).toBe(true);
    const sysRow = tree.root.findAllByType(SettingsRow).find(n => n.props.testID === TestIds.settings.androidNotifSettings)!;
    expect(sysRow).toBeDefined();
    act(() => sysRow.props.onPress());
    expect(openSettingsSpy).toHaveBeenCalledTimes(2);
    act(() => tree.unmount());
  } finally {
    Object.defineProperty(Platform, 'OS', {value: origOS, configurable: true});
    NativeModules.PushNotifications = prevPush;
    openSettingsSpy.mockRestore();
  }
});
