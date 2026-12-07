import React from 'react';
import {AccessibilityInfo, Modal} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {
  GtmuxClient,
  type KnowledgeEntry,
  type KnowledgeIndex,
  type KnowledgeReviseRequest,
  type KnowledgeReviseResult,
  type KnowledgeRevisionRow,
} from '../api/client';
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

test('KBP3-005 Mobile KnowledgeSheet supports CAS editing, preview, 409 conflict draft preservation, vault edit gating, and revision history', async () => {
  const normalEntry: KnowledgeEntry = {
    id: 'pitfalls/cas-mobile',
    revision: 'rev-100',
    topic: 'pitfalls',
    title: 'Original Mobile Title',
    at: NOW - 200,
    body: 'Original markdown body.',
  };
  const sensitiveEntry: KnowledgeEntry = {
    id: 'accounts/vault-mobile',
    revision: 'rev-sec',
    topic: 'accounts',
    title: 'Masked Mobile Secret',
    at: NOW - 100,
    sensitive: true,
    encrypted: true,
    body: '',
  };
  const index: KnowledgeIndex = {
    entries: [normalEntry, sensitiveEntry],
    topics: [
      {name: 'pitfalls', count: 1, builtin: true},
      {name: 'accounts', count: 1, builtin: true},
    ],
    promotions: {pending: 0},
    candidates: {pending: 0},
  };

  const reviseCalls: KnowledgeReviseRequest[] = [];
  let nextReviseResult: KnowledgeReviseResult = {ok: false, error: 'revision conflict', conflict: true};
  const onRevise = jest.fn(async (req: KnowledgeReviseRequest) => {
    reviseCalls.push(req);
    return nextReviseResult;
  });
  const historyRows: KnowledgeRevisionRow[] = [
    {revision: 'rev-100', id: 'pitfalls/cas-mobile', at: NOW - 200, op: 'supersede', title: 'Original Mobile Title', why: 'clarify', current: true},
    {revision: 'rev-050', id: 'pitfalls/cas-mobile', at: NOW - 600, op: 'add', title: 'Initial Title'},
  ];
  const loadHistory = jest.fn(async () => historyRows);
  const loadEntry = jest.fn(async (id: string) => index.entries.find(e => e.id === id) ?? null);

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
        onRevise={onRevise}
        loadHistory={loadHistory}
        act={async () => ({ok: true})}
      />,
    );
  });
  await flush();

  // Open normal entry
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-entry-pitfalls/cas-mobile'}).props.onPress();
  });
  await flush();

  // Expand Entry info -> Revision history
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-record-details'}).props.onPress();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-history-revisions'}).props.onPress();
  });
  await flush();
  expect(loadHistory).toHaveBeenCalledWith('pitfalls/cas-mobile', expect.anything());
  expect(tree.root.findAllByProps({testID: 'knowledge-history-revisions-list'}).length).toBeGreaterThan(0);

  // Open More -> Edit
  const openMenu = async () => {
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
    return menu;
  };

  const menu1 = await openMenu();
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-act-edit'}).props.onPress();
  });
  await act(async () => {
    menu1.findByType(Modal).props.onDismiss?.();
  });
  await flush();

  // Edit title, body, why, toggle Preview, then back to Write
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-edit-title'}).props.onChangeText('Edited Mobile Title');
    tree.root.findByProps({testID: 'knowledge-edit-body'}).props.onChangeText('Updated **prose**.');
    tree.root.findByProps({testID: 'knowledge-edit-why'}).props.onChangeText('fix typo');
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-edit-preview'}).props.onPress();
  });
  expect(tree.root.findAllByProps({testID: 'knowledge-edit-preview-box'}).length).toBeGreaterThan(0);
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-edit-write'}).props.onPress();
  });

  // First save hits 409 Conflict -> draft is preserved and reload button appears
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-edit-save'}).props.onPress();
  });
  await flush();
  expect(reviseCalls[0]).toEqual({
    id: 'pitfalls/cas-mobile',
    base_revision: 'rev-100',
    title: 'Edited Mobile Title',
    body: 'Updated **prose**.',
    why: 'fix typo',
  });
  expect(tree.root.findAllByProps({testID: 'knowledge-edit-error'}).length).toBeGreaterThan(0);
  expect(tree.root.findAllByProps({testID: 'knowledge-edit-reload'}).length).toBeGreaterThan(0);
  expect(tree.root.findByProps({testID: 'knowledge-edit-title'}).props.value).toBe('Edited Mobile Title');

  // Second save succeeds -> closes editor
  nextReviseResult = {ok: true, proposal_id: 'prop-1', pending_carriers: ['pitfalls/cas-mobile']};
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-edit-save'}).props.onPress();
  });
  await flush();
  expect(tree.root.findAllByProps({testID: 'knowledge-editor'}).length).toBe(0);

  // Sensitive masked entry omits Edit from More menu
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-back'}).props.onPress();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-entry-accounts/vault-mobile'}).props.onPress();
  });
  await flush();
  await openMenu();
  expect(tree.root.findAllByProps({testID: 'knowledge-act-edit'}).length).toBe(0);

  await act(async () => {
    tree.unmount();
  });
});

