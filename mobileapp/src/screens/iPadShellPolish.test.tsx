import React from 'react';
import {StyleSheet, Text, TouchableOpacity} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import type {Agent} from '../api/types';
import {agentId, sameAgent} from '../api/types';
import type {KnowledgeEntry, KnowledgeIndex} from '../api/client';
import {TestIds} from '../constants/testIds';
import {KeyBus} from '../keys/bus';
import {KEYMAP} from '../keys/keymap';
import {sizeClassTransitionAction} from '../state/WorkspaceContext';
import {AttachSheet} from '../ui/AttachSheet';
import {RowSheet} from '../ui/RowSheet';
import {paletteFor} from '../ui/theme';
import {KnowledgeSheet, knowledgeSplitFits} from './KnowledgeSheet';
import {paneGridColumns} from './PaneBrowserScreen';

const NOW = 1_760_000_000;

const nativeAgent = (id: string, title: string): Agent =>
  ({
    pane_id: '',
    session: title,
    window: '',
    pane: '',
    loc: '',
    agent: 'Antigravity',
    status: 'idle',
    task: title,
    latest: false,
    activity: false,
    source: 'native',
    session_id: id,
    home_id: 'home-1',
    can_read_conversation: true,
  } as Agent);

test('IPD-001 native sessions match by sameAgent and compact/regular transitions preserve open selection', () => {
  const first = nativeAgent('conv-1', 'First native');
  const second = nativeAgent('conv-2', 'Second native');
  const roster = [first, second];

  // Matching by pane_id alone used to collide on '' and always pick `first`.
  expect(roster.find(a => sameAgent(a, second))).toBe(second);
  expect(agentId(first)).not.toBe(agentId(second));

  const paneSel = {kind: 'pane' as const, agent: second};
  const hqSel = {kind: 'hq' as const, agent: first};
  const panesSel = {kind: 'panes' as const};

  // Expanding compact -> regular while on Detail/HQ/Panes pops back to SplitShell (Radar).
  expect(sizeClassTransitionAction('compact', 'regular', paneSel, 'Detail')).toEqual({kind: 'popToRadar'});
  expect(sizeClassTransitionAction('compact', 'regular', hqSel, 'HQ')).toEqual({kind: 'popToRadar'});
  expect(sizeClassTransitionAction('compact', 'regular', panesSel, 'Panes')).toEqual({kind: 'popToRadar'});
  // Secondary screens like Settings stay open when resizing.
  expect(sizeClassTransitionAction('compact', 'regular', paneSel, 'Settings')).toEqual({kind: 'noop'});

  // Shrinking regular -> compact from Radar opens the active selection on the phone stack.
  expect(sizeClassTransitionAction('regular', 'compact', paneSel, 'Radar')).toEqual({
    kind: 'openSelection',
    route: 'Detail',
    params: {agent: second, mode: undefined, openDiff: undefined},
  });
  expect(sizeClassTransitionAction('regular', 'compact', panesSel, 'Radar')).toEqual({
    kind: 'openSelection',
    route: 'Panes',
    params: {},
  });
  expect(sizeClassTransitionAction('regular', 'compact', null, 'Radar')).toEqual({kind: 'noop'});
});

