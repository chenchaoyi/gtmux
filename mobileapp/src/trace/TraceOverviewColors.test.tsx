import React from 'react';
import { StyleSheet, View } from 'react-native';
import renderer, { act } from 'react-test-renderer';
import { TraceReader } from './TraceModal';
import { build, overview, TraceEvent } from './model';
import { readingColors } from '../ui/ReadingPalette';
import { paletteFor } from '../ui/theme';
import { toAgent } from '../api/types';

let tree: renderer.ReactTestRenderer | undefined;

afterEach(() => {
  if (tree) {
    act(() => tree!.unmount());
    tree = undefined;
  }
});

function buildToolHeavyTurns() {
  const turns = [];
  for (let t = 1; t <= 9; t++) {
    const steps = Array.from({ length: 50 }, (_, idx) => ({
      kind: 'tool',
      title: `Read file ${idx + 1}`,
      detail: `src/file_${idx + 1}.ts`,
      operation: 'read',
    }));
    turns.push({
      record_id: `rec-${t}`,
      turn_ordinal: t,
      session_id: 'sess-heavy',
      agent: 'claude',
      prompt: `Turn ${t} prompt`,
      response: `Turn ${t} final summary`,
      time: `2026-12-01T10:0${t - 1}:00Z`,
      segments: [
        ...(t === 1
          ? [
              {
                context: {
                  title: 'System context',
                  source: 'system',
                  text: 'Loaded workspace rules',
                  before_prompt: true,
                },
              },
            ]
          : []),
        { steps },
        { text: `Turn ${t} final summary` },
      ],
    });
  }
  return turns;
}

test('TOM-001 Mobile overview computes dominant kind and TraceModal renders distinct semantic colors and heights in light and dark modes', () => {
  // 1. Priority order: user > assistant > tool > context, while preserving kind='mixed'.
  const synthetic = (kinds: TraceEvent['kind'][]) =>
    kinds.map((kind, i) => ({ kind, sourceIndex: i }) as TraceEvent);
  const priorityBuckets = overview(
    synthetic(['context', 'tool', 'assistant', 'user']),
    1,
  );
  expect(priorityBuckets).toEqual([
    { from: 0, to: 4, kind: 'mixed', dominant: 'user' },
  ]);
  expect(overview(synthetic(['context', 'tool', 'assistant']), 1)[0]).toEqual({
    from: 0,
    to: 3,
    kind: 'mixed',
    dominant: 'assistant',
  });
  expect(overview(synthetic(['context', 'tool']), 1)[0]).toEqual({
    from: 0,
    to: 2,
    kind: 'mixed',
    dominant: 'tool',
  });
  expect(overview(synthetic(['context', 'context']), 1)[0]).toEqual({
    from: 0,
    to: 2,
    kind: 'context',
    dominant: 'context',
  });

  // 2. Realistic 9-turn tool-heavy trace (~470 events) bucketed into 60 buckets.
  const turns = buildToolHeavyTurns();
  const indexed = build(turns, {
    pane_id: '%1',
    session_id: 'sess-heavy',
    agent: 'Claude Code',
  });
  const buckets = overview(indexed.events, 60);
  expect(buckets.length).toBe(60);
  expect(buckets.some(b => b.kind === 'mixed' && b.dominant === 'user')).toBe(
    true,
  );
  expect(
    buckets.some(b => b.kind === 'mixed' && b.dominant === 'assistant'),
  ).toBe(true);
  expect(buckets.some(b => b.dominant === 'tool')).toBe(true);

  const agent = toAgent({
    pane_id: '%1',
    source: 'tmux',
    agent: 'Claude Code',
    session_id: 'sess-heavy',
    home_id: 'home-a',
    status: 'idle',
  });

  // 3. Verify TraceReader renders distinct calibrated colors and heights in both dark and light themes.
  for (const mode of ['dark', 'light'] as const) {
    const pal = paletteFor(mode);
    act(() => {
      tree = renderer.create(
        <TraceReader
          visible
          agent={agent}
          turns={turns}
          loading={false}
          pal={pal}
          lang="zh"
          onClose={() => {}}
        />,
      );
    });

    const userBucketIdx = buckets.findIndex(b => b.dominant === 'user');
    const assistantBucketIdx = buckets.findIndex(
      b => b.dominant === 'assistant',
    );
    const toolBucketIdx = buckets.findIndex(b => b.dominant === 'tool');
    expect(userBucketIdx).toBeGreaterThanOrEqual(0);
    expect(assistantBucketIdx).toBeGreaterThanOrEqual(0);
    expect(toolBucketIdx).toBeGreaterThanOrEqual(0);

    const barStyleOf = (idx: number) => {
      const hit = tree!.root.findByProps({
        testID: `trace-overview-bucket-${idx}`,
      });
      const views = hit.findAllByType(View);
      const bar = views[views.length - 1];
      return StyleSheet.flatten(bar.props.style);
    };

    const userStyle = barStyleOf(userBucketIdx);
    const assistantStyle = barStyleOf(assistantBucketIdx);
    const toolStyle = barStyleOf(toolBucketIdx);

    expect(userStyle.backgroundColor).toBe(readingColors(pal).link);
    expect(assistantStyle.backgroundColor).toBe(
      mode === 'dark' ? '#B4A3D2' : '#7555A1',
    );
    expect(toolStyle.backgroundColor).toBe(
      mode === 'dark' ? '#C5B897' : '#8B6424',
    );
    expect(
      new Set([
        userStyle.backgroundColor,
        assistantStyle.backgroundColor,
        toolStyle.backgroundColor,
      ]).size,
    ).toBe(3);

    expect(userStyle.height).toBe(14);
    expect(assistantStyle.height).toBe(11);
    expect(toolStyle.height).toBe(8);

    act(() => tree!.unmount());
    tree = undefined;
  }
});
