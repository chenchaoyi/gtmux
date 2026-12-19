import React from 'react';
import {Text, TouchableOpacity, View} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import type {Agent} from '../api/types';
import type {TranscriptTurn} from '../api/client';
import {paletteFor} from './theme';
import {ChatView} from './ChatView';
import {
  type ChatCommandReceipt,
  COMMAND_RECEIPT_DONE_TTL_MS,
  countConversationalTurns,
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

test('CHQ-005 Mobile command receipts strip unchanged footers, guard empty-before fallback, expose Terminal & idempotent Live view on interactive TUI commands, and deduplicate by persisted count', () => {
  // Footer strip + empty-before guard
  expect(
    extractPaneCommandOutput(
      'prev\nclaude-opus-4-6 · 40% ctx\n',
      'prev\n❯ /cost\nSession: $0.12\nclaude-opus-4-6 · 40% ctx\n',
      '/cost',
    ),
  ).toBe('Session: $0.12');
  expect(extractPaneCommandOutput('', 'ancient log 1\nancient log 2\n', '/compact')).toBe('');

  // Count-based deduplication stays accurate under clock skew and repeated commands.
  const turns: TranscriptTurn[] = [
    {kind: 'command', prompt: '/status', response: 'ok', time: '2020-01-01T00:00:00Z'},
  ];
  const skewedDuplicate: ChatCommandReceipt = {
    id: 'r1',
    command: '/status',
    status: 'done',
    at: Date.parse('2026-12-08T01:00:00Z'),
    priorPersisted: 0,
  };
  const repeatNotYetPersisted: ChatCommandReceipt = {
    id: 'r2',
    command: '/status',
    status: 'done',
    at: Date.parse('2026-12-08T01:00:01Z'),
    priorPersisted: 1,
  };
  expect(visibleCommandReceipts([skewedDuplicate, repeatNotYetPersisted], turns).map(r => r.id)).toEqual(['r2']);

  // Interactive TUI receipt exposes BOTH idempotent Live view and Terminal buttons.
  const onOpenTerminal = jest.fn();
  const tuiReceipts: ChatCommandReceipt[] = [
    {
      id: 'tui-1',
      command: '/model',
      status: 'done',
      interactive: true,
      at: Date.now(),
    },
  ];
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
        turns={[]}
        loading={false}
        commandReceipts={tuiReceipts}
        onOpenTerminal={onOpenTerminal}
        openLiveSeq={1}
      />,
    );
  });
  try {
    // Live overlay is already open via openLiveSeq={1}; pressing Live view stays open (idempotent).
    expect(tree.root.findAllByProps({testID: 'chat-live-overlay'}).length).toBeGreaterThan(0);
    act(() => {
      tree.root.findByProps({testID: 'chat-command-live'}).props.onPress();
    });
    expect(tree.root.findAllByProps({testID: 'chat-live-overlay'}).length).toBeGreaterThan(0);

    // Terminal button is present on interactive TUI receipt and invokes onOpenTerminal.
    act(() => {
      tree.root.findByProps({testID: 'chat-command-terminal'}).props.onPress();
    });
    expect(onOpenTerminal).toHaveBeenCalledTimes(1);
  } finally {
    act(() => tree.unmount());
  }
});