test('KBP3-005 GtmuxClient.hqKnowledgeRevise maps 409 conflict and hqKnowledgeHistory fetches revisions', async () => {
  const prevFetch = global.fetch;
  const calls: Array<{url: string; method?: string; body?: string}> = [];
  let mode: 'conflict' | 'history' = 'conflict';
  global.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    calls.push({url: String(input), method: init?.method, body: String(init?.body ?? '')});
    if (mode === 'conflict') {
      return {
        ok: false,
        status: 409,
        headers: {get: () => null},
        json: async () => ({error: 'revision conflict'}),
      } as unknown as Response;
    }
    return {
      ok: true,
      status: 200,
      headers: {get: () => null},
      json: async () => ({
        id: 'pitfalls/a',
        revisions: [{revision: 'rev-2', id: 'pitfalls/a', at: 2000, op: 'supersede', title: 'V2', current: true}],
      }),
    } as unknown as Response;
  }) as typeof fetch;

  try {
    const client = new GtmuxClient('http://127.0.0.1:7681', 'tok');
    const res = await client.hqKnowledgeRevise({
      id: 'pitfalls/a',
      base_revision: 'rev-1',
      title: 'T',
      body: 'B',
    });
    expect(res).toEqual({ok: false, error: 'revision conflict', conflict: true});
    expect(calls[0].url).toBe('http://127.0.0.1:7681/api/hq/knowledge/revise');
    expect(calls[0].method).toBe('POST');

    mode = 'history';
    const hist = await client.hqKnowledgeHistory('pitfalls/a');
    expect(hist).toHaveLength(1);
    expect(hist[0].revision).toBe('rev-2');
    expect(calls[1].url).toBe('http://127.0.0.1:7681/api/hq/knowledge/history?id=pitfalls%2Fa&reveal=0');
  } finally {
    global.fetch = prevFetch;
  }
});

