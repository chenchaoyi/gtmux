import React from 'react';
import {AccessibilityInfo, Animated, ScrollView, StyleSheet, Text} from 'react-native';
import renderer, {act} from 'react-test-renderer';
import {Splash} from './Splash';
import {LoadingMark} from './LoadingMark';
import {BrandLoader} from './BrandLoader';
import {paletteFor} from './theme';

jest.mock('react-native-safe-area-context', () => ({useSafeAreaInsets: () => ({top: 59, bottom: 34, left: 0, right: 0})}));

function rgb(value: string): number[] {
  if (value.startsWith('#')) return [1, 3, 5].map(i => parseInt(value.slice(i, i + 2), 16) / 255).concat(1);
  const values = value.match(/[\d.]+/g)!.map(Number);
  return values.slice(0, 3).map(x => x / 255).concat(values[3] ?? 1);
}
function luminance(values: number[]) {
  return values.map(c => c <= 0.04045 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4))
    .reduce((sum, c, i) => sum + c * [0.2126, 0.7152, 0.0722][i], 0);
}
function contrast(foreground: string, background: string, opacity: number) {
  const fg = rgb(foreground), bg = rgb(background);
  const a = fg[3] * opacity;
  const f = luminance(fg.slice(0, 3).map((c, i) => c * a + bg[i] * (1 - a)));
  const b = luminance(bg.slice(0, 3));
  return (Math.max(f, b) + 0.05) / (Math.min(f, b) + 0.05);
}

test.each(['light', 'dark'])('one startup mark keeps progress and the attributed epigraph readable (%s)', async appearance => {
  jest.spyOn(AccessibilityInfo, 'isReduceMotionEnabled').mockResolvedValue(true);
  const viewport = {width: 430, height: 932, scale: 3, fontScale: 1};
  const size = jest.spyOn(require('react-native'), 'useWindowDimensions').mockReturnValue(viewport);
  const pal = paletteFor(appearance);
  let tree: renderer.ReactTestRenderer;
  await act(async () => {tree = renderer.create(<Splash pal={pal} lang="en" />);});
  for (const text of tree!.root.findAllByType(Text)) {
    const style = StyleSheet.flatten(text.props.style);
    expect(contrast(style.color, pal.bg, style.opacity ?? 1)).toBeGreaterThanOrEqual(4.5);
  }
  expect(tree!.root.findAllByType(LoadingMark)).toHaveLength(1);
  expect(tree!.root.findByProps({testID: 'launch-mark'}).props.resizeMode).toBe('contain');
  const progress = () => tree!.root.findByProps({accessibilityRole: 'progressbar'});
  expect(progress().props.accessibilityLabel).toBe('Restoring settings…');
  expect(progress().props.accessibilityState.busy).toBe(true);
  const copy = () => tree!.root.findAllByType(Text).map(t => t.props.children).join(' ');
  expect(copy()).toContain('A beginning');
  expect(copy()).toContain('Frank Herbert · Dune');
  const canvas = () => StyleSheet.flatten(tree!.root.findByType(ScrollView).props.contentContainerStyle);
  expect(canvas().paddingTop + 56).toBe(viewport.height / 2 - 86);
  expect(canvas().paddingBottom).toBeGreaterThanOrEqual(34 + 24);
  await act(async () => tree!.update(<Splash pal={pal} lang="zh" />));
  expect(copy()).toContain('初始之际');
  expect(copy()).toContain('《沙丘》');
  for (const change of [{width: 932, height: 430}, {fontScale: 2}, {width: 280}]) {
    size.mockReturnValue({...viewport, ...change});
    await act(async () => tree!.update(<Splash pal={pal} lang="zh" />));
    expect(progress().props.accessibilityLabel).toBe('正在恢复设置…');
    expect(tree!.root.findAllByProps({testID: 'splash-epigraph'})).toHaveLength(0);
    expect(canvas().paddingTop).toBeGreaterThanOrEqual(59 + 16);
  }
  await act(async () => tree!.unmount());
  jest.restoreAllMocks();
});

test('reduced motion never starts the pane cycle; changing the setting stops a live loop', async () => {
  const start = jest.fn(), stop = jest.fn();
  const loop = jest.spyOn(Animated, 'loop').mockReturnValue({start, stop, reset: jest.fn()} as any);
  jest.spyOn(AccessibilityInfo, 'isReduceMotionEnabled').mockResolvedValue(true);
  let change: (value: boolean) => void = () => {};
  const remove = jest.fn();
  const observe = (_name: string, handler: unknown) => {
    change = handler as (value: boolean) => void;
    return {remove};
  };
  jest.spyOn(AccessibilityInfo, 'addEventListener').mockImplementation(observe as unknown as typeof AccessibilityInfo.addEventListener);
  let tree: renderer.ReactTestRenderer;
  await act(async () => {tree = renderer.create(<BrandLoader />);});
  expect(loop).not.toHaveBeenCalled();
  act(() => change(false));
  expect(start).toHaveBeenCalledTimes(1);
  act(() => change(true));
  expect(stop).toHaveBeenCalledTimes(1);
  await act(async () => tree!.unmount());
  expect(remove).toHaveBeenCalledTimes(1);
  jest.restoreAllMocks();
});

test('a live Reduce Motion change wins over a stale initial preference query', async () => {
  const loop = jest.spyOn(Animated, 'loop').mockReturnValue({start: jest.fn(), stop: jest.fn(), reset: jest.fn()} as any);
  let resolve: (value: boolean) => void = () => {};
  jest.spyOn(AccessibilityInfo, 'isReduceMotionEnabled').mockImplementation(() => new Promise(done => {resolve = done;}));
  let change: (value: boolean) => void = () => {};
  const observe = (_name: string, handler: unknown) => {
    change = handler as (value: boolean) => void;
    return {remove: jest.fn()};
  };
  jest.spyOn(AccessibilityInfo, 'addEventListener').mockImplementation(observe as unknown as typeof AccessibilityInfo.addEventListener);
  let tree: renderer.ReactTestRenderer;
  await act(async () => {tree = renderer.create(<BrandLoader />);});
  act(() => change(true));
  await act(async () => resolve(false));
  expect(loop).not.toHaveBeenCalled();
  await act(async () => tree!.unmount());
  jest.restoreAllMocks();
});