test('CRL-002 Mobile command receipts treat one-shot /rename <name> and /status as non-interactive, auto-retire done receipts on TTL or newer conversational turns while pausing when expanded, keep failed receipts visible, and dismiss settled live receipts via close button', () => {
  // 1. Only true terminal pickers are interactive; one-shot or argument-bearing commands stay non-interactive even against legacy interactive_tui=true payloads.
  expect(isInteractiveCommand({kind: 'tui', slash: '/model', interactive_tui: true})).toBe(true);
  expect(isInteractiveCommand({kind: 'tui', slash: '/approvals'})).toBe(true);
  expect(isInteractiveCommand({kind: 'tui', slash: '/rename', arguments: 'objectionable website', interactive_tui: true})).toBe(false);
  expect(isInteractiveCommand({kind: 'tui', slash: '/rename', interactive_tui: true})).toBe(false);
  expect(isInteractiveCommand({kind: 'tui', slash: '/status', interactive_tui: true})).toBe(false);
  expect(isInteractiveCommand({kind: 'tui', slash: '/custom-picker', interactive_tui: true})).toBe(true);

  // 2. TTL retirement (8s), pinned pause when expanded, newer conversational turn retirement, and failed receipt persistence.
  const baseMs = Date.parse('2026-12-19T02:45:00Z');
  const initialTurns: TranscriptTurn[] = [
    {prompt: 'Initial question', response: 'Initial answer', time: '2026-12-19T02:44:00Z'},
  ];
  expect(countConversationalTurns(initialTurns)).toBe(1);

  const doneReceipt: ChatCommandReceipt = {
    id: 'done-1',
    command: '/rename objectionable website',
    output: 'GPT-6.3-Astra medium · objectionable website',
    status: 'done',
    at: baseMs,
    completedAt: baseMs + 200,
    priorConversationalTurns: 1,
  };
  const pinnedDoneReceipt: ChatCommandReceipt = {
    ...doneReceipt,
    id: 'pinned-1',
    command: '/status',
    output: 'Line 1\nLine 2\nLine 3\nLine 4',
    pinned: true,
  };
  const failedReceipt: ChatCommandReceipt = {
    id: 'failed-1',
    command: '/compact',
    status: 'failed',
    error: 'input box holds unsubmitted text',
    at: baseMs,
    priorConversationalTurns: 1,
  };

  // Within 8s TTL and no newer turn -> all three visible.
  expect(
    visibleCommandReceipts([doneReceipt, pinnedDoneReceipt, failedReceipt], initialTurns, baseMs + 200 + COMMAND_RECEIPT_DONE_TTL_MS - 1).map(r => r.id),
  ).toEqual(['done-1', 'pinned-1', 'failed-1']);

  // Past 8s TTL -> unpinned done retires, pinned done and failed remain visible.
  expect(
    visibleCommandReceipts([doneReceipt, pinnedDoneReceipt, failedReceipt], initialTurns, baseMs + 200 + COMMAND_RECEIPT_DONE_TTL_MS).map(r => r.id),
  ).toEqual(['pinned-1', 'failed-1']);

  // Newer conversational turn arrives (even before TTL and even if pinned) -> all done receipts retire so old command cards never float below newer prompts; failed stays visible.
  const newerTurns: TranscriptTurn[] = [
    ...initialTurns,
    {prompt: '下一步的规划给我一份', response: '', time: '2026-12-19T02:45:03Z'},
  ];
  expect(
    visibleCommandReceipts([doneReceipt, pinnedDoneReceipt, failedReceipt], newerTurns, baseMs + 3_000).map(r => r.id),
  ).toEqual(['failed-1']);

  // 3. UI check: settled live receipts expose vector dismiss button (and expand notifies onPinCommandReceipt), while historical kind=command turns do not expose dismiss.
  const dismissed: string[] = [];
  const pinnedChanges: Array<[string, boolean]> = [];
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
        turns={[
          {
            kind: 'command',
            prompt: '/cost',
            response: 'Session: $0.05',
            time: '2026-12-19T02:40:00Z',
          },
        ]}
        loading={false}
        commandReceipts={[
          {
            id: 'live-multiline',
            command: '/status',
            output: 'L1\nL2\nL3\nL4',
            status: 'done',
            at: Date.now(),
            completedAt: Date.now(),
          },
          {
            id: 'live-running',
            command: '/compact',
            status: 'running',
            at: Date.now(),
          },
        ]}
        onDismissCommandReceipt={id => dismissed.push(id)}
        onPinCommandReceipt={(id, p) => pinnedChanges.push([id, p])}
      />,
    );
  });
  try {
    // Only the 1 settled live receipt renders chat-command-dismiss (neither historical chat-command-row nor running receipt has dismiss).
    const dismissButtons = tree.root.findAll(
      n => n.type === TouchableOpacity && n.props.testID === 'chat-command-dismiss',
    );
    expect(dismissButtons).toHaveLength(1);

    // Expanding multiline output pins the receipt; collapsing unpins it.
    const expandBtn = tree.root.find(
      n => n.type === TouchableOpacity && n.props.testID === 'chat-command-expand',
    );
    act(() => {
      expandBtn.props.onPress();
    });
    act(() => {
      expandBtn.props.onPress();
    });
    expect(pinnedChanges).toEqual([
      ['live-multiline', true],
      ['live-multiline', false],
    ]);

    // Tapping dismiss removes the live receipt by id.
    act(() => {
      dismissButtons[0].props.onPress();
    });
    expect(dismissed).toEqual(['live-multiline']);
  } finally {
    act(() => tree.unmount());
  }
});
