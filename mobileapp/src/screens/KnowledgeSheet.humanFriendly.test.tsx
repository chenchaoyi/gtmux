import React from 'react';
import {AccessibilityInfo, Modal} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import type {KnowledgeAct, KnowledgeEntry, KnowledgeIndex} from '../api/client';
import {AnchoredMenu} from '../ui/AnchoredMenu';
import {paletteFor} from '../ui/theme';
import {KnowledgeSheet} from './KnowledgeSheet';

jest.setTimeout(30_000);

const NOW = 1_800_000_000;

const flush = async () => {
  await act(async () => {
    for (let i = 0; i < 12; i++) await Promise.resolve();
  });
};

beforeEach(() => {
  jest.spyOn(AccessibilityInfo, 'isReduceMotionEnabled').mockResolvedValue(true);
});

afterEach(() => {
  jest.restoreAllMocks();
});

const LONG_BODY = [
  '2026-09-28 在 PR #1215 排查了多次超时问题，原因是后台任务在切换泳道时没有刷新缓存，导致旧版本配置在重试窗口内反复命中并触发告警。',
  '通用判据：跨泳道切换配置前必须清空旧上下文缓存。',
  '2026-10-10 新增：v1.0.56 在另一台机器再次复现类似现象。',
  '出处：events seq 1234 / PR #1215',
].join('\n\n');

async function openMenuAction(tree: renderer.ReactTestRenderer, actionKey: string) {
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-entry-more'}).props.onPress();
  });
  const menu = tree.root.findByType(AnchoredMenu);
  const box = menu.findAll(n => n.props.testID === 'knowledge-act' && typeof n.props.onLayout === 'function')[0];
  if (box) {
    await act(async () => {
      box.props.onLayout({nativeEvent: {layout: {height: 260}}});
    });
  }
  await act(async () => {
    tree.root.findByProps({testID: `knowledge-act-${actionKey}`}).props.onPress();
  });
  await act(async () => {
    menu.findByType(Modal).props.onDismiss?.();
  });
  await flush();
}

async function runHumanFriendlyFlow(layout: 'compact' | 'regular') {
  const entry: KnowledgeEntry = {
      id: 'pitfalls/swimlane-cache',
      topic: 'pitfalls',
      title: 'Swimlane cache invalidation',
      at: NOW - 120,
      revision: 'R1',
      lang: 'zh',
      body: LONG_BODY,
    };
    const index: KnowledgeIndex = {
      entries: [entry],
      topics: [{name: 'pitfalls', count: 1, builtin: true}],
      promotions: {pending: 0},
      candidates: {pending: 0},
    };
    const acts: KnowledgeAct[] = [];
    const asked: string[] = [];
    let tree!: renderer.ReactTestRenderer;

    await act(async () => {
      tree = renderer.create(
        <KnowledgeSheet
          visible
          layout={layout}
          index={index}
          nowSecs={NOW}
          pal={paletteFor('light')}
          zh={false}
          onClose={() => {}}
          openAt={{id: entry.id, at: 1}}
          loadEntry={async id => (id === entry.id ? entry : null)}
          onAskHQ={prompt => asked.push(prompt)}
          act={async a => {
            acts.push(a);
            return {ok: true as const};
          }}
        />,
      );
    });
    await flush();

    // 1. Takeaways card visible at top; Evidence & history collapsed by default.
    expect(tree.root.findAllByProps({testID: 'knowledge-takeaways-card'}).length).toBeGreaterThan(0);
    const histBtn = tree.root.findByProps({testID: 'knowledge-history-details'});
    expect(histBtn.props.accessibilityState.expanded).toBe(false);

    // 2. Promote to rule shows 3 scope cards (no everyone, no carry checkbox) and submits immediately with blank note.
    await openMenuAction(tree, 'promote');
    expect(tree.root.findAllByProps({testID: 'knowledge-promote-scope-hq'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'knowledge-promote-scope-machine'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'knowledge-promote-scope-repo'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'knowledge-promote-scope-everyone'})).toHaveLength(0);
    expect(tree.root.findAllByProps({testID: 'knowledge-promote-carry'})).toHaveLength(0);
    expect(tree.root.findByProps({testID: 'knowledge-act-submit'}).props.disabled).toBe(false);

    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-promote-scope-machine'}).props.onPress();
    });
    await act(async () => {
      await tree.root.findByProps({testID: 'knowledge-act-submit'}).props.onPress();
    });
    await flush();
    expect(acts[0]).toEqual({
      op: 'promote',
      id: entry.id,
      audience: 'machine',
      why: 'Applied as standing rule',
      carry_now: true,
    });

    // 3. Separate Send feedback to gtmux action submits audience='everyone', carry_now=false with blank note.
    await openMenuAction(tree, 'send-feedback');
    expect(tree.root.findByProps({testID: 'knowledge-act-submit'}).props.disabled).toBe(false);
    await act(async () => {
      await tree.root.findByProps({testID: 'knowledge-act-submit'}).props.onPress();
    });
    await flush();
    expect(acts[1]).toEqual({
      op: 'promote',
      id: entry.id,
      audience: 'everyone',
      why: 'Prepared gtmux product feedback',
      carry_now: false,
    });

    // 4. Ask HQ to refine uses aligned 2-part prompt.
    await openMenuAction(tree, 'revise');
    expect(asked).toHaveLength(1);
    expect(asked[0]).toContain(entry.id);
    expect(asked[0]).toContain('## Evidence & history');

    // 5. Retire submits immediately with blank optional note.
    await openMenuAction(tree, 'retire');
    expect(tree.root.findByProps({testID: 'knowledge-act-submit'}).props.disabled).toBe(false);
    await act(async () => {
      await tree.root.findByProps({testID: 'knowledge-act-submit'}).props.onPress();
    });
    await flush();
    expect(acts[2]).toEqual({
      op: 'retire',
      id: entry.id,
      why: 'Retired as no longer applicable',
    });

    await act(async () => {
      tree.unmount();
    });
}

test('KBHF-003 compact: Takeaways card, collapsed evidence, 3-card standing-rule picker with optional notes, and separate product feedback', async () => {
  await runHumanFriendlyFlow('compact');
});

test('KBHF-003 regular: Takeaways card, collapsed evidence, 3-card standing-rule picker with optional notes, and separate product feedback', async () => {
  await runHumanFriendlyFlow('regular');
});
