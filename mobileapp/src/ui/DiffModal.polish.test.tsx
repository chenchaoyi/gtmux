import React from 'react';
import {FlatList, ScrollView, StyleSheet} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import AsyncStorage from '@react-native-async-storage/async-storage';
import {DiffModal} from './DiffModal';
import {CodeText} from './CodeText';
import {DIFF_WRAP_KEY} from './fontSettings';
import {paletteFor} from './theme';

const SAMPLE_DIFF = [
  '# worktree "/tmp/demo"',
  '# branch main',
  'diff --git a/src/a.ts b/src/a.ts',
  '--- a/src/a.ts',
  '+++ b/src/a.ts',
  '@@ -1,2 +1,2 @@',
  '-const oldValue = 1;',
  '+const newValue = 2;',
  'diff --git a/docs/readme.md b/docs/readme.md',
  '--- a/docs/readme.md',
  '+++ b/docs/readme.md',
  '@@ -1 +1 @@',
  '-before',
  '+after',
].join('\n');

let tree: renderer.ReactTestRenderer | undefined;
const storage = new Map<string, string>();

beforeEach(() => {
  storage.clear();
  jest.spyOn(AsyncStorage, 'getItem').mockImplementation(async (k: string) => storage.get(k) ?? null);
  jest.spyOn(AsyncStorage, 'setItem').mockImplementation(async (k: string, v: string) => {
    storage.set(k, v);
  });
});

afterEach(() => {
  if (tree) {
    act(() => tree!.unmount());
    tree = undefined;
  }
  jest.restoreAllMocks();
});

test('SPP-004 DiffModal adapts to light theme, enables selection, toggles expand/collapse, refreshes, and persists wrap', async () => {
  const light = paletteFor('light');
  const diff = jest.fn().mockResolvedValue(SAMPLE_DIFF);
  await act(async () => {
    tree = renderer.create(
      <DiffModal
        visible
        paneId="%1"
        pal={light}
        lang="en"
        onClose={() => {}}
        client={{diff} as any}
      />,
    );
  });

  // Light theme surfaces (no hardcoded dark #0A0A0C/#1C1C21 chrome) and black scroll indicator.
  const summary = tree!.root.findByProps({testID: 'diff-summary'});
  expect(StyleSheet.flatten(summary.props.style).backgroundColor).toBe(light.surface);
  const body = tree!.root.findByProps({testID: 'diff-body'});
  expect(StyleSheet.flatten(body.props.style).backgroundColor).toBe(light.bg);
  const horizontal = tree!.root.findAllByType(ScrollView).find(n => n.props.testID === 'diff-horizontal')!;
  expect(horizontal.props.indicatorStyle).toBe('black');

  // Expand all / Collapse all toggle.
  const list = () => tree!.root.findByType(FlatList);
  expect(list().props.data).toEqual(['docs', 'src']);
  const foldToggle = () => tree!.root.findByProps({testID: 'diff-collapse-all'});
  expect(foldToggle().props.accessibilityLabel).toBe('Expand all');
  act(() => foldToggle().props.onPress());
  expect(list().props.data).toContain('+const newValue = 2;');
  expect(list().props.data).toContain('+after');
  expect(foldToggle().props.accessibilityLabel).toBe('Collapse all');

  // Code rows use light syntax highlighting (dark={false}) and allow text selection.
  const addedIndex = list().props.data.indexOf('+const newValue = 2;');
  expect(addedIndex).toBeGreaterThan(-1);
  let rowTree!: renderer.ReactTestRenderer;
  act(() => {
    rowTree = renderer.create(
      list().props.renderItem({item: '+const newValue = 2;', index: addedIndex}),
    );
  });
  const codeText = rowTree.root.findByType(CodeText);
  expect(codeText.props.dark).toBe(false);
  expect(codeText.props.selectable).toBe(true);
  act(() => rowTree.unmount());

  // Collapse all folds back to directory summaries.
  act(() => foldToggle().props.onPress());
  expect(list().props.data).toEqual(['docs', 'src']);

  // Wrap toggle persists to AsyncStorage.
  const wrapBtn = tree!.root.findByProps({testID: 'diff-wrap'});
  expect(wrapBtn.props.accessibilityState.selected).toBe(true);
  await act(async () => wrapBtn.props.onPress());
  expect(await AsyncStorage.getItem(DIFF_WRAP_KEY)).toBe('0');

  // Manual Refresh button re-invokes client.diff.
  const refreshBtn = tree!.root.findByProps({testID: 'diff-refresh'});
  await act(async () => refreshBtn.props.onPress());
  expect(diff).toHaveBeenCalledTimes(2);
});
