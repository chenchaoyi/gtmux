import React from 'react';
import {Text, TouchableOpacity} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import type {Agent} from '../api/types';
import type {TranscriptTurn} from '../api/client';
import {TestIds} from '../constants/testIds';
import type {AnsiLine} from './ansi';
import {ChatView} from './ChatView';
import {LIVE_CHUNK_MAX_ROWS, LIVE_INITIAL_TAIL_LINES, LiveProgress} from './LiveProgress';
import {MarkdownView} from './MarkdownView';
import {paletteFor} from './theme';

jest.mock('./MarkdownView', () => {
  const ReactActual = require('react');
  const {Text: RNText} = require('react-native');
  const renderCount = {count: 0};
  const MockMarkdown = ReactActual.memo(function MockMarkdown({source}: {source: string}) {
    renderCount.count += 1;
    return ReactActual.createElement(RNText, {testID: 'mock-markdown'}, source);
  });
  return {
    MarkdownView: MockMarkdown,
    __getMarkdownRenderCount: () => renderCount.count,
    __resetMarkdownRenderCount: () => {
      renderCount.count = 0;
    },
  };
});

const mdMock = require('./MarkdownView') as {
  MarkdownView: typeof MarkdownView;
  __getMarkdownRenderCount: () => number;
  __resetMarkdownRenderCount: () => void;
};

const agent: Agent = {
  pane_id: '%12',
  session: 'gtmux',
  window: '0',
  pane: '0',
  loc: 'gtmux:0.0',
  agent: 'Antigravity',
  status: 'working',
  task: 'Testing Live View perf',
  latest: true,
  activity: true,
  source: 'tmux',
  session_id: 'sess-1',
};

const turns: TranscriptTurn[] = [
  {prompt: 'First prompt', response: 'First reply body', time: '2026-11-30T10:00:00Z', record_id: 'r1'},
  {prompt: 'Second prompt', response: 'Second reply body', time: '2026-11-30T10:01:00Z', record_id: 'r2'},
];

test('LVP-001 Live View mounts tail-first and hydrates older scrollback without re-rendering ChatView turns', () => {
  const lines600: AnsiLine[] = Array.from({length: 600}, (_, i) => [{text: `line-${i}`, color: '#D6D6DA'}]);
  let liveTree!: renderer.ReactTestRenderer;
  act(() => {
    liveTree = renderer.create(
      <LiveProgress
        avatar={null}
        label="Working"
        lines={lines600}
        fontSize={13}
        fontFamily="Menlo"
        lang="en"
        open
        onToggle={jest.fn()}
        heightLimit={480}
        onResize={jest.fn()}
      />,
    );
  });
  try {
    const chunks = () =>
      liveTree.root.findAllByType(Text).filter(n => n.props.testID === 'chat-live-chunk');
    // Tail-first initial mount stays bounded (<= 3 chunks) instead of mounting all 600 lines.
    expect(chunks().length).toBeLessThanOrEqual(Math.ceil(LIVE_INITIAL_TAIL_LINES / LIVE_CHUNK_MAX_ROWS) + 1);
    const loadMore = () =>
      liveTree.root.findAll(n => n.props.testID === 'chat-live-load-earlier' && typeof n.props.onPress === 'function')[0];
    expect(loadMore()).toBeDefined();

    // Streaming a few new lines keeps the chunk count bounded and shows the newest line.
    const lines605: AnsiLine[] = Array.from({length: 605}, (_, i) => [{text: `line-${i}`, color: '#D6D6DA'}]);
    act(() => {
      liveTree.update(
        <LiveProgress
          avatar={null}
          label="Working"
          lines={lines605}
          fontSize={13}
          fontFamily="Menlo"
          lang="en"
          open
          onToggle={jest.fn()}
          heightLimit={480}
          onResize={jest.fn()}
        />,
      );
    });
    expect(chunks().length).toBeLessThanOrEqual(Math.ceil(LIVE_INITIAL_TAIL_LINES / LIVE_CHUNK_MAX_ROWS) + 1);

    // Hydrating earlier chunks reaches line-0 while preserving the <=32 row per chunk invariant.
    while (loadMore()) {
      act(() => {
        loadMore().props.onPress();
      });
    }
    const allChunks = chunks();
    expect(allChunks).toHaveLength(Math.ceil(605 / LIVE_CHUNK_MAX_ROWS));
    for (const chunk of allChunks) {
      const plain = chunk.findAllByType(Text).slice(1).map(n => String(n.props.children)).join('');
      expect(plain.split('\n').length).toBeLessThanOrEqual(LIVE_CHUNK_MAX_ROWS);
    }
  } finally {
    act(() => liveTree.unmount());
  }

  // ChatView turns stay memoized when toggling Live View or receiving live pane line updates.
  mdMock.__resetMarkdownRenderCount();
  const pal = paletteFor('dark');
  const onLiveOpenChange = jest.fn();
  let chatTree!: renderer.ReactTestRenderer;
  const renderChat = (liveLines: AnsiLine[]) => (
    <ChatView
      agent={agent}
      lines={liveLines}
      status="working"
      fontSize={13}
      pal={pal}
      lang="en"
      turns={turns}
      loading={false}
      onLiveOpenChange={onLiveOpenChange}
    />
  );
  act(() => {
    chatTree = renderer.create(renderChat(lines600.slice(-10)));
  });
  try {
    const initialRenders = mdMock.__getMarkdownRenderCount();
    expect(initialRenders).toBeGreaterThan(0);

    // Toggle Live View open synchronously notifies parent and does NOT re-render turns.
    const toggle = chatTree.root.findAllByType(TouchableOpacity).find(n => n.props.testID === TestIds.detail.chatLiveToggle)!;
    act(() => {
      toggle.props.onPress();
    });
    expect(onLiveOpenChange).toHaveBeenCalledWith(true);
    expect(mdMock.__getMarkdownRenderCount()).toBe(initialRenders);

    // Updating live pane output every poll does NOT re-render ChatView Markdown turns.
    const updatedLines: AnsiLine[] = Array.from({length: 60}, (_, i) => [{text: `tick-${i}`, color: '#D6D6DA'}]);
    act(() => {
      chatTree.update(renderChat(updatedLines));
    });
    expect(mdMock.__getMarkdownRenderCount()).toBe(initialRenders);
  } finally {
    act(() => chatTree.unmount());
  }
});
