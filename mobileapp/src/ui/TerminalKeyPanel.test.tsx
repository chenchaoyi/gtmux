import React from 'react';
import * as RN from 'react-native';
import {Text} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {TerminalKeyPanel} from './TerminalKeyPanel';
import {useTerminalKeys, type InputCapabilities} from './terminalKeys';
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
