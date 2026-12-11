import React from 'react';
import {FlatList, Linking, Modal, Text} from 'react-native';
import {AnchoredMenu} from '../ui/AnchoredMenu';
import renderer, {act} from 'react-test-renderer';
import {KnowledgeSheet} from './KnowledgeSheet';
import {ApiError, GtmuxClient, KnowledgeAct, KnowledgeEntry, KnowledgeIndex} from '../api/client';
import type {HQCalibrationSnapshot} from '../api/hqWorkspace';
import {paletteFor} from '../ui/theme';
import {PROMOTION_STALE_SECS} from './knowledgeModel';

const NOW = 1_756_800_000;
const mounted: renderer.ReactTestRenderer[] = [];
// Secondary actions now live in the shared native menu. Keep the old operation
// assertions, but enter through the visible control and wait for native dismissal.
async function showEntryMenu(tree: renderer.ReactTestRenderer) {
  await act(async () => {tree.root.findByProps({testID: 'knowledge-entry-more'}).props.onPress();});
  const menu = tree.root.findByType(AnchoredMenu);
  act(() => menu.findAll(n => n.props.testID === 'knowledge-act' && n.props.onLayout)[0].props.onLayout({nativeEvent: {layout: {height: 220}}}));
  await act(async () => {await new Promise<void>(resolve => setTimeout(resolve, 160));});
  return menu;
}
async function chooseSecondary(tree: renderer.ReactTestRenderer, kind: string) {
  const menu = await showEntryMenu(tree);
  await act(async () => {tree.root.findByProps({testID: `knowledge-act-${kind}`}).props.onPress();});
  await act(async () => {menu.findByType(Modal).props.onDismiss();});
}

afterEach(() => {
  for (const tree of mounted.splice(0)) act(() => tree.unmount());
});
const entry = (o: Partial<KnowledgeEntry>): KnowledgeEntry =>
  ({id: 'pitfalls/x', topic: 'pitfalls', title: 'office TLS resets', at: NOW - 3600, ...o} as KnowledgeEntry);

const index = (o: Partial<KnowledgeIndex> = {}): KnowledgeIndex => ({
  entries: [entry({}), entry({id: 'workflows/y', topic: 'workflows', title: 'tag then verify'})],
  topics: [
    {name: 'pitfalls', count: 1, builtin: true},
    {name: 'accounts', count: 0, builtin: true},
  ],
  promotions: {pending: 0},
  candidates: {pending: 0},
  ...o,
});

type Node = {findAllByType: (t: unknown) => Array<{props: {children?: unknown}}>};
const strings = (n: Node): string[] =>
  n.findAllByType(Text).flatMap(x =>
    ([] as unknown[]).concat(x.props.children as unknown[]).filter(c => typeof c === 'string'),
  ) as string[];

function render(idx: KnowledgeIndex, acts: KnowledgeAct[] = [], result: {ok: true} | {ok: false; error: string} | Promise<{ok: true} | {ok: false; error: string}> = {ok: true}) {
  let tree: renderer.ReactTestRenderer | undefined;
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
        act={async a => {
          acts.push(a);
          return result;
        }}
      />,
    );
  });
  mounted.push(tree!);
  return tree!;
}

test('the promotion queue leads, and an overdue one is marked', () => {
  // It is the only step of the knowledge lifecycle that blocks on a person.
  const t = render(
    index({
      entries: [
        entry({id: 'a', promoted_at: NOW - 60, promote_why: 'governs every release', promote_target: 'AGENTS.md'}),
        entry({id: 'b', promoted_at: NOW - PROMOTION_STALE_SECS - 5}),
      ],
      promotions: {pending: 2},
    }),
  );
  expect(t.root.findAllByProps({testID: 'knowledge-promotions'}).length).toBeGreaterThan(0);
  const said = strings(t.root as unknown as Node).join(' ');
  expect(said).toContain('Pending actions');
  expect(said).toContain('governs every release'); // the case, not just the title
  expect(said).toContain('AGENTS.md'); // where HQ suggests it goes
  expect(said).toContain('overdue');
});

