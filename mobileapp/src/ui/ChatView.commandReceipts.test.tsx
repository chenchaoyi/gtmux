import React from 'react';
import {Text, View} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import type {Agent} from '../api/types';
import type {TranscriptTurn} from '../api/client';
import {paletteFor} from './theme';
import {ChatView} from './ChatView';
import {
  type ChatCommandReceipt,
  extractPaneCommandOutput,
  formatCommandDisplay,
  isInteractiveCommand,
  visibleCommandReceipts,
} from './commandReceipt';

const agent: Agent = {
  pane_id: '%14',
  session: 'gtmux',
  window: '0',
  pane: '0',
  loc: 'gtmux:0.0',
  agent: 'Antigravity',
  icon: 'agy',
  status: 'idle',
  source: 'tmux',
  task: '',
  latest: false,
  activity: false,
};

const content = (n: renderer.ReactTestInstance | string): string =>
  typeof n === 'string' ? n : n.children.map(content).join('');
const words = (tree: renderer.ReactTestRenderer) =>
  tree.root.findAllByType(Text).map(content).join('|');

test('CCR-003 Mobile ChatView renders persisted command turns and live command receipts, deduplicates persisted commands, and extracts fallback pane output', () => {
  expect(formatCommandDisplay({kind: 'command', slash: '/rename', arguments: 'gtmux general dev'})).toBe('/rename gtmux general dev');
  expect(isInteractiveCommand({kind: 'tui', slash: '/model'})).toBe(true);
  expect(isInteractiveCommand({kind: 'command', slash: '/rename', arguments: 'demo'})).toBe(false);

  const extracted = extractPaneCommandOutput(
    '• Ran 4 commands\n────────\n> \n',
    '• Ran 4 commands\n\x1b[1m> /rename gtmux general dev\x1b[0m\n  └ Conversation renamed to: gtmux general dev\n────────\n> \n',
    '/rename gtmux general dev',
  );
  expect(extracted).toBe('Conversation renamed to: gtmux general dev');

  const turns: TranscriptTurn[] = [
    {
      kind: 'command',
      prompt: '/rename gtmux general dev',
      response: 'Conversation renamed to: gtmux general dev',
      time: '2026-12-07T11:14:00Z',
    },
    {
      prompt: 'Hello',
      response: 'Hi!',
      time: '2026-12-07T11:14:10Z',
    },
  ];
  const receipts: ChatCommandReceipt[] = [
    // Duplicate of persisted command turn -> suppressed.
    {
      id: 'dup-1',
      command: '/rename gtmux general dev',
      output: 'Conversation renamed to: gtmux general dev',
      status: 'done',
      at: Date.parse('2026-12-07T11:13:59Z'),
    },
    // Fresh non-persisted command receipt -> rendered with output.
    {
      id: 'live-1',
      command: '/status',
      output: 'Line 1\nLine 2\nLine 3\nLine 4',
      status: 'done',
      at: Date.parse('2026-12-07T11:15:00Z'),
    },
    // Failed command receipt -> rendered with error text.
    {
      id: 'fail-1',
      command: '/compact',
      status: 'failed',
      error: 'input box holds unsubmitted text',
      at: Date.parse('2026-12-07T11:15:05Z'),
    },
  ];
  expect(visibleCommandReceipts(receipts, turns).map(r => r.id)).toEqual(['live-1', 'fail-1']);

  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <ChatView
        agent={agent}
        lines={[]}
        status="idle"
        fontSize={14}
        pal={paletteFor('dark')}
        lang="en"
        turns={turns}
        loading={false}
        commandReceipts={receipts}
        openLiveSeq={1}
      />,
    );
  });
  try {
    // Persisted command turn renders as a lightweight command row, NOT a user chat bubble.
    expect(tree.root.findAll(n => n.type === View && n.props.testID === 'chat-command-row')).toHaveLength(1);
    // Only the ordinary turn renders a user bubble.
    expect(tree.root.findAll(n => n.type === View && n.props.testID === 'chat-user-row')).toHaveLength(1);
    // Two non-duplicate live receipts render.
    expect(tree.root.findAll(n => n.type === View && n.props.testID === 'chat-command-receipt')).toHaveLength(2);
    const text = words(tree);
    expect(text).toContain('/rename gtmux general dev');
    expect(text).toContain('Conversation renamed to: gtmux general dev');
    expect(text).toContain('/status');
    expect(text).toContain('input box holds unsubmitted text');

    // Expand long 4-line output on /status receipt.
    const expandBtn = tree.root.findByProps({testID: 'chat-command-expand'});
    act(() => {
      expandBtn.props.onPress();
    });
    expect(words(tree)).toContain('Line 4');
    // openLiveSeq={1} opened the inline live overlay.
    expect(tree.root.findAllByProps({testID: 'chat-live-overlay'}).length).toBeGreaterThan(0);
  } finally {
    act(() => tree.unmount());
  }
});
