import React from 'react';
import {Modal, Text} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {AnchoredMenu} from '../ui/AnchoredMenu';
import {KnowledgeSheet} from './KnowledgeSheet';
import {KnowledgeEntry, KnowledgeIndex} from '../api/client';
import {paletteFor} from '../ui/theme';

const NOW = 1_796_115_000;
const mounted: renderer.ReactTestRenderer[] = [];

afterEach(() => {
  for (const t of mounted.splice(0)) act(() => t.unmount());
  jest.useRealTimers();
});

const strings = (root: renderer.ReactTestInstance): string[] =>
  root
    .findAllByType(Text)
    .flatMap(n => [n.props.children].flat(Infinity).filter((c): c is string => typeof c === 'string'));

const entry = (o: Partial<KnowledgeEntry>): KnowledgeEntry => ({
  id: 'pitfalls/default',
  topic: 'pitfalls',
  title: 'Default title',
  at: NOW - 3600,
  ...o,
});

test('KBU-002 Mobile KnowledgeSheet separates language badge from title, hides default HQ reference, humanizes custom topic, displays hits, supports Most used, filter chips, topic search, and server body search', async () => {
  jest.useFakeTimers();
  const zhOnly = entry({
    id: 'pitfalls/hq-rotate',
    topic: 'pitfalls',
    title: 'HQ 轮换可能在登记前被拒',
    lang: 'zh',
    hits: 28,
    at: NOW - 7200,
  });
  const standing = entry({
    id: 'corrections/cap-alert',
    topic: 'corrections',
    title: 'Alert immediately when supervisor degrades',
    lang: 'en',
    audience: 'hq',
    landed_at: NOW - 1000,
    hits: 3,
    at: NOW - 3600,
  });
  const customTopicEntry = entry({
    id: 'agent-reliability/retry',
    topic: 'agent-reliability',
    title: 'Retry transient 404 once',
    lang: 'en',
    hits: 42,
    at: NOW - 1800,
  });
  const bodyOnlyEntry = entry({
    id: 'workflows/hidden-flag',
    topic: 'workflows',
    title: 'Generic workflow note',
    lang: 'en',
    hits: 1,
    at: NOW - 900,
  });

  const idx: KnowledgeIndex = {
    entries: [bodyOnlyEntry, customTopicEntry, standing, zhOnly],
    topics: [
      {name: 'pitfalls', count: 1, builtin: true},
      {name: 'corrections', count: 1, builtin: true},
      {name: 'workflows', count: 1, builtin: true},
      {name: 'agent-reliability', count: 1, builtin: false},
    ],
    promotions: {pending: 0},
    candidates: {pending: 0},
  };
  const searchEntries = jest.fn(async (q: string) =>
    q.includes('reconcile-flag') ? [bodyOnlyEntry] : [],
  );

  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <KnowledgeSheet
        visible
        index={idx}
        nowSecs={NOW}
        pal={paletteFor('dark')}
        zh={false}
        onClose={() => {}}
        loadEntry={async id => idx.entries.find(e => e.id === id) ?? null}
        searchEntries={searchEntries}
        act={async () => ({ok: true})}
      />,
    );
  });
  mounted.push(tree);

  // 1. P0: Search bar divider container exists, inline [zh] removed from title, ZH pill & ×hits shown,
  // default HQ reference hidden, standing rule pill visible, custom topic humanized.
  expect(tree.root.findByProps({testID: 'knowledge-find-bar'})).toBeTruthy();
  const zhRow = tree.root.findByProps({testID: `knowledge-entry-${zhOnly.id}`});
  const zhRowText = strings(zhRow).join(' ');
  expect(zhRowText).toContain('HQ 轮换可能在登记前被拒');
  expect(zhRowText).not.toContain('[zh]');
  expect(zhRowText).not.toContain('HQ reference');
  expect(zhRowText).toContain('×28');
  expect(tree.root.findByProps({testID: `knowledge-lang-${zhOnly.id}`})).toBeTruthy();

  const standingRow = tree.root.findByProps({testID: `knowledge-entry-${standing.id}`});
  expect(strings(standingRow).join(' ')).toContain('HQ standing rules');
  expect(strings(tree.root).join(' ')).toContain('Agent reliability');

  // 2. P1: Switch to Most used -> highest-hit entry (×42) appears first.
  act(() => {
    tree.root.findByProps({testID: 'knowledge-sort-hits'}).props.onPress();
  });
  const allTextMostUsed = strings(tree.root).join(' ');
  expect(allTextMostUsed).toContain('×42');
  expect(allTextMostUsed.indexOf('Retry transient 404 once')).toBeLessThan(
    allTextMostUsed.indexOf('HQ 轮换可能在登记前被拒'),
  );

  // 3. P1: Filter chip Standing rules isolates standing entries.
  act(() => {
    tree.root.findByProps({testID: 'knowledge-filter-rules'}).props.onPress();
  });
  const rulesText = strings(tree.root).join(' ');
  expect(rulesText).toContain('Alert immediately when supervisor degrades');
  expect(rulesText).not.toContain('Generic workflow note');

  // Reset filter to All, then run debounced server body search.
  act(() => {
    tree.root.findByProps({testID: 'knowledge-filter-all'}).props.onPress();
  });
  act(() => {
    tree.root.findByProps({testID: 'knowledge-find'}).props.onChangeText('reconcile-flag');
  });
  await act(async () => {
    await jest.advanceTimersByTimeAsync(250);
    await Promise.resolve();
  });
  expect(searchEntries).toHaveBeenCalledWith('reconcile-flag', expect.anything());
  expect(tree.root.findByProps({testID: `knowledge-body-match-${bodyOnlyEntry.id}`})).toBeTruthy();
  expect(strings(tree.root).join(' ')).toContain('Matched in body');
});