test('a base nobody has written to says so once, with no sections', () => {
  const t = render(index({entries: [], topics: [], promotions: {pending: 0}}));
  expect(t.root.findAllByProps({testID: 'knowledge-promotions'})).toHaveLength(0);
  expect(strings(t.root as unknown as Node).join(' ')).toContain('Nothing recorded yet');
});

test('an empty topic is not listed', () => {
  // Six built-ins ship with every install; five empty rows above the one that holds
  // something is a list about the vocabulary, not about the knowledge.
  const t = render(index());
  expect(t.root.findAllByProps({testID: 'knowledge-topic-pitfalls'}).length).toBeGreaterThan(0);
  expect(t.root.findAllByProps({testID: 'knowledge-topic-accounts'})).toHaveLength(0);
});

test('an entry opens to its body, and only a pending promotion offers landing', async () => {
  const t = render(index({entries: [entry({body: 'the whole lesson'})]}));
  await act(async () => {
    t.root.findByProps({testID: 'knowledge-entry-pitfalls/x'}).props.onPress();
  });
  expect(strings(t.root as unknown as Node).join(' ')).toContain('the whole lesson');
  // Nothing was promoted, so there is nothing to land — offering it would invite a
  // refusal the reader could not have predicted.
  await showEntryMenu(t);
  expect(t.root.findAllByProps({testID: 'knowledge-act-land'})).toHaveLength(0);
  expect(t.root.findAllByProps({testID: 'knowledge-act-retire'}).length).toBeGreaterThan(0);
});

test('landing preserves the viewed revision even when the entry changes during confirmation', async () => {
  const acts: KnowledgeAct[] = [];
  const viewed = entry({promoted_at: NOW - 60, revision: 'R0'});
  const t = render(index({entries: [viewed], promotions: {pending: 1}}), acts);
  await act(async () => {
    t.root.findByProps({testID: 'knowledge-entry-pitfalls/x'}).props.onPress();
  });
  await act(async () => {
    t.root.findByProps({testID: 'knowledge-act-land'}).props.onPress();
  });
  viewed.revision = 'R1'; // the pending receipt must keep the version originally confirmed
  // The action asks before it acts: nothing is sent by the tap that opened the prompt.
  expect(acts).toHaveLength(0);
  await act(async () => {
    t.root.findByProps({testID: 'knowledge-act-input'}).props.onChangeText('  AGENTS.md  ');
  });
  await act(async () => {
    await t.root.findByProps({testID: 'knowledge-act-submit'}).props.onPress();
  });
  expect(acts).toEqual([{op: 'land', id: 'pitfalls/x', ref: 'AGENTS.md', revision: 'R0'}]);
});

test("a refusal shows the server's own words and keeps the draft", async () => {
  // "has no pending promotion to land" tells the reader what to do; a generic failure
  // would throw that away.
  const acts: KnowledgeAct[] = [];
  const t = render(index({entries: [entry({})]}), acts, {ok: false, error: 'no live entry "pitfalls/x"'});
  await act(async () => {
    t.root.findByProps({testID: 'knowledge-entry-pitfalls/x'}).props.onPress();
  });
  await chooseSecondary(t, 'retire');
  await act(async () => {
    t.root.findByProps({testID: 'knowledge-act-input'}).props.onChangeText('wrong now');
  });
  await act(async () => {
    await t.root.findByProps({testID: 'knowledge-act-submit'}).props.onPress();
  });
  expect(strings(t.root as unknown as Node).join(' ')).toContain('no live entry');
  expect(t.root.findByProps({testID: 'knowledge-act-input'}).props.value).toBe('wrong now');
});

// Three complaints from one screenshot (2026-09-07): what is "newest" relative to the
// topics, why can a topic only be entered and not opened, and why does coming back from
// an entry land you somewhere else.

const many = (topic: string, n: number, from = 0): KnowledgeEntry[] =>
  Array.from({length: n}, (_, i) => entry({id: `${topic}/${from + i}`, topic, title: `${topic} ${from + i}`, at: NOW - (from + i) * 60}));

const bigIndex = (): KnowledgeIndex => ({
  entries: [...many('pitfalls', 12), ...many('workflows', 8)],
  topics: [
    {name: 'pitfalls', count: 12},
    {name: 'workflows', count: 8},
  ],
  promotions: {pending: 0},
  candidates: {pending: 0},
});

