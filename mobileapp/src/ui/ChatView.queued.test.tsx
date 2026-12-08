import React from 'react';
import {Text, View} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {ChatView, visibleQueuedPrompts} from './ChatView';
import {toAgent} from '../api/types';
import {paletteFor} from '../ui/theme';

let tree: renderer.ReactTestRenderer | undefined;

afterEach(() => {
  if (tree) {
    act(() => tree!.unmount());
    tree = undefined;
  }
});

test('AQM-002 Mobile ChatView renders agent.queued_prompts as Queued user bubbles and deduplicates matching pendingPrompt', () => {
  // 1. Prefix deduplication against truncated TUI snippet.
  expect(
    visibleQueuedPrompts(
      ['board 这一段话不知所云，做好优化...', 'Second queued message'],
      'board 这一段话不知所云，做好优化，顺便看看其他点',
    ),
  ).toEqual(['Second queued message']);

  // 2. Render ChatView with two queued prompts and one matching pendingPrompt.
  const agent = toAgent({
    pane_id: '%12',
    source: 'tmux',
    agent: 'Antigravity',
    status: 'working',
    session_id: 'agy-sess-1',
    queued_prompts: [
      'board 这一段话不知所云，做好优化...',
      '请再检查一下错误日志根因',
    ],
  });
  const turns = [
    {
      record_id: 't1',
      prompt: 'Check KB page',
      response: 'Inspecting KB page now.',
      time: '2026-12-01T15:20:00Z',
    },
  ];

  // Without local pendingPrompt: both queued prompts appear as Queued bubbles.
  act(() => {
    tree = renderer.create(
      <ChatView
        agent={agent}
        lines={[]}
        status="working"
        fontSize={14}
        pal={paletteFor('dark')}
        lang="zh"
        turns={turns}
        loading={false}
      />,
    );
  });
  const rowsAll = tree!.root.findAllByType(View).filter(n => n.props.testID === 'chat-queued-prompt');
  expect(rowsAll).toHaveLength(2);
  const allText = rowsAll
    .flatMap(r => r.findAllByType(Text).map(n => [n.props.children].flat(Infinity).join('')))
    .join(' ');
  expect(allText).toContain('board 这一段话不知所云');
  expect(allText).toContain('请再检查一下错误日志根因');
  expect(allText).toContain('排队中');

  // With a matching local pendingPrompt: first queued prompt is deduplicated, leaving only the second.
  act(() => {
    tree!.update(
      <ChatView
        agent={agent}
        lines={[]}
        status="working"
        fontSize={14}
        pal={paletteFor('dark')}
        lang="en"
        turns={turns}
        loading={false}
        pendingPrompt="board 这一段话不知所云，做好优化，完整内容"
        pendingDelivered
        pendingDelivery="queued"
      />,
    );
  });
  const rowsDedup = tree!.root.findAllByType(View).filter(n => n.props.testID === 'chat-queued-prompt');
  expect(rowsDedup).toHaveLength(1);
  const dedupText = rowsDedup
    .flatMap(r => r.findAllByType(Text).map(n => [n.props.children].flat(Infinity).join('')))
    .join(' ');
  expect(dedupText).toContain('请再检查一下错误日志根因');
  expect(dedupText).toContain('Queued');
});

test('CQL-002 Mobile ChatView visibleQueuedPrompts deduplicates against the active trailing persisted turn while retaining distinct queued prompts', () => {
  expect(
    visibleQueuedPrompts(
      ['all pane页面需要优化，做掉。', '下一个任务'],
      undefined,
      'all pane页面需要优化，做掉。',
    ),
  ).toEqual(['下一个任务']);

  const agent = toAgent({
    pane_id: '%15',
    source: 'tmux',
    agent: 'Antigravity',
    status: 'working',
    session_id: 'agy-sess-2',
    queued_prompts: ['all pane页面需要优化，做掉。', '下一个任务'],
  });
  const turns = [
    {
      record_id: 't-active',
      prompt: 'all pane页面需要优化，做掉。',
      response: '',
      time: '2026-12-08T10:59:00Z',
    },
  ];
  act(() => {
    tree = renderer.create(
      <ChatView
        agent={agent}
        lines={[]}
        status="working"
        fontSize={14}
        pal={paletteFor('dark')}
        lang="zh"
        turns={turns}
        loading={false}
      />,
    );
  });
  const rows = tree!.root.findAllByType(View).filter(n => n.props.testID === 'chat-queued-prompt');
  expect(rows).toHaveLength(1);
  const text = rows
    .flatMap(r => r.findAllByType(Text).map(n => [n.props.children].flat(Infinity).join('')))
    .join(' ');
  expect(text).toContain('下一个任务');
  expect(text).not.toContain('all pane页面需要优化');
});