test('KBU-003 Mobile KnowledgeSheet expands pending candidates to ask HQ, toggles original/translated language, and offers Ask HQ to revise', async () => {
  const bilingual = entry({
    id: 'workflows/reconcile-relay',
    topic: 'workflows',
    title: '工作台按原事项对账',
    body: '中文正文指引。',
    lang: 'zh',
    alt_lang: 'en',
    alt_title: 'Reconcile against original matters',
    alt_body: 'English guidance body.',
    hits: 6,
  });
  const idx: KnowledgeIndex = {
    entries: [bilingual],
    topics: [{name: 'workflows', count: 1, builtin: true}],
    promotions: {pending: 0},
    candidates: {pending: 2, oldest_sec: 120},
    candidate_items: [
      {key: 'pitfalls/c1', topic: 'pitfalls', lesson: 'Free go-build cache when disk drops below 5GB', at: NOW - 120},
      {key: 'workflows/c2', topic: 'workflows', lesson: 'Prefer transcript_full.jsonl for agy', at: NOW - 60},
    ],
  };
  const onAskHQ = jest.fn();

  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <KnowledgeSheet
        visible
        index={idx}
        nowSecs={NOW}
        pal={paletteFor('dark')}
        zh={false}
        onClose={() => {}}
        loadEntry={async id => idx.entries.find(e => e.id === id) ?? null}
        onAskHQ={onAskHQ}
        act={async () => ({ok: true})}
      />,
    );
  });
  mounted.push(tree);

  // 1. Expand pending candidates footer and tap Ask HQ to write up.
  act(() => {
    tree.root.findByProps({testID: 'knowledge-candidates-toggle'}).props.onPress();
  });
  const candText = strings(tree.root.findByProps({testID: 'knowledge-candidates-list'})).join(' ');
  expect(candText).toContain('Free go-build cache when disk drops below 5GB');
  expect(candText).toContain('Prefer transcript_full.jsonl for agy');
  act(() => {
    tree.root.findByProps({testID: 'knowledge-candidates-ask-hq'}).props.onPress();
  });
  expect(onAskHQ).toHaveBeenCalledWith(expect.stringContaining('gtmux capture --list'));

  // 2. Open bilingual entry, verify English default, toggle to Chinese original, then invoke Ask HQ to revise.
  await act(async () => {
    tree.root.findByProps({testID: `knowledge-entry-${bilingual.id}`}).props.onPress();
    await Promise.resolve();
  });
  expect(strings(tree.root).join(' ')).toContain('Reconcile against original matters');
  act(() => {
    tree.root.findByProps({testID: 'knowledge-entry-lang-toggle'}).props.onPress();
  });
  expect(strings(tree.root).join(' ')).toContain('工作台按原事项对账');

  // 3. Open More menu -> Ask HQ to revise prefills HQ with entry ID.
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-entry-more'}).props.onPress();
  });
  const menu = tree.root.findByType(AnchoredMenu);
  act(() => {
    menu.findAll(n => n.props.testID === 'knowledge-act' && n.props.onLayout)[0].props.onLayout({
      nativeEvent: {layout: {height: 220}},
    });
  });
  await act(async () => {
    await new Promise<void>(resolve => setTimeout(resolve, 160));
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-act-revise'}).props.onPress();
  });
  await act(async () => {
    menu.findByType(Modal).props.onDismiss();
  });
  expect(onAskHQ).toHaveBeenLastCalledWith(expect.stringContaining('workflows/reconcile-relay'));
});