const tapByLabel = (t: renderer.ReactTestRenderer, label: string) =>
  act(() => {
    t.root.findAll(n => n.props?.testID === label && typeof n.props.onPress === 'function')[0].props.onPress();
  });

describe('newest is a view, not a bucket', () => {
  it('says so, because the counts made the reader ask', () => {
    // The topic counts add up to the header's total, so nothing is outside a topic — the
    // screen just never said it, and "are these in a topic at all?" was a fair question.
    const said = strings(render(bigIndex()).root as unknown as Node).join(' ');
    expect(said).toContain('also available under their topics');
  });
});

describe('a topic opens where it is', () => {
  it('expands in place instead of only being enterable', () => {
    const t = render(bigIndex());
    const before = strings(t.root as unknown as Node).join(' ');
    expect(before).not.toContain('pitfalls 7'); // an entry only this topic holds
    tapByLabel(t, 'knowledge-topic-pitfalls');
    expect(strings(t.root as unknown as Node).join(' ')).toContain('pitfalls 4');
  });

  it('shows a glance, not the whole list, and offers the whole list', () => {
    // Inlining every entry would move the problem rather than solve it.
    const t = render(bigIndex());
    tapByLabel(t, 'knowledge-topic-pitfalls');
    const said = strings(t.root as unknown as Node).join(' ');
    expect(said).toContain('All 12');
    expect(said).not.toContain('pitfalls 11'); // past the peek
  });

  it('closes again', () => {
    const t = render(bigIndex());
    tapByLabel(t, 'knowledge-topic-pitfalls');
    tapByLabel(t, 'knowledge-topic-pitfalls');
    expect(strings(t.root as unknown as Node).join(' ')).not.toContain('All 12');
  });
});

describe('coming back', () => {
  it('returns to the topic you were reading, not to the index', async () => {
    // Opening the fourth entry of a topic and coming back used to put you at the top of
    // a different screen: the list you were working through was simply gone.
    const t = render(bigIndex());
    tapByLabel(t, 'knowledge-topic-pitfalls'); // expand
    tapByLabel(t, 'knowledge-topic-all-pitfalls'); // enter the full topic
    await act(async () => {
      t.root.findAll(n => n.props?.testID === 'knowledge-entry-pitfalls/3')[0].props.onPress();
    });
    tapByLabel(t, 'knowledge-back');
    const said = strings(t.root as unknown as Node).join(' ');
    expect(said).toContain('pitfalls 11'); // the full topic list, not the index
    expect(said).not.toContain('also available under their topics'); // that line lives on the index
  });
});

// Findable, and quieter about itself (2026-09-09).
describe('finding an entry', () => {
  const many: KnowledgeEntry[] = [
    entry({id: 'pitfalls/ps-rss', topic: 'pitfalls', title: 'ps 的 RSS 全线低报'}),
    entry({id: 'corrections/no-link', topic: 'corrections', title: 'PR 末尾不许出现 session 链接'}),
    entry({id: 'workflows/tag', topic: 'workflows', title: 'tag then verify'}),
  ];
  const idx = (): KnowledgeIndex => ({
    entries: many,
    topics: [{name: 'pitfalls', count: 1}, {name: 'corrections', count: 1}, {name: 'workflows', count: 1}],
    promotions: {pending: 0},
    candidates: {pending: 0},
  });
  const type = (t: renderer.ReactTestRenderer, q: string) =>
    act(() => {
      t.root.findAll(n => n.props?.testID === 'knowledge-find' && n.props?.onChangeText)[0].props.onChangeText(q);
    });

  it('replaces the index with results, rather than showing both', () => {
    // The index IS the browse affordance; two answers to one question is the confusion.
    const t = render(idx());
    type(t, 'RSS');
    const said = strings(t.root as unknown as Node).join(' ');
    expect(said).toContain('ps 的 RSS 全线低报');
    expect(said).not.toContain('tag then verify');
    // The topic ROWS are gone (the header's "3 topics" count is not the index).
    expect(t.root.findAllByProps({testID: 'knowledge-topic-workflows'})).toHaveLength(0);
  });

  it('says so when nothing matches, naming what was typed', () => {
    const t = render(idx());
    type(t, 'zzzz');
    expect(strings(t.root as unknown as Node).join(' ')).toContain('zzzz');
  });

  it('gives the index back when the query is cleared', () => {
    const t = render(idx());
    type(t, 'RSS');
    type(t, '');
    expect(t.root.findAllByProps({testID: 'knowledge-topic-workflows'}).length).toBeGreaterThan(0);
  });
});

