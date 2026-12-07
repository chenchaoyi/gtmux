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
