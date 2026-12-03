import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {LiveTerminalModal} from './LiveTerminalModal';
import {paletteFor} from './theme';
import type {TerminalKeyController} from './terminalKeys';
import type {GtmuxClient} from '../api/client';

jest.mock('./NativeTerm', () => {
  const ReactActual = require('react');
  const {Text} = require('react-native');
  return {
    TERM_BG: '#17171a',
    NativeTerm: ({text}: {text: string}) => ReactActual.createElement(Text, {testID: 'mock-native-term'}, text),
  };
});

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

test('HTR-003 LiveTerminalModal polls live pane output and dispatches recovery keys', async () => {
  const pane = jest.fn(async () => ({
    id: '%33',
    text: 'How is the CLI experience?\n[1] Good  [2] Fine  [3] Bad  [0] Skip',
    cols: 120,
  }));
  const client = {pane} as unknown as GtmuxClient;
  const keyControl = makeKeyControl();
  const onClose = jest.fn();
  const onPaneText = jest.fn();
  let tree!: renderer.ReactTestRenderer;

  await act(async () => {
    tree = renderer.create(
      <LiveTerminalModal
        visible
        paneId="%33"
        title="HQ"
        client={client}
        canInput
        keyControl={keyControl}
        onPaneText={onPaneText}
        pal={paletteFor('dark')}
        lang="zh"
        onClose={onClose}
      />,
    );
  });

  expect(pane).toHaveBeenCalledWith('%33', expect.anything());
  expect(tree.root.findByProps({testID: 'mock-native-term'}).props.children).toContain('[0] Skip');
  expect(onPaneText).toHaveBeenCalledWith(expect.stringContaining('[0] Skip'));

  const press = (id: string) => {
    const btn = tree.root.findAllByProps({testID: id}).find(n => n.props.accessibilityRole === 'button')!;
    act(() => {
      btn.props.onPress();
    });
  };

  press('live-terminal-key-0');
  expect(keyControl.digit).toHaveBeenCalledWith(0);

  press('live-terminal-key-esc');
  expect(keyControl.legacy).toHaveBeenCalledWith('Escape');

  press('live-terminal-key-ctrl-u');
  expect(keyControl.fire).toHaveBeenCalledWith({key: 'u', modifiers: ['control']});

  press('live-terminal-close');
  expect(onClose).toHaveBeenCalledTimes(1);

  act(() => tree.unmount());
});