describe('the explainer under "waiting on you"', () => {
  const withPending = (): KnowledgeIndex => ({
    entries: [entry({id: 'pitfalls/x', promoted_at: NOW - 3600, promote_why: 'twice now'})],
    topics: [{name: 'pitfalls', count: 1}],
    promotions: {pending: 1},
    candidates: {pending: 0},
  });

  it('is closed by default — it is read once, then it is just height', () => {
    const said = strings(render(withPending()).root as unknown as Node).join(' ');
    expect(said).not.toContain('These entries have a saved use plan');
    expect(said).toContain('Usage guide');
  });

  it('opens on tap', () => {
    const t = render(withPending());
    const guide = () => t.root.findAll(n => n.props?.testID === 'knowledge-why' && typeof n.props.onPress === 'function')[0];
    expect(guide().props.accessibilityLabel).toBe('Usage guide');
    expect(guide().props.accessibilityState).toEqual({expanded: false});
    act(() => {
      guide().props.onPress();
    });
    expect(guide().props.accessibilityState).toEqual({expanded: true});
    expect(strings(t.root as unknown as Node).join(' ')).toContain('These entries have a saved use plan');
  });
});

describe('the actions name what they mean', () => {
  it('describes the result instead of the ledger verb', async () => {
    // The dialog then asks WHY it no longer holds; the button and the question agree now.
    const t = render(index({entries: [entry({body: 'the whole lesson'})]}));
    await act(async () => {
      t.root.findByProps({testID: 'knowledge-entry-pitfalls/x'}).props.onPress();
    });
    await showEntryMenu(t);
    const said = strings(t.root as unknown as Node).join(' ');
    expect(said).toContain('No longer applicable');
    expect(said).not.toContain('Retire it');
  });
});


test('write-it-in sends carry with no text, after one confirmation', async () => {
  const acts: KnowledgeAct[] = [];
  const t = render(index({entries: [entry({promoted_at: NOW - 60, audience: 'machine'})], promotions: {pending: 1}}), acts);
  await act(async () => {
    t.root.findByProps({testID: 'knowledge-entry-pitfalls/x'}).props.onPress();
  });
  // The entry keeps its audience in the folded record details.
  await act(async () => {t.root.findByProps({testID: 'knowledge-record-details'}).props.onPress();});
  expect(strings(t.root as unknown as Node).join(' ')).toContain('Agents on this computer');
  await act(async () => {
    t.root.findByProps({testID: 'knowledge-act-carry'}).props.onPress();
  });
  expect(acts).toHaveLength(0);
  // No text is asked for: the promotion already decided, the bar only asks "now?".
  expect(t.root.findAllByProps({testID: 'knowledge-act-input'})).toHaveLength(0);
  await act(async () => {
    await t.root.findByProps({testID: 'knowledge-act-submit'}).props.onPress();
  });
  expect(acts).toEqual([{op: 'carry', id: 'pitfalls/x'}]);
});

test('withdrawing asks why and sends it; everyone opens the issue instead of carrying', async () => {
  const acts: KnowledgeAct[] = [];
  const t = render(
    index({entries: [entry({promoted_at: NOW - 60, audience: 'everyone', issue_url: 'https://gh/new?x'})], promotions: {pending: 1}}),
    acts,
  );
  await act(async () => {
    t.root.findByProps({testID: 'knowledge-entry-pitfalls/x'}).props.onPress();
  });
  expect(t.root.findAllByProps({testID: 'knowledge-act-carry'})).toHaveLength(0);
  const open = jest.spyOn(Linking, 'openURL').mockResolvedValue(true);
  await act(async () => {
    t.root.findByProps({testID: 'knowledge-act-feedback'}).props.onPress();
  });
  expect(open).toHaveBeenCalledWith('https://gh/new?x');
  open.mockRestore();
  await chooseSecondary(t, 'withdraw');
  await act(async () => {
    t.root.findByProps({testID: 'knowledge-act-input'}).props.onChangeText('only true here');
  });
  await act(async () => {
    await t.root.findByProps({testID: 'knowledge-act-submit'}).props.onPress();
  });
  expect(acts).toEqual([{op: 'withdraw', id: 'pitfalls/x', why: 'only true here'}]);
});

