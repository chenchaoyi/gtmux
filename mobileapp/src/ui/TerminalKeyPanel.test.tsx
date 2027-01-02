import React from 'react';
import * as RN from 'react-native';
import {Text} from 'react-native';
import Svg from 'react-native-svg';
import {Haptics} from '../native/haptics';
import renderer, {act} from 'react-test-renderer';
import {TerminalKeyPanel} from './TerminalKeyPanel';
import {useTerminalKeys, type InputCapabilities, type KeyResult, type SendKey} from './terminalKeys';
import {paletteFor} from './theme';
import catalog from '../api/terminalKeysCatalog.json';
import type {SendPayload} from '../api/client';

test('compact keycaps send canonical keys, clear one-shot modifiers and keep function keys reachable', async () => {
  const send = jest.fn(async (_payload: SendPayload) => ({ok: true as const}));
  const load = async (): Promise<InputCapabilities> => ({
    version: 1,
    can_input: true,
    context: {
      boot: 'b',
      pane_binding: 'p',
      proof: 's',
      expires_at: Date.now() / 1000 + 120,
    },
    retry_seconds: 120,
    actions: [],
    keys: catalog.keys as InputCapabilities['keys'],
  });
  function Harness() {
    const control = useTerminalKeys('fixture|%54', true, load, send);
    return (
      <TerminalKeyPanel
        visible
        enabled
        pane="%54"
        pal={paletteFor('light')}
        lang="en"
        onClose={() => {}}
        control={control}
      />
    );
  }
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<Harness />);
  });
  const button = (id: string) =>
    tree.root.find(
      n => n.props.testID === id && typeof n.props.onPress === 'function',
    );
  try {
    expect(
      button('terminal-key-PageDown').findByType(Text).props.children,
    ).toBe('PgDn');
    expect(button('terminal-key-Backspace').props.accessibilityLabel).toBe(
      'Backspace',
    );
    act(() => button('terminal-modifier-control').props.onPress());
    expect(
      button('terminal-modifier-control').props.accessibilityState.selected,
    ).toBe(true);
    await act(async () => button('terminal-key-PageDown').props.onPress());
    expect(send.mock.calls[0][0]).toMatchObject({
      key_event: {key: 'PageDown', modifiers: ['control']},
    });
    expect(send.mock.calls[0][0]).not.toHaveProperty('enter');
    expect(
      button('terminal-modifier-control').props.accessibilityState.selected,
    ).toBe(false);
    act(() => button('terminal-category-function').props.onPress());
    await act(async () => button('terminal-key-F2').props.onPress());
    expect(send.mock.calls[1][0]).toMatchObject({
      key_event: {key: 'F2', modifiers: []},
    });
  } finally {
    act(() => tree.unmount());
  }
});

