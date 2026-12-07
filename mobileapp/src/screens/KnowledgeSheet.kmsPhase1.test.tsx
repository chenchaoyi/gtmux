import React from 'react';
import {AccessibilityInfo, Text, TouchableOpacity} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {GtmuxClient, type KnowledgeEntry, type KnowledgeIndex} from '../api/client';
import {paletteFor} from '../ui/theme';
import {KnowledgeSheet, knowledgeSplitFits} from './KnowledgeSheet';
import {filterEntriesByFacet, matchEntries, resolveWikilink} from './knowledgeModel';

jest.setTimeout(30_000);

const NOW = 1_800_000_000;

const content = (n: renderer.ReactTestInstance | string): string =>
  typeof n === 'string' ? n : n.children.map(content).join('');
const words = (tree: renderer.ReactTestRenderer) =>
  tree.root.findAllByType(Text).map(content).join('|');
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

test('KBP1-006 Mobile KnowledgeSheet supports Active Rules, Inbox, Vault reveal=0 to reveal=1, backlinks, tags, Entry info, and 680pt iPad split', async () => {
  expect(knowledgeSplitFits('compact', 900)).toBe(false);
  expect(knowledgeSplitFits('regular', 679)).toBe(false);
  expect(knowledgeSplitFits('regular', 680)).toBe(true);

  const landedRule: KnowledgeEntry = {
    id: 'pitfalls/alias-guard',
    topic: 'pitfalls',
    title: 'Use /bin/rm instead of rm -i',
    at: NOW - 300,
    audience: 'machine',
    landed_at: NOW - 200,
    landed_ref: '~/.config/gtmux/knowledge/machine.md',
    tags: ['shell', 'safety'],
    snippet: 'Avoid interactive shell aliases in scripts.',
    backlink_count: 1,
    body: 'Always invoke `/bin/rm` inside non-interactive automation.',
    backlinks: [
      {
        id: 'workflows/cleanup',
        topic: 'workflows',
        title: 'Cleanup workflow',
      },
    ],
  };
  const pendingInbox: KnowledgeEntry = {
    id: 'workflows/cleanup',
    topic: 'workflows',
    title: 'Cleanup workflow',
    at: NOW - 120,
    audience: 'hq',
    promoted_at: NOW - 100,
    promote_why: 'Keep worktree cleanup consistent',
    snippet: 'See [[alias-guard]] before removing files.',
    body: 'Always follow [[alias-guard]] when cleaning temporary worktrees.',
  };
  const vaultEntry: KnowledgeEntry = {
    id: 'accounts/secret-token',
    topic: 'accounts',
    title: 'Release API token',
    at: NOW - 60,
    sensitive: true,
    encrypted: true,
  };

  // Pure model checks: facet filters, tag/snippet matching, and unique bare-slug wikilink resolution.
  const allEntries = [vaultEntry, pendingInbox, landedRule];
  expect(filterEntriesByFacet(allEntries, 'rules').map(e => e.id)).toEqual(['workflows/cleanup', 'pitfalls/alias-guard']);
  expect(filterEntriesByFacet(allEntries, 'inbox').map(e => e.id)).toEqual(['workflows/cleanup']);
  expect(filterEntriesByFacet(allEntries, 'sensitive').map(e => e.id)).toEqual(['accounts/secret-token']);
  expect(matchEntries(allEntries, 'safety').map(e => e.id)).toEqual(['pitfalls/alias-guard']);
  expect(resolveWikilink('alias-guard', allEntries)).toBe('pitfalls/alias-guard');

  const index: KnowledgeIndex = {
    entries: allEntries,
    topics: [
      {name: 'pitfalls', count: 1},
      {name: 'workflows', count: 1},
      {name: 'accounts', count: 1},
    ],
    promotions: {pending: 1, oldest_sec: 100},
    candidates: {pending: 0},
  };

  const loadEntry = jest.fn(async (id: string, _signal?: AbortSignal, opts?: {reveal?: boolean}): Promise<KnowledgeEntry | null> => {
    if (id === 'accounts/secret-token') {
      if (opts?.reveal === true) {
        return {...vaultEntry, body: 'PLAIN-TEST-SECRET-42'};
      }
      return {...vaultEntry, body: ''};
    }
    return allEntries.find(e => e.id === id) ?? null;
  });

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
        readScope={{}}
        loadEntry={loadEntry}
        act={async () => ({ok: true})}
      />,
    );
  });
  await flush();

  try {
    // Switch to Active Rules facet.
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-filter-rules'}).props.onPress();
    });
    await flush();
    expect(tree.root.findAllByProps({testID: 'knowledge-entry-pitfalls/alias-guard'}).length).toBeGreaterThan(0);
    expect(tree.root.findAllByProps({testID: 'knowledge-entry-accounts/secret-token'})).toHaveLength(0);

    // Open landed rule and verify tags, backlinks navigation, and Entry info disclosure.
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-entry-pitfalls/alias-guard'}).props.onPress();
    });
    await flush();
    expect(tree.root.findAllByProps({testID: 'knowledge-entry-tags'}).length).toBeGreaterThan(0);
    expect(words(tree)).toContain('#shell');
    expect(tree.root.findAllByProps({testID: 'knowledge-backlinks'}).length).toBeGreaterThan(0);

    const recordToggle = tree.root.findAll(
      n => n.props.testID === 'knowledge-record-details' && n.type === TouchableOpacity,
    )[0];
    expect(recordToggle.props.accessibilityState.expanded).toBe(false);
    await act(async () => {
      recordToggle.props.onPress();
    });
    await flush();
    expect(words(tree)).toContain('pitfalls/alias-guard');

    // Tap backlink row to navigate to workflows/cleanup.
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-backlink-workflows/cleanup'}).props.onPress();
    });
    await flush();
    expect(loadEntry).toHaveBeenCalledWith('workflows/cleanup', expect.anything());
    expect(words(tree)).toContain('Cleanup workflow');

    // Switch to Vault facet and open sensitive entry -> initial load uses reveal=false (masked).
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-filter-sensitive'}).props.onPress();
    });
    await flush();
    expect(tree.root.findAllByProps({testID: 'knowledge-entry-accounts/secret-token'}).length).toBeGreaterThan(0);

    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-entry-accounts/secret-token'}).props.onPress();
    });
    await flush();
    expect(loadEntry).toHaveBeenCalledWith('accounts/secret-token', expect.anything(), {reveal: false});
    expect(tree.root.findAllByProps({testID: 'knowledge-vault-mask'}).length).toBeGreaterThan(0);
    expect(words(tree)).not.toContain('PLAIN-TEST-SECRET-42');

    // Tap Reveal -> reloads with reveal=true and renders decrypted plaintext.
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-vault-reveal'}).props.onPress();
    });
    await flush();
    expect(loadEntry).toHaveBeenCalledWith('accounts/secret-token', expect.anything(), {reveal: true});
    expect(words(tree)).toContain('PLAIN-TEST-SECRET-42');
  } finally {
    await act(async () => {
      tree.unmount();
    });
  }
});

test('KBP1-006 GtmuxClient forwards reveal=0 and reveal=1 query parameters on hqKnowledgeEntry', async () => {
  const originalFetch = globalThis.fetch;
  const fetcher = jest.fn(async () => ({
    ok: true,
    status: 200,
    headers: {get: () => null},
    json: async () => ({id: 'accounts/secret-token', topic: 'accounts', title: 'Secret', at: NOW, sensitive: true}),
  }));
  (globalThis as any).fetch = fetcher;
  try {
    const client = new GtmuxClient('https://fixture.invalid', 'synthetic-only-token');
    await client.hqKnowledgeEntry('accounts/secret-token', undefined, {reveal: false});
    await client.hqKnowledgeEntry('accounts/secret-token', undefined, {reveal: true});
    const urls = fetcher.mock.calls.map(c => (c as unknown as [string])[0]);
    expect(urls[0]).toContain('id=accounts%2Fsecret-token&reveal=0');
    expect(urls[1]).toContain('id=accounts%2Fsecret-token&reveal=1');
  } finally {
    (globalThis as any).fetch = originalFetch;
  }
});