test('knowledge navigation and search expose readable actions', () => {
  const t = render(index());
  const close = t.root.findByProps({testID: 'knowledge-close'});
  expect(close.props.accessibilityRole).toBe('button');
  expect(close.props.accessibilityLabel).toBe('Close knowledge base');
  const find = t.root.findByProps({testID: 'knowledge-find'});
  expect(find.props.accessibilityLabel).toBe('Search knowledge base');
  act(() => find.props.onChangeText('test'));
  expect(t.root.findByProps({testID: 'knowledge-find-clear'}).props.accessibilityLabel).toBe('Clear search');
});


test('an in-flight write cannot be submitted twice, and completion keeps the entry open', async () => {
  let finish!: (value: {ok: true}) => void;
  const result = new Promise<{ok: true}>(resolve => { finish = resolve; });
  const acts: KnowledgeAct[] = [];
  const idx = index({entries: [entry({promoted_at: NOW - 60, audience: 'machine'})], promotions: {pending: 1}});
  const t = render(idx, acts, result);
  await act(async () => { t.root.findByProps({testID: 'knowledge-entry-pitfalls/x'}).props.onPress(); });
  act(() => { t.root.findByProps({testID: 'knowledge-act-carry'}).props.onPress(); });
  const submit = t.root.findByProps({testID: 'knowledge-act-submit'}).props.onPress;
  let first!: Promise<void>;
  act(() => { first = submit(); void submit(); });
  expect(acts).toEqual([{op: 'carry', id: 'pitfalls/x'}]);
  expect(t.root.findByProps({testID: 'knowledge-act-submit'}).props.disabled).toBe(true);
  expect(strings(t.root as unknown as Node).join(' ')).toContain('Working…');
  await act(async () => {
    idx.entries[0] = {...idx.entries[0], landed_at: NOW, landed_ref: 'fixture/instructions.md'};
    finish({ok: true}); await first;
  });
  expect(t.root.findAll(n => typeof n.type === 'string' && n.props.testID === 'knowledge-use-summary')).toHaveLength(1);
  expect(strings(t.root as unknown as Node).join(' ')).toContain('Application recorded');
});

test('search results render through a virtualized FlatList with expected entry rows', () => {
  const t = render(index());
  const find = t.root.findByProps({testID: 'knowledge-find'});
  act(() => find.props.onChangeText('office'));
  const lists = t.root.findAllByType(FlatList);
  expect(lists.length).toBeGreaterThanOrEqual(1);
  expect(t.root.findByProps({testID: 'knowledge-entry-list'})).toBeTruthy();
  expect(t.root.findByProps({testID: 'knowledge-entry-pitfalls/x'})).toBeTruthy();
});

