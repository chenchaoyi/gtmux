import React from 'react';
import {AccessibilityInfo, Text} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {type KnowledgeEntry, type KnowledgeIndex} from '../api/client';
import {paletteFor} from '../ui/theme';
import {KnowledgeSheet} from './KnowledgeSheet';

jest.setTimeout(30_000);

const NOW = 1_800_000_000;

const content = (n: renderer.ReactTestInstance | string): string =>
  typeof n === 'string' ? n : n.children.map(content).join('');
const textOf = (n: renderer.ReactTestInstance) =>
  n.findAllByType(Text).map(content).join(' ');
const flush = async () => {
  await act(async () => {
    for (let i = 0; i < 10; i++) await Promise.resolve();
  });
};

beforeEach(() => {
  jest.spyOn(AccessibilityInfo, 'isReduceMotionEnabled').mockResolvedValue(true);
});

afterEach(() => {
  jest.restoreAllMocks();
});

test('KBTV-003 Mobile/iPad KnowledgeSheet shows topic icons, per-row topic pills in mixed views, hides pills in single-topic views, renames Standing rules, and renders explanation banner', async () => {
  const entries: KnowledgeEntry[] = [
    {
      id: 'agent-reliability/retry',
      topic: 'agent-reliability',
      title: 'Retry transient 404 once',
      at: NOW - 90,
      body: 'Retry once on transient 404.',
    },
    {
      id: 'corrections/fix-copy',
      topic: 'corrections',
      title: 'Fix standing rules copy',
      at: NOW - 100,
      audience: 'hq',
      landed_at: NOW - 50,
      body: 'Body text',
    },
    {
      id: 'pitfalls/p1',
      topic: 'pitfalls',
      title: 'Pitfall 1',
      at: NOW - 110,
    },
    {
      id: 'pitfalls/p2',
      topic: 'pitfalls',
      title: 'Pitfall 2',
      at: NOW - 120,
    },
    {
      id: 'pitfalls/p3',
      topic: 'pitfalls',
      title: 'Pitfall 3',
      at: NOW - 130,
    },
    {
      id: 'pitfalls/p4',
      topic: 'pitfalls',
      title: 'Pitfall 4',
      at: NOW - 140,
    },
    {
      id: 'pitfalls/p5',
      topic: 'pitfalls',
      title: 'Pitfall 5',
      at: NOW - 150,
    },
    {
      id: 'pitfalls/p6',
      topic: 'pitfalls',
      title: 'Pitfall 6',
      at: NOW - 160,
    },
  ];
  const index: KnowledgeIndex = {
    entries,
    topics: [
      {name: 'pitfalls', count: 6, builtin: true},
      {name: 'corrections', count: 1, builtin: true},
      {name: 'agent-reliability', count: 1, builtin: false},
    ],
    promotions: {pending: 0},
    candidates: {pending: 0},
  };

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <KnowledgeSheet
        visible
        layout="regular"
        index={index}
        nowSecs={NOW}
        pal={paletteFor('light')}
        zh={false}
        onClose={jest.fn()}
        loadEntry={async id => entries.find(e => e.id === id) ?? null}
        act={async () => ({ok: true})}
      />,
    );
  });
  await flush();

  try {
    // 1. Standing rules chip label (EN) and no banner in All view.
    const rulesChip = tree.root.findByProps({testID: 'knowledge-filter-rules'});
    expect(textOf(rulesChip)).toContain('Standing rules');
    expect(textOf(rulesChip)).not.toContain('Active rules');
    expect(tree.root.findAllByProps({testID: 'knowledge-standing-rules-banner'})).toHaveLength(0);

    // 2. Topic section headers render leading topic icons.
    expect(tree.root.findAllByProps({testID: 'knowledge-topic-icon-pitfalls'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'knowledge-topic-icon-agent-reliability'}).length).toBeGreaterThan(0);

    // 3. Mixed index ("newest") renders per-row topic pills including humanized custom topic.
    const customPill = tree.root.findByProps({testID: 'knowledge-topic-pill-agent-reliability/retry'});
    expect(textOf(customPill)).toContain('Agent reliability');

    // 4. Selecting Standing rules shows top explanation banner and keeps per-row topic pill.
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-filter-rules'}).props.onPress();
    });
    await flush();
    const bannerEn = tree.root.findByProps({testID: 'knowledge-standing-rules-banner'});
    expect(textOf(bannerEn)).toContain(
      'Promoted into HQ or local agent instruction files and loaded automatically in every new session. All other knowledge stays in the library for HQ to look up on demand.',
    );
    expect(tree.root.findAllByProps({testID: 'knowledge-topic-pill-corrections/fix-copy'}).length).toBeGreaterThan(0);

    // 5. Return to All, expand pitfalls topic peek -> peek rows hide redundant topic pills;
    // drilling into full pitfalls topic screen also hides redundant topic pills.
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-filter-all'}).props.onPress();
    });
    await flush();
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-topic-pitfalls'}).props.onPress();
    });
    await flush();
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-topic-all-pitfalls'}).props.onPress();
    });
    await flush();
    expect(tree.root.findAllByProps({testID: 'knowledge-entry-pitfalls/p1'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'knowledge-topic-pill-pitfalls/p1'})).toHaveLength(0);

    // 6. Opening an entry shows topic pill in the reader.
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-entry-pitfalls/p1'}).props.onPress();
    });
    await flush();
    const readerPill = tree.root.findByProps({testID: 'knowledge-reader-topic-pill'});
    expect(textOf(readerPill)).toContain('Common pitfalls');
  } finally {
    await act(async () => {
      tree.unmount();
    });
  }

  // 7. ZH mode verifies 常驻规则 chip and Chinese explanation banner.
  await act(async () => {
    tree = renderer.create(
      <KnowledgeSheet
        visible
        layout="compact"
        index={index}
        nowSecs={NOW}
        pal={paletteFor('dark')}
        zh
        onClose={jest.fn()}
        loadEntry={async id => entries.find(e => e.id === id) ?? null}
        act={async () => ({ok: true})}
      />,
    );
  });
  await flush();

  try {
    expect(textOf(tree.root.findByProps({testID: 'knowledge-filter-rules'}))).toContain('常驻规则');
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-filter-rules'}).props.onPress();
    });
    await flush();
    expect(textOf(tree.root.findByProps({testID: 'knowledge-standing-rules-banner'}))).toContain(
      '已提升并写入 HQ 或本机 Agent 指令文件，每次新会话自动生效；其余知识保留在库中，由 HQ 按需检索参考。',
    );
  } finally {
    await act(async () => {
      tree.unmount();
    });
  }
});
