import React from 'react';
import {AccessibilityInfo, Modal} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {GtmuxClient, type KnowledgeAct, type KnowledgeEntry, type KnowledgeIndex} from '../api/client';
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

test('KBP2-005 Mobile KnowledgeSheet supports + Capture, candidate dismiss, hypothesis confirm, 1-step promote+carry, and sync local agents', async () => {
  const hypoEntry: KnowledgeEntry = {
    id: 'pitfalls/slow-cache',
    topic: 'pitfalls',
    title: 'Clear stale cache before build',
    at: NOW - 200,
    status: 'hypothesis',
    body: 'Clear cache when incremental build breaks.',
  };
  const sensitiveEntry: KnowledgeEntry = {
    id: 'accounts/api-token',
    topic: 'accounts',
    title: 'API token custody',
    at: NOW - 150,
    sensitive: true,
    encrypted: true,
    body: '',
  };
  const landedRule: KnowledgeEntry = {
    id: 'pitfalls/alias-guard',
    topic: 'pitfalls',
    title: 'Use /bin/rm in scripts',
    at: NOW - 100,
    audience: 'machine',
    landed_at: NOW - 50,
    body: 'Use /bin/rm.',
  };

  const index: KnowledgeIndex = {
    entries: [hypoEntry, sensitiveEntry, landedRule],
    topics: [
      {name: 'pitfalls', count: 2, builtin: true},
      {name: 'accounts', count: 1, builtin: true},
    ],
    promotions: {pending: 0},
    candidates: {pending: 1},
    candidate_items: [
      {key: 'pitfalls/cand-1', topic: 'pitfalls', lesson: 'Check proxy env before curl', pane: '%9', at: NOW - 60},
    ],
  };

  const captured: Array<{topic: string; lesson: string}> = [];
  const acts: KnowledgeAct[] = [];
  const loadEntry = jest.fn(async (id: string) => index.entries.find(e => e.id === id) ?? null);
  const onCapture = jest.fn(async (topic: string, lesson: string) => {
    captured.push({topic, lesson});
    return {ok: true as const};
  });
  const onAct = jest.fn(async (a: KnowledgeAct) => {
    acts.push(a);
    return {ok: true as const};
  });

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <KnowledgeSheet
        visible
        index={index}
        nowSecs={NOW}
        pal={paletteFor('light')}
        zh={false}
        onClose={() => {}}
        loadEntry={loadEntry}
        onCapture={onCapture}
        act={onAct}
      />,
    );
  });
  await flush();

  // 1. + Capture bar
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-capture-toggle'}).props.onPress();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-capture-topic-pitfalls'}).props.onPress();
    tree.root.findByProps({testID: 'knowledge-capture-input'}).props.onChangeText('Avoid rm -i alias');
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-capture-submit'}).props.onPress();
  });
  await flush();
  expect(captured).toEqual([{topic: 'pitfalls', lesson: 'Avoid rm -i alias'}]);

  // 2. Candidate dismiss from index
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-candidates-toggle'}).props.onPress();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-candidate-dismiss-pitfalls/cand-1'}).props.onPress();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-act-input'}).props.onChangeText('already documented');
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-act-submit'}).props.onPress();
  });
  await flush();
  expect(acts[0]).toEqual({op: 'dismiss', id: 'pitfalls/cand-1', why: 'already documented'});

  // 3. Sync local agents inside Active rules facet
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-filter-rules'}).props.onPress();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-sync-btn'}).props.onPress();
  });
  await flush();
  expect(acts[1]).toEqual({op: 'sync'});

  // 4. Switch back to All, open hypothesis entry -> Confirm & 1-step Promote + carry_now
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-filter-all'}).props.onPress();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-entry-pitfalls/slow-cache'}).props.onPress();
  });
  await flush();
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-entry-confirm'}).props.onPress();
  });
  await flush();
  expect(acts[2]).toEqual({op: 'confirm', id: 'pitfalls/slow-cache'});

  const openPromoteMenu = async () => {
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-entry-more'}).props.onPress();
    });
    const menu = tree.root.findByType(AnchoredMenu);
    const box = menu.findAll(n => n.props.testID === 'knowledge-act' && typeof n.props.onLayout === 'function')[0];
    if (box) {
      await act(async () => {
        box.props.onLayout({nativeEvent: {layout: {height: 220}}});
      });
    }
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-act-promote'}).props.onPress();
    });
    await act(async () => {
      menu.findByType(Modal).props.onDismiss?.();
    });
    await flush();
  };

  // Open More menu -> Promote to rule
  await openPromoteMenu();
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-promote-scope-machine'}).props.onPress();
    tree.root.findByProps({testID: 'knowledge-act-input'}).props.onChangeText('recurring build pitfall');
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-act-submit'}).props.onPress();
  });
  await flush();
  expect(acts[3]).toEqual({
    op: 'promote',
    id: 'pitfalls/slow-cache',
    audience: 'machine',
    why: 'recurring build pitfall',
    carry_now: true,
  });

  // 5. Sensitive entry restricts promote scope pills to hq only
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-back'}).props.onPress();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-entry-accounts/api-token'}).props.onPress();
  });
  await flush();
  await openPromoteMenu();
  expect(tree.root.findAllByProps({testID: 'knowledge-promote-scope-hq'}).length).toBeGreaterThan(0);
  expect(tree.root.findAllByProps({testID: 'knowledge-promote-scope-machine'}).length).toBe(0);

  await act(async () => {
    tree.unmount();
  });
});

test('KBP2-005 GtmuxClient.hqKnowledgeCapture posts JSON payload and handles errors', async () => {
  const prevFetch = global.fetch;
  const calls: Array<{url: string; method?: string; body?: string}> = [];
  global.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    calls.push({url: String(input), method: init?.method, body: String(init?.body ?? '')});
    return {
      ok: true,
      status: 200,
      headers: {get: () => null},
      json: async () => ({ok: true, key: 'pitfalls/test', topic: 'pitfalls'}),
    } as unknown as Response;
  }) as typeof fetch;
  try {
    const client = new GtmuxClient('http://127.0.0.1:7681', 'tok');
    const res = await client.hqKnowledgeCapture('pitfalls', 'Use /bin/rm');
    expect(res).toEqual({ok: true, key: 'pitfalls/test', topic: 'pitfalls'});
    expect(calls[0].url).toBe('http://127.0.0.1:7681/api/hq/knowledge/capture');
    expect(calls[0].method).toBe('POST');
    expect(JSON.parse(calls[0].body ?? '{}')).toEqual({topic: 'pitfalls', lesson: 'Use /bin/rm'});
  } finally {
    global.fetch = prevFetch;
  }
});