test('SUH-006 calibration load does not abort or refetch across parent re-renders with unstable callbacks and surfaces 404/401/403 cleanly', async () => {
  const snap: HQCalibrationSnapshot = {
    window_days: 30,
    tally: {given: 4, taken: 3, declined: 1, moot: 0, open: 0, omissions: 0},
    categories: [
      {
        about: 'neglect',
        given: 4,
        taken: 3,
        declined: 1,
        moot: 0,
        open: 0,
        takenRate: 0.75,
        hasRate: true,
        effectiveMode: 'normal',
      },
    ],
    recent_feedback: [],
  };
  let resolveLoad!: (value: HQCalibrationSnapshot) => void;
  let capturedSignal: AbortSignal | undefined;
  const rawLoad = jest.fn((signal?: AbortSignal) => {
    capturedSignal = signal;
    return new Promise<HQCalibrationSnapshot>(resolve => {
      resolveLoad = resolve;
    });
  });

  const idx = index();
  const scope = {};
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <KnowledgeSheet
        visible
        index={idx}
        nowSecs={NOW}
        pal={paletteFor('dark')}
        zh={false}
        initialTab="calibration"
        initialTabAt={1}
        readScope={scope}
        onClose={() => {}}
        loadEntry={async () => null}
        loadCalibration={signal => rawLoad(signal)}
        act={async () => ({ok: true})}
      />,
    );
  });
  mounted.push(tree);
  expect(rawLoad).toHaveBeenCalledTimes(1);
  expect(capturedSignal?.aborted).toBe(false);

  // Re-render parent multiple times with fresh inline loadCalibration closures.
  for (let i = 0; i < 3; i++) {
    act(() => {
      tree.update(
        <KnowledgeSheet
          visible
          index={idx}
          nowSecs={NOW + i + 1}
          pal={paletteFor('dark')}
          zh={false}
          initialTab="calibration"
          initialTabAt={1}
          readScope={scope}
          onClose={() => {}}
          loadEntry={async () => null}
          loadCalibration={signal => rawLoad(signal)}
          act={async () => ({ok: true})}
        />,
      );
    });
  }
  expect(rawLoad).toHaveBeenCalledTimes(1);
  expect(capturedSignal?.aborted).toBe(false);

  await act(async () => {
    resolveLoad(snap);
    await Promise.resolve();
  });
  expect(tree.root.findByProps({testID: 'hq-calibration-summary'})).toBeTruthy();

  // Verify GtmuxClient.hqCalibration throws ApiError on 404/401/403 instead of fake empty snapshot.
  const origFetch = global.fetch;
  try {
    const client = new GtmuxClient('https://example.invalid', 'tok');
    for (const status of [404, 401, 403]) {
      (global as {fetch: unknown}).fetch = jest.fn(async () => ({
        ok: false,
        status,
        headers: new Headers(),
        json: async () => ({}),
      }));
      await expect(client.hqCalibration()).rejects.toMatchObject({
        name: 'ApiError',
        status,
      });
    }
  } finally {
    global.fetch = origFetch;
  }

  // 404 renders calm localized unsupported state card instead of fake 0/0/0/0 summary.
  let unsupportedTree!: renderer.ReactTestRenderer;
  await act(async () => {
    unsupportedTree = renderer.create(
      <KnowledgeSheet
        visible
        index={idx}
        nowSecs={NOW}
        pal={paletteFor('dark')}
        zh={true}
        initialTab="calibration"
        initialTabAt={2}
        onClose={() => {}}
        loadEntry={async () => null}
        loadCalibration={async () => {
          throw new ApiError(404, 'hq/calibration');
        }}
        act={async () => ({ok: true})}
      />,
    );
    await Promise.resolve();
  });
  mounted.push(unsupportedTree);
  expect(unsupportedTree.root.findByProps({testID: 'hq-calibration-unsupported'})).toBeTruthy();
  expect(unsupportedTree.root.findAllByProps({testID: 'hq-calibration-summary'})).toHaveLength(0);
  const unsupText = strings(unsupportedTree.root as unknown as Node).join(' ');
  expect(unsupText).toContain('当前服务器暂不支持 HQ 调教');
  expect(unsupText).not.toContain('HTTP 404');

  // 403 renders owner-required auth state card without fake summary.
  let authTree!: renderer.ReactTestRenderer;
  await act(async () => {
    authTree = renderer.create(
      <KnowledgeSheet
        visible
        index={idx}
        nowSecs={NOW}
        pal={paletteFor('light')}
        zh={false}
        initialTab="calibration"
        initialTabAt={3}
        onClose={() => {}}
        loadEntry={async () => null}
        loadCalibration={async () => {
          throw new ApiError(403, 'hq/calibration');
        }}
        act={async () => ({ok: true})}
      />,
    );
    await Promise.resolve();
  });
  mounted.push(authTree);
  expect(authTree.root.findByProps({testID: 'hq-calibration-auth-error'})).toBeTruthy();
  expect(authTree.root.findAllByProps({testID: 'hq-calibration-summary'})).toHaveLength(0);
  expect(strings(authTree.root as unknown as Node).join(' ')).toContain('Owner access required');
});

