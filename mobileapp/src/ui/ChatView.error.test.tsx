import React from 'react';
import {Text, TouchableOpacity} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {ChatView} from './ChatView';
import {paletteFor} from './theme';
import {Agent} from '../api/types';
import {GtmuxClient, TranscriptTurn} from '../api/client';
import {AnsiLine} from './ansi';

jest.mock('../api/clock', () => ({serverNowSec: () => 2000}));

const turns: TranscriptTurn[] = [
  {prompt: 'Deploy site', response: 'Starting deployment check.', time: '2026-12-01T08:00:00Z'},
];
const output: AnsiLine[] = [[{text: '⚠ NOT_FOUND (code 404)', color: '#fff'}]];
const mounted: renderer.ReactTestRenderer[] = [];
afterEach(() => {for (const tree of mounted.splice(0)) act(() => tree.unmount());});

const textOf = (tree: renderer.ReactTestRenderer) =>
  tree.root.findAllByType(Text).map(n => n.props.children).flat().join(' | ');

test('TER-005 ChatView renders trailing error card with error_text, invokes Retry and View Terminal, and hides when cleared', () => {
  const onRetryTurn = jest.fn();
  const onOpenTerminal = jest.fn();
  const erroredAgent: Agent = {
    pane_id: '%7',
    session: 'Objectionable media website',
    window: '0',
    pane: '0',
    loc: 'Objectionable media website:0.0',
    session_id: 'agy-err-1',
    agent: 'Antigravity',
    status: 'idle',
    task: 'Deploy site',
    latest: false,
    activity: false,
    source: 'tmux',
    error: true,
    error_text: 'NOT_FOUND (code 404): Requested entity was not found.',
  };

  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <ChatView
        client={new GtmuxClient('https://server.example', 'synthetic-token')}
        agent={erroredAgent}
        lines={output}
        status="idle"
        fontSize={13}
        pal={paletteFor('light')}
        lang="zh"
        turns={turns}
        loading={false}
        onRetryTurn={onRetryTurn}
        onOpenTerminal={onOpenTerminal}
      />,
    );
  });
  mounted.push(tree);

  const card = tree.root.findByProps({testID: 'chat-error-card'});
  expect(card).toBeDefined();
  const content = textOf(tree);
  expect(content).toContain('⚠ 上一轮执行异常中断');
  expect(content).toContain('NOT_FOUND (code 404): Requested entity was not found.');

  const retryBtn = tree.root.findAllByType(TouchableOpacity).find(n => n.props.testID === 'chat-error-retry');
  const termBtn = tree.root.findAllByType(TouchableOpacity).find(n => n.props.testID === 'chat-error-terminal');
  expect(retryBtn).toBeDefined();
  expect(termBtn).toBeDefined();

  act(() => retryBtn!.props.onPress());
  act(() => termBtn!.props.onPress());
  expect(onRetryTurn).toHaveBeenCalledTimes(1);
  expect(onOpenTerminal).toHaveBeenCalledTimes(1);

  const recoveredAgent: Agent = {
    ...erroredAgent,
    error: false,
    error_text: undefined,
  };
  act(() => {
    tree.update(
      <ChatView
        client={new GtmuxClient('https://server.example', 'synthetic-token')}
        agent={recoveredAgent}
        lines={output}
        status="idle"
        fontSize={13}
        pal={paletteFor('light')}
        lang="zh"
        turns={turns}
        loading={false}
        onRetryTurn={onRetryTurn}
        onOpenTerminal={onOpenTerminal}
      />,
    );
  });
  expect(tree.root.findAllByProps({testID: 'chat-error-card'})).toHaveLength(0);
});