test('PKL-002 TerminalKeyPanel keeps steady height across tabs and pins modifiers and category tabs above ScrollView', async () => {
  const dimSpy = jest.spyOn(RN.Dimensions, 'get').mockReturnValue({
    width: 393,
    height: 852,
    scale: 3,
    fontScale: 1,
  });
  const load = async (): Promise<InputCapabilities> => ({
    version: 1,
    can_input: true,
    context: {
      boot: 'b',
      pane_binding: 'p',
      proof: 's',
      expires_at: Date.now() / 1000 + 120,
    },
    retry_seconds: 120,
    actions: [],
    keys: catalog.keys as InputCapabilities['keys'],
  });
  function Harness() {
    const control = useTerminalKeys('fixture|%54', true, load, async () => ({ok: true as const}));
    return (
      <TerminalKeyPanel
        visible
        enabled
        pane="%54"
        pal={paletteFor('light')}
        lang="en"
        onClose={() => {}}
        control={control}
      />
    );
  }
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<Harness />);
  });
  try {
    const panel = tree.root.findByProps({testID: 'terminal-keys-panel'});
    const panelStyle = Object.assign({}, ...(Array.isArray(panel.props.style) ? panel.props.style : [panel.props.style]));
    expect(typeof panelStyle.height).toBe('number');
    expect(panelStyle.height).toBeGreaterThanOrEqual(260);

    // Modifiers and category tabs are pinned outside ScrollView under normal Dynamic Type.
    const scroll = tree.root.findByProps({testID: 'terminal-keys-scroll'});
    expect(scroll.findAllByProps({testID: 'terminal-modifier-control'})).toHaveLength(0);
    expect(scroll.findAllByProps({testID: 'terminal-category-characters'})).toHaveLength(0);
    expect(tree.root.findByProps({testID: 'terminal-keys-chrome'}).findByProps({testID: 'terminal-modifier-control'})).toBeTruthy();

    // Switching to Characters keeps identical panel height and renders character keys inside ScrollView.
    act(() => tree.root.findByProps({testID: 'terminal-category-characters'}).props.onPress());
    const panelAfter = tree.root.findByProps({testID: 'terminal-keys-panel'});
    const panelAfterStyle = Object.assign({}, ...(Array.isArray(panelAfter.props.style) ? panelAfter.props.style : [panelAfter.props.style]));
    expect(panelAfterStyle.height).toBe(panelStyle.height);
    expect(tree.root.findByProps({testID: 'terminal-keys-scroll'}).findByProps({testID: 'terminal-key-a'})).toBeTruthy();
  } finally {
    act(() => tree.unmount());
    dimSpy.mockRestore();
  }
});

test('P1C-001 Mobile TerminalKeyPanel renders pinned quick-combo bar (Ctrl+C/D/L/R) and dispatches one-tap control events', async () => {
  const send = jest.fn(async (_payload: SendPayload) => ({ok: true as const}));
  const load = async (): Promise<InputCapabilities> => ({
    version: 1,
    can_input: true,
    context: {
      boot: 'b',
      pane_binding: 'p',
      proof: 's',
      expires_at: Date.now() / 1000 + 120,
    },
    retry_seconds: 120,
    actions: [],
    keys: catalog.keys as InputCapabilities['keys'],
  });
  function Harness() {
    const control = useTerminalKeys('fixture|%55', true, load, send);
    return (
      <TerminalKeyPanel
        visible
        enabled
        pane="%55"
        pal={paletteFor('light')}
        lang="en"
        onClose={() => {}}
        control={control}
      />
    );
  }
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<Harness />);
  });
  const btn = (id: string) =>
    tree.root.find(n => n.props.testID === id && typeof n.props.onPress === 'function');
  try {
    const chrome = tree.root.findByProps({testID: 'terminal-keys-chrome'});
    expect(chrome.findByProps({testID: 'terminal-quick-combos'})).toBeTruthy();
    await act(async () => btn('terminal-quick-ctrl-c').props.onPress());
    await act(async () => btn('terminal-quick-ctrl-l').props.onPress());
    expect(send.mock.calls[0][0]).toMatchObject({key_event: {key: 'c', modifiers: ['control']}});
    expect(send.mock.calls[1][0]).toMatchObject({key_event: {key: 'l', modifiers: ['control']}});
  } finally {
    act(() => tree.unmount());
  }
});

async function openPanel(send: SendKey, lang: 'en' | 'zh') {
  const load = async (): Promise<InputCapabilities> => ({
    version: 1, can_input: true, actions: [], retry_seconds: 120,
    context: {boot: 'b', pane_binding: 'p', proof: 's', expires_at: Date.now() / 1000 + 120},
    keys: catalog.keys as InputCapabilities['keys'],
  });
  function Harness() {
    const control = useTerminalKeys('fixture|%54', true, load, send);
    return <TerminalKeyPanel visible enabled pane="%54" pal={paletteFor('dark')}
      lang={lang} onClose={() => {}} control={control} />;
  }
  let tree!: renderer.ReactTestRenderer;
  await act(async () => { tree = renderer.create(<Harness />); });
  const find = (testID: string) => tree.root.findByProps({testID});
  const press = (id: string) => act(() => { find(id).props.onPress(); });
  const status = () => find('terminal-key-status').props.accessibilityLabel;
  return {find, press, status, close: () => act(() => tree.unmount())};
}

