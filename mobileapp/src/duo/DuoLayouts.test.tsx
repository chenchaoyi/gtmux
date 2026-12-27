import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {ScrollView, StyleSheet, Text} from 'react-native';
import {paletteFor} from '../ui/theme';
import {classifyPosture, UNAVAILABLE_HINGE_STATE} from './posture';
import {DuoWorkbenchToggle} from './DuoWorkbenchToggle';
import {DuoDualPaneView} from './DuoDualPaneView';
import {DuoTabletopLayout} from './DuoTabletopLayout';

const pal = paletteFor('light');

test('DuoWorkbenchToggle renders null on non-foldable devices and toggles cleanly on flat-landscape Duo', () => {
  const ordinary = classifyPosture({width: 951, height: 669, hinge: UNAVAILABLE_HINGE_STATE});
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <DuoWorkbenchToggle posture={ordinary} active={false} isPlainPane={false} isNative={false} pal={pal} lang="en" onToggle={jest.fn()} />,
    );
  });
  expect(tree.toJSON()).toBeNull();
  act(() => tree.unmount());

  const duoFlat = classifyPosture({
    width: 951,
    height: 669,
    hinge: {available: true, status: 'fullyOpen', angle: Math.PI},
  });
  const onToggle = jest.fn();
  act(() => {
    tree = renderer.create(
      <DuoWorkbenchToggle posture={duoFlat} active={false} isPlainPane={false} isNative={false} pal={pal} lang="zh" onToggle={onToggle} />,
    );
  });
  const btn = tree.root.findByProps({testID: 'duo-dual-toggle'});
  expect(btn.props.accessibilityState).toEqual({selected: false});
  act(() => btn.props.onPress());
  expect(onToggle).toHaveBeenCalledTimes(1);
  act(() => tree.unmount());
});

test('DuoDualPaneView aligns Chat and Terminal halves around the vertical physical crease gutter', () => {
  const duoFlat = classifyPosture({
    width: 951,
    height: 669,
    hinge: {available: true, status: 'fullyOpen', angle: Math.PI},
  });
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <DuoDualPaneView
        posture={duoFlat}
        pal={pal}
        lang="en"
        badgeTop={84}
        primary={<Text testID="left-chat">chat-body</Text>}
        secondary={<Text testID="right-term">term-body</Text>}
      />,
    );
  });
  expect(StyleSheet.flatten(tree.root.findByProps({testID: 'duo-dual-left'}).props.style).width).toBe(468);
  expect(StyleSheet.flatten(tree.root.findByProps({testID: 'duo-crease-gutter'}).props.style).width).toBe(16);
  expect(tree.root.findByProps({testID: 'left-chat'}).props.children).toBe('chat-body');
  expect(tree.root.findByProps({testID: 'right-term'}).props.children).toBe('term-body');
  act(() => tree.unmount());
});

test('DuoTabletopLayout splits live display and ergonomic quick-key deck across the horizontal fold', () => {
  const tabletop = classifyPosture({
    width: 951,
    height: 669,
    hinge: {available: true, status: 'partiallyOpen', angle: (110 * Math.PI) / 180},
  });
  const onSendQuickKey = jest.fn();
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(
      <DuoTabletopLayout
        posture={tabletop}
        pal={pal}
        lang="zh"
        topContent={<Text testID="top-live">live-pane</Text>}
        bottomControls={<Text testID="deck-composer">composer</Text>}
        inputEnabled
        onSendQuickKey={onSendQuickKey}
      />,
    );
  });
  expect(StyleSheet.flatten(tree.root.findByProps({testID: 'duo-tabletop-top'}).props.style).height).toBe(327);
  expect(tree.root.findByProps({testID: 'duo-tabletop-crease'}).findByType(Text).props.children).toBe('桌面操控 · 110°');
  act(() => tree.root.findByProps({testID: 'duo-key-esc'}).props.onPress());
  act(() => tree.root.findByProps({testID: 'duo-key-ctrlc'}).props.onPress());
  act(() => tree.root.findByProps({testID: 'duo-key-enter'}).props.onPress());
  expect(onSendQuickKey).toHaveBeenNthCalledWith(1, 'Escape');
  expect(onSendQuickKey).toHaveBeenNthCalledWith(2, 'C-c');
  expect(onSendQuickKey).toHaveBeenNthCalledWith(3, 'Enter');
  act(() => tree.unmount());
});

test('HSE-005 tabletop honors key availability and handles the first tap', () => {
  const posture = classifyPosture({width: 951, height: 669, hinge: {available: true, status: 'partiallyOpen', angle: 1.5}});
  const send = jest.fn();
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(<DuoTabletopLayout posture={posture} pal={pal} lang="en" topContent={null}
      bottomControls={null} inputEnabled onSendQuickKey={send} keyEnabled={key => key === 'Escape'} />);
  });
  expect(tree.root.findByType(ScrollView).props.keyboardShouldPersistTaps).toBe('handled');
  expect(tree.root.findByProps({testID: 'duo-key-enter'}).props.disabled).toBe(true);
  act(() => tree.root.findByProps({testID: 'duo-key-esc'}).props.onPress());
  expect(send).toHaveBeenCalledWith('Escape');
  act(() => tree.unmount());
});