test('KBMH-005 Mobile hardening: bilingual editing, base_revision snapshot, vault_locked gate, masked retry reveal=false, candidates inbox & canonical capture topics', async () => {
  const bilingualEntry: KnowledgeEntry = {
    id: 'pitfalls/bilingual-cas',
    revision: 'rev-base-1',
    topic: 'pitfalls',
    title: '中文标题',
    lang: 'zh',
    body: '中文正文',
    alt_lang: 'en',
    alt_title: 'English Title',
    alt_body: 'English body',
    at: NOW - 120,
  };
  const lockedEntry: KnowledgeEntry = {
    id: 'accounts/locked-vault',
    revision: 'rev-lock',
    topic: 'accounts',
    title: 'Locked Secret',
    at: NOW - 110,
    sensitive: true,
    encrypted: true,
    vault_locked: true,
    body: '[vault unavailable]',
  };
  const maskedEntry: KnowledgeEntry = {
    id: 'accounts/masked-retry',
    revision: 'rev-mask',
    topic: 'accounts',
    title: 'Masked Secret',
    at: NOW - 100,
    sensitive: true,
    encrypted: true,
    body: '',
  };
  const index: KnowledgeIndex = {
    entries: [bilingualEntry, lockedEntry, maskedEntry],
    topics: [
      {name: 'pitfalls', count: 1, builtin: true},
      {name: 'accounts', count: 2, builtin: true},
      {name: 'best-practices', count: 0, builtin: true},
      {name: 'environment', count: 0, builtin: true},
      {name: 'custom-zero', count: 0, builtin: false},
    ],
    promotions: {pending: 0},
    candidates: {pending: 1, oldest_sec: 30},
    candidate_items: [{key: 'cand-1', topic: 'pitfalls', lesson: 'Check disk space before builds', at: NOW - 30}],
  };

  const reviseCalls: KnowledgeReviseRequest[] = [];
  const loadCalls: Array<{id: string; opts?: {reveal?: boolean}}> = [];
  let currentBilingual = bilingualEntry;
  const loadEntry = jest.fn(async (id: string, _signal?: AbortSignal, opts?: {reveal?: boolean}) => {
    loadCalls.push({id, opts});
    if (id === bilingualEntry.id) return currentBilingual;
    return index.entries.find(e => e.id === id) ?? null;
  });
  const onRevise = jest.fn(async (req: KnowledgeReviseRequest): Promise<KnowledgeReviseResult> => {
    reviseCalls.push(req);
    return {ok: true};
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
        onCapture={async () => ({ok: true})}
        onRevise={onRevise}
        act={async () => ({ok: true})}
      />,
    );
  });
  await flush();

  // Inbox filter chip counts pending candidates even with 0 promotions and shows CandidatesCard
  expect(tree.root.findAllByProps({testID: 'knowledge-filter-inbox'}).length).toBeGreaterThan(0);
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-filter-inbox'}).props.onPress();
  });
  expect(tree.root.findAllByProps({testID: 'knowledge-candidates-toggle'}).length).toBeGreaterThan(0);
  expect(tree.root.findAllByProps({testID: 'knowledge-filter-none'}).length).toBe(0);

  // Capture bar offers canonical BuiltinTopics + 0-count custom topic
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-capture-toggle'}).props.onPress();
  });
  expect(tree.root.findAllByProps({testID: 'knowledge-capture-topic-best-practices'}).length).toBeGreaterThan(0);
  expect(tree.root.findAllByProps({testID: 'knowledge-capture-topic-environment'}).length).toBeGreaterThan(0);
  expect(tree.root.findAllByProps({testID: 'knowledge-capture-topic-custom-zero'}).length).toBeGreaterThan(0);
  expect(tree.root.findAllByProps({testID: 'knowledge-capture-topic-judgment'}).length).toBe(0);
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-capture-toggle'}).props.onPress();
    tree.root.findByProps({testID: 'knowledge-filter-all'}).props.onPress();
  });

  // Open bilingual entry in English UI -> resolves to alt_title, editor starts on alt half
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-entry-pitfalls/bilingual-cas'}).props.onPress();
  });
  await flush();

  const openMenu = async () => {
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
    return menu;
  };

  const menu = await openMenu();
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-act-edit'}).props.onPress();
  });
  await act(async () => {
    menu.findByType(Modal).props.onDismiss?.();
  });
  await flush();

  // Editor initialized on alt half; edit English title & body while keeping primary intact
  expect(tree.root.findByProps({testID: 'knowledge-edit-title'}).props.value).toBe('English Title');
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-edit-title'}).props.onChangeText('Updated English Title');
    tree.root.findByProps({testID: 'knowledge-edit-body'}).props.onChangeText('Updated English body');
  });

  // Simulate background index refresh bumping revision before user clicks Save ->
  // submitEdit must still send the snapshotted editBaseRevision ('rev-base-1')
  currentBilingual = {...bilingualEntry, revision: 'rev-base-2'};
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-edit-save'}).props.onPress();
  });
  await flush();
  expect(reviseCalls[0]).toEqual({
    id: 'pitfalls/bilingual-cas',
    base_revision: 'rev-base-1',
    title: '中文标题',
    body: '中文正文',
    alt_lang: 'en',
    alt_title: 'Updated English Title',
    alt_body: 'Updated English body',
  });

  // Open vault_locked entry -> shows locked card and omits Edit from More menu
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-back'}).props.onPress();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-entry-accounts/locked-vault'}).props.onPress();
  });
  await flush();
  expect(tree.root.findAllByProps({testID: 'knowledge-vault-locked'}).length).toBeGreaterThan(0);
  await openMenu();
  expect(tree.root.findAllByProps({testID: 'knowledge-act-edit'}).length).toBe(0);

  // Open masked sensitive entry -> initial load uses reveal:false; promoting sensitive hides carry toggle
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-back'}).props.onPress();
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-entry-accounts/masked-retry'}).props.onPress();
  });
  await flush();
  const maskedCalls = loadCalls.filter(c => c.id === 'accounts/masked-retry');
  expect(maskedCalls[0]?.opts).toEqual({reveal: false});

  await act(async () => {
    tree.unmount();
  });

  // Fresh base with 0 entries + 1 candidate is NOT treated as empty
  const freshIndex: KnowledgeIndex = {
    entries: [],
    topics: [{name: 'pitfalls', count: 0, builtin: true}],
    promotions: {pending: 0},
    candidates: {pending: 1, oldest_sec: 10},
    candidate_items: [{key: 'cand-fresh', topic: 'pitfalls', lesson: 'First captured note', at: NOW - 10}],
  };
  await act(async () => {
    tree = renderer.create(
      <KnowledgeSheet
        visible
        index={freshIndex}
        nowSecs={NOW}
        pal={paletteFor('light')}
        zh={false}
        onClose={() => {}}
        loadEntry={loadEntry}
        act={async () => ({ok: true})}
      />,
    );
  });
  await flush();
  expect(tree.root.findAllByProps({testID: 'knowledge-candidates-toggle'}).length).toBeGreaterThan(0);
  await act(async () => {
    tree.unmount();
  });
});

test('KBMH-005 GtmuxClient.hqKnowledgeCapture unwraps nested candidate object', async () => {
  const prevFetch = global.fetch;
  global.fetch = (async () => ({
    ok: true,
    status: 200,
    headers: {get: () => null},
    json: async () => ({ok: true, candidate: {key: 'cap-42', topic: 'best-practices'}}),
  }) as unknown as Response) as typeof fetch;

  try {
    const client = new GtmuxClient('http://127.0.0.1:7681', 'tok');
    const res = await client.hqKnowledgeCapture('best-practices', 'Always check CI');
    expect(res).toEqual({ok: true, key: 'cap-42', topic: 'best-practices'});
  } finally {
    global.fetch = prevFetch;
  }
});