test('SUH-008 KnowledgeSheet ignores stale openAt on reopen, respects wide={split} on narrow Split View, and localizes Save-to-KB toast', async () => {
  const idx = index({
    entries: [
      entry({id: 'pitfalls/x', body: 'deep linked body'}),
      entry({id: 'workflows/y', topic: 'workflows', title: 'tag then verify'}),
    ],
  });
  const snap: HQCalibrationSnapshot = {
    window_days: 30,
    tally: {given: 2, taken: 1, declined: 1, moot: 0, open: 0, omissions: 0},
    categories: [
      {
        about: 'neglect',
        given: 1,
        taken: 1,
        declined: 0,
        moot: 0,
        open: 0,
        effectiveMode: 'normal',
      },
      {
        about: 'hygiene',
        given: 1,
        taken: 0,
        declined: 1,
        moot: 0,
        open: 0,
        effectiveMode: 'normal',
      },
    ],
    recent_feedback: [
      {
        id: 'fb-1',
        at: NOW - 60,
        what: 'Clean temp folder',
        about: 'hygiene',
        outcome: 'declined',
        words: 'Keep logs',
      },
    ],
  };

  let tree!: renderer.ReactTestRenderer;
  const staleOpenAt = {id: 'pitfalls/x', at: 500};
  await act(async () => {
    tree = renderer.create(
      <KnowledgeSheet
        visible
        layout="regular"
        index={idx}
        nowSecs={NOW}
        pal={paletteFor('light')}
        zh={true}
        openAt={staleOpenAt}
        onClose={() => {}}
        loadEntry={async id => idx.entries.find(e => e.id === id) ?? null}
        loadCalibration={async () => snap}
        onCapture={async () => ({ok: true})}
        act={async () => ({ok: true})}
      />,
    );
    await Promise.resolve();
  });
  mounted.push(tree);
  expect(strings(tree.root as unknown as Node).join(' ')).toContain('deep linked body');

  // Close and reopen with the same stale openAt prop: must stay at index, not jump back.
  act(() => {
    tree.update(
      <KnowledgeSheet
        visible={false}
        layout="regular"
        index={idx}
        nowSecs={NOW}
        pal={paletteFor('light')}
        zh={true}
        openAt={staleOpenAt}
        onClose={() => {}}
        loadEntry={async id => idx.entries.find(e => e.id === id) ?? null}
        loadCalibration={async () => snap}
        onCapture={async () => ({ok: true})}
        act={async () => ({ok: true})}
      />,
    );
  });
  await act(async () => {
    tree.update(
      <KnowledgeSheet
        visible={true}
        layout="regular"
        index={idx}
        nowSecs={NOW}
        pal={paletteFor('light')}
        zh={true}
        openAt={staleOpenAt}
        onClose={() => {}}
        loadEntry={async id => idx.entries.find(e => e.id === id) ?? null}
        loadCalibration={async () => snap}
        onCapture={async () => ({ok: true})}
        act={async () => ({ok: true})}
      />,
    );
    await Promise.resolve();
  });
  expect(strings(tree.root as unknown as Node).join(' ')).not.toContain('deep linked body');

  // Measure narrow iPad Split View width (< 680pt) and open Calibration tab: wide must be false.
  act(() => {
    tree.root
      .findByProps({testID: 'knowledge-root'})
      .props.onLayout({nativeEvent: {layout: {width: 520}}});
  });
  await act(async () => {
    tree.root.findByProps({testID: 'knowledge-tab-calibration'}).props.onPress();
    await Promise.resolve();
  });
  const catCard = tree.root.findByProps({testID: 'hq-calibration-cat-neglect'});
  const flatStyle = [catCard.props.style].flat(Infinity).filter(Boolean);
  expect(flatStyle.some((s: {width?: string}) => s.width === '48.8%')).toBe(false);

  // Save to KB toast uses localized topic display instead of raw English slug.
  await act(async () => {
    await tree.root.findByProps({testID: 'hq-calibration-save-kb-fb-1'}).props.onPress();
  });
  const toastText = strings(tree.root as unknown as Node).join(' ');
  expect(toastText).toContain('已沉淀为规则（纠正记录）');
  expect(toastText).not.toContain('（corrections）');
});
