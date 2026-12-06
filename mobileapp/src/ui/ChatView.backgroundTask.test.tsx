import React from 'react';
import {StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {ChatView, backgroundTaskLabel} from './ChatView';
import {ERRORED_COLOR, paletteFor} from './theme';
import {Agent, StatusName} from '../api/types';
import {GtmuxClient, TranscriptTurn} from '../api/client';
import {TestIds} from '../constants/testIds';
import {AnsiLine} from './ansi';

jest.mock('../api/clock', () => ({serverNowSec: () => 2000}));

const turns: TranscriptTurn[] = [
  {prompt: 'Watch CI', response: 'Watching GitHub Actions run 46560935073 now.', time: '2026-12-01T02:25:42Z'},
];
const output: AnsiLine[] = [[{text: '1 task(s) · /tasks', color: '#fff'}]];
const mounted: renderer.ReactTestRenderer[] = [];
afterEach(() => {for (const tree of mounted.splice(0)) act(() => tree.unmount());});

function renderChat(opts: {
  agent: Agent;
  status?: StatusName;
  lang?: 'en' | 'zh';
  readOnly?: boolean;
}) {
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <ChatView
        client={new GtmuxClient('https://server.example', 'synthetic-token')}
        agent={opts.agent}
        lines={output}
        status={opts.status ?? opts.agent.status}
        fontSize={13}
        pal={paletteFor('light')}
        lang={opts.lang ?? 'zh'}
        turns={turns}
        loading={false}
        readOnly={opts.readOnly}
        workingSince={1980}
      />,
    );
  });
  mounted.push(tree);
  return tree;
}

const textOf = (tree: renderer.ReactTestRenderer) =>
  tree.root.findAllByType(Text).map(n => n.props.children).flat().join(' | ');

test('CBT-002 idle+bg shows amber background task bar and opens Live View on press', () => {
  const idleBgAgent: Agent = {
    pane_id: '%12',
    session_id: 's-bg-1',
    agent: 'Antigravity',
    status: 'idle',
    bg: true,
    bg_count: 2,
    bg_text: 'gh run watch 46560935073 --interval 15',
  } as Agent;

  const tree = renderChat({agent: idleBgAgent, lang: 'zh'});
  const bar = tree.root.findAllByType(TouchableOpacity).find(n => n.props.testID === TestIds.detail.chatBackground);
  expect(bar).toBeDefined();
  const content = textOf(tree);
  expect(content).toContain(backgroundTaskLabel(2, 'zh'));
  expect(content).toContain('gh run watch 46560935073 --interval 15');
  expect(content).toContain('查看实时画面');

  const titleNode = bar!.findAllByType(Text).find(n => n.props.children === backgroundTaskLabel(2, 'zh'));
  expect(StyleSheet.flatten(titleNode?.props.style).color).toBe(ERRORED_COLOR);

  // Tapping the background-task bar opens Live View labeled with the background state.
  act(() => bar!.props.onPress());
  const overlay = tree.root.findByProps({testID: 'chat-live-overlay'});
  expect(overlay).toBeDefined();
  expect(textOf(tree)).toContain(backgroundTaskLabel(2, 'zh'));
  expect(textOf(tree)).toContain('1 task(s) · /tasks');
});