test('IPD-002 KnowledgeSheet keeps topic back button, measured split, and row highlight; PaneBrowser adapts 1/2/3 columns', async () => {
  expect(paneGridColumns(554)).toBe(1);
  expect(paneGridColumns(679)).toBe(1);
  expect(paneGridColumns(680)).toBe(2);
  expect(paneGridColumns(1099)).toBe(2);
  expect(paneGridColumns(1100)).toBe(3);

  expect(knowledgeSplitFits('compact', 900)).toBe(false);
  expect(knowledgeSplitFits('regular', 679)).toBe(false);
  expect(knowledgeSplitFits('regular', 680)).toBe(true);
  expect(knowledgeSplitFits('regular', 780)).toBe(true);

  const entries: KnowledgeEntry[] = Array.from({length: 7}, (_, i) => ({
    id: `pitfalls/e${i}`,
    topic: 'pitfalls',
    title: `Lesson ${i}`,
    body: `Body for lesson ${i}`,
    at: NOW - i * 60,
  } as KnowledgeEntry));
  const idx: KnowledgeIndex = {
    entries,
    topics: [{name: 'pitfalls', count: entries.length, builtin: true}],
    promotions: {pending: 0},
    candidates: {pending: 0},
  };

  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <KnowledgeSheet
        visible
        layout="regular"
        index={idx}
        nowSecs={NOW}
        pal={paletteFor('dark')}
        zh={false}
        onClose={jest.fn()}
        loadEntry={async id => entries.find(e => e.id === id) ?? null}
        act={async () => ({ok: true})}
      />,
    );
  });
  try {
    // Expand topic, drill into "All 7", then open an entry in the right column.
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-topic-pitfalls'}).props.onPress();
    });
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-topic-all-pitfalls'}).props.onPress();
    });
    await act(async () => {
      tree.root.findByProps({testID: 'knowledge-entry-pitfalls/e0'}).props.onPress();
    });

    // Back button MUST remain visible in split mode when left column is inside a topic.
    const backBtn = tree.root.findByProps({testID: 'knowledge-back'});
    expect(backBtn).toBeDefined();

    // The opened entry row carries selected state in the left column.
    const selectedRow = tree.root.findByProps({testID: 'knowledge-entry-pitfalls/e0'});
    expect(selectedRow.props.accessibilityState).toEqual({selected: true});

    // Tapping back returns the left column to index (with search bar inside listCol).
    await act(async () => {
      backBtn.props.onPress();
    });
    expect(tree.root.findAllByProps({testID: 'knowledge-back'})).toHaveLength(0);
    const listCol = tree.root.findByProps({testID: 'knowledge-list-col'});
    expect(listCol.findAllByProps({testID: 'knowledge-find'}).length).toBeGreaterThan(0);

    // Narrow sheet width (<680pt) collapses cleanly to single column.
    const rootWithLayout = tree.root.findByProps({testID: 'knowledge-root'});
    act(() => {
      rootWithLayout.props.onLayout({nativeEvent: {layout: {width: 640, height: 800}}});
    });
    expect(tree.root.findAllByProps({testID: 'knowledge-split'})).toHaveLength(0);
  } finally {
    act(() => tree.unmount());
  }
});

test('IPD-003 iPad modals bound width, expose accessible=false backdrops, support Escape, and register new shortcuts', () => {
  const pal = paletteFor('dark');
  const ids = new Set(KEYMAP.map(k => k.id));
  expect(ids.has('session.new')).toBe(true);
  expect(ids.has('settings.open')).toBe(true);

  const onCloseAttach = jest.fn();
  let attachTree!: renderer.ReactTestRenderer;
  act(() => {
    attachTree = renderer.create(
      <AttachSheet
        visible
        pal={pal}
        lang="en"
        onClose={onCloseAttach}
        onPhoto={jest.fn()}
        onCamera={jest.fn()}
        onFile={jest.fn()}
        onPaste={jest.fn()}
      />,
    );
  });
  try {
    const backdrop = attachTree.root.findAllByType(TouchableOpacity)[0];
    expect(backdrop.props.accessible).toBe(false);
    expect(StyleSheet.flatten(backdrop.props.style)).toMatchObject({alignItems: 'center'});
    const sheet = attachTree.root.findByProps({testID: TestIds.composer.attachSheet});
    expect(StyleSheet.flatten(sheet.props.style)).toMatchObject({maxWidth: 520});
    act(() => {
      KeyBus.emit('sheet.close');
    });
    expect(onCloseAttach).toHaveBeenCalledTimes(1);
  } finally {
    act(() => attachTree.unmount());
  }

  const onCloseRow = jest.fn();
  let rowTree!: renderer.ReactTestRenderer;
  act(() => {
    rowTree = renderer.create(
      <RowSheet
        agent={nativeAgent('conv-1', 'Desktop session')}
        pal={pal}
        lang="en"
        onClose={onCloseRow}
        onDiff={jest.fn()}
        onAct={jest.fn()}
      />,
    );
  });
  try {
    const backdrop = rowTree.root.findAllByType(TouchableOpacity)[0];
    expect(StyleSheet.flatten(backdrop.props.style)).toMatchObject({alignItems: 'center'});
    const titles = rowTree.root.findAllByType(Text).map(n => n.props.children);
    expect(titles.length).toBeGreaterThan(0);
    act(() => {
      KeyBus.emit('sheet.close');
    });
    expect(onCloseRow).toHaveBeenCalledTimes(1);
  } finally {
    act(() => rowTree.unmount());
  }
});