test('TKP-001 shortcuts show their purpose and pin the actual chord through acknowledgement', async () => {
  const tick = jest.spyOn(Haptics, 'select');
  let resolve!: (value: KeyResult) => void;
  const send = jest.fn((_payload: SendPayload) => new Promise<KeyResult>(r => {resolve = r;}));
  const {find, press, status, close} = await openPanel(send, 'en');
  try {
    for (const [letter, purpose] of [['c', 'Interrupt'], ['d', 'End input'], ['l', 'Clear'], ['r', 'History']]) {
      const tile = find('terminal-quick-ctrl-' + letter);
      expect(tile.findAllByType(Svg)).toHaveLength(1);
      expect(tile.findAllByType(Text).map(t => t.props.children)).toContain(purpose);
      expect(tile.props.accessibilityLabel).toContain('Ctrl + ' + letter.toUpperCase());
    }
    expect(find('terminal-key-Home').findAllByType(Svg)).toHaveLength(1);
    press('terminal-modifier-shift');
    expect(status()).toContain('Shift + …');
    expect(send).not.toHaveBeenCalled();
    tick.mockClear();
    press('terminal-quick-ctrl-c');
    expect(tick).toHaveBeenCalledTimes(1);
    expect(send).toHaveBeenCalledTimes(1);
    expect(send.mock.calls[0][0].key_event).toEqual({key: 'c', modifiers: ['control']});
    expect(status()).toMatch(/Sending.*Ctrl \+ C/);
    expect(find('terminal-keys-scroll').findAllByProps({testID: 'terminal-key-status'})).toHaveLength(0);
    await act(async () => resolve({ok: true}));
    expect(status()).toMatch(/Sent.*Ctrl \+ C/);
    expect(find('terminal-modifier-shift').props.accessibilityState.selected).toBe(false);
    press('terminal-modifier-control');
    expect(status()).toContain('Ctrl + …');
    expect(status()).not.toContain('Sent');
  } finally {
    close();
    tick.mockRestore();
  }
});

test('TKP-002 constrained layouts keep Chinese uncertainty recovery visible without replay', async () => {
  const dimensions = jest.spyOn(RN.Dimensions, 'get').mockReturnValue({
    width: 320, height: 375, scale: 2, fontScale: 1.8,
  });
  const send = jest.fn(async () => ({ok: false as const, reason: 'network'}));
  const {find, press, status, close} = await openPanel(send, 'zh');
  try {
    const scroll = find('terminal-keys-scroll');
    expect(scroll.findByProps({testID: 'terminal-modifier-control'})).toBeTruthy();
    expect(scroll.findAllByProps({testID: 'terminal-keys-close'})).toHaveLength(0);
    expect(find('terminal-quick-ctrl-c').props.accessibilityLabel).toContain('中断');
    for (const id of ['terminal-key-Backspace', 'terminal-key-Enter', 'terminal-key-Space']) {
      const style = RN.StyleSheet.flatten(find(id).props.style);
      expect(style.width).toBeGreaterThanOrEqual(44);
      expect(style.minHeight).toBeGreaterThanOrEqual(44);
    }
    press('terminal-category-characters');
    press('terminal-modifier-control');
    await act(async () => { find('terminal-key-a').props.onPress(); });
    expect(status()).toMatch(/未确认.*Ctrl \+ A/);
    expect(find('terminal-key-a').props.disabled).toBe(true);
    for (const testID of ['terminal-key-status', 'terminal-key-retry', 'terminal-key-resume']) {
      expect(find(testID)).toBeTruthy();
      expect(scroll.findAllByProps({testID})).toHaveLength(0);
    }
    press('terminal-key-resume');
    expect(send).toHaveBeenCalledTimes(1);
    expect(status()).not.toContain('未确认');
    expect(find('terminal-key-a').props.disabled).toBe(false);
  } finally {
    close();
    dimensions.mockRestore();
  }
});