test('CBT-002 working+bg shows both background task bar and LiveProgress, while bg=false hides the bar', () => {
  const workingBgAgent: Agent = {
    pane_id: '%12',
    session_id: 's-bg-2',
    agent: 'Antigravity',
    status: 'working',
    bg: true,
    bg_count: 1,
    bg_text: 'cd .worktrees/mac-menubar-main-polish && gh run watch',
  } as Agent;

  const tree = renderChat({agent: workingBgAgent, lang: 'en'});
  expect(tree.root.findAllByProps({testID: TestIds.detail.chatBackground}).length).toBeGreaterThan(0);
  expect(tree.root.findAllByProps({testID: TestIds.detail.chatThinking}).length).toBeGreaterThan(0);
  const content = textOf(tree);
  expect(content).toContain('⧗ Background task running');
  expect(content).toContain('cd .worktrees/mac-menubar-main-polish && gh run watch');

  const plainIdle: Agent = {
    pane_id: '%12',
    session_id: 's-bg-2',
    agent: 'Antigravity',
    status: 'idle',
  } as Agent;
  act(() => {
    tree.update(
      <ChatView
        client={new GtmuxClient('https://server.example', 'synthetic-token')}
        agent={plainIdle}
        lines={output}
        status="idle"
        fontSize={13}
        pal={paletteFor('dark')}
        lang="en"
        turns={turns}
        loading={false}
      />,
    );
  });
  expect(tree.root.findAllByProps({testID: TestIds.detail.chatBackground})).toHaveLength(0);
  expect(tree.root.findAllByProps({testID: TestIds.detail.chatThinking})).toHaveLength(0);
});

test('CBT-002 read-only background task bar renders as non-pressable View', () => {
  const nativeBg: Agent = {
    pane_id: '',
    source: 'native',
    session_id: 's-bg-3',
    agent: 'Antigravity',
    status: 'idle',
    bg: true,
    bg_count: 1,
    bg_text: 'make check',
  } as Agent;
  const tree = renderChat({agent: nativeBg, lang: 'en', readOnly: true});
  const bar = tree.root.findAllByType(View).find(n => n.props.testID === TestIds.detail.chatBackground);
  expect(bar).toBeDefined();
  expect(tree.root.findAllByType(TouchableOpacity).filter(n => n.props.testID === TestIds.detail.chatBackground)).toHaveLength(0);
});

test('BG-SUB-005 idle+bg with parallel subagent bg_items renders subagent heading and every running item', () => {
  const subagentsAgent: Agent = {
    pane_id: '%12',
    session_id: 's-bg-sub',
    agent: 'Antigravity',
    status: 'idle',
    bg: true,
    bg_count: 3,
    bg_text: 'Mobile Settings UX Auditor',
    bg_items: [
      {kind: 'subagent', label: 'Web and CLI Settings Auditor', detail: 'Reading file · 1m50s'},
      {kind: 'subagent', label: 'macOS Preferences UX Auditor', detail: 'Reading file · 1m51s'},
      {kind: 'subagent', label: 'Mobile Settings UX Auditor', detail: 'Reading file · 1m51s'},
    ],
  } as Agent;

  const tree = renderChat({agent: subagentsAgent, lang: 'zh'});
  const rows = tree.root.findAllByType(View).filter(n => n.props.testID === 'chat-bg-item');
  expect(rows).toHaveLength(3);
  const content = textOf(tree);
  expect(content).toContain('⧗ 3 个子代理并行运行中');
  expect(content).toContain('Web and CLI Settings Auditor');
  expect(content).toContain('Reading file · 1m50s');
  expect(content).toContain('macOS Preferences UX Auditor');
  expect(content).toContain('Mobile Settings UX Auditor');

  const enTree = renderChat({agent: subagentsAgent, lang: 'en'});
  expect(textOf(enTree)).toContain('⧗ 3 subagents running');
});

test('CSI-002 ChatView background task card spans symmetric full width without left avatar gutter', () => {
  const bgAgent: Agent = {
    pane_id: '%12',
    session_id: 's-bg-width',
    agent: 'Antigravity',
    status: 'idle',
    bg: true,
    bg_count: 1,
    bg_text: 'gh pr merge 275 --squash --delete-branch',
  } as Agent;
  const tree = renderChat({agent: bgAgent, lang: 'en'});
  const card = tree.root
    .findAllByProps({testID: TestIds.detail.chatBackground})
    .find(n => n.props.style);
  expect(card).toBeDefined();
  const flat = StyleSheet.flatten(card!.props.style);
  expect(flat.marginLeft ?? 0).toBe(0);
});
