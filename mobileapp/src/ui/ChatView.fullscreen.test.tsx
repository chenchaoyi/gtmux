import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {ScrollView, StyleSheet, Text} from 'react-native';
import {ChatView} from './ChatView';
import {Agent} from '../api/types';
import {paletteFor} from './theme';
import {TestIds} from '../constants/testIds';

const agent = {pane_id: '%1', agent: 'Codex', status: 'idle'} as Agent;

test.each([undefined, 59, 0])('chat collapse control clears the safe top %s and still toggles', controlsTop => {
  jest.useFakeTimers();
  let tree!: renderer.ReactTestRenderer;
  try {
    act(() => {
      tree = renderer.create(<ChatView agent={agent} lines={[]} status="idle" fontSize={13}
        pal={paletteFor('dark')} lang="en" turns={[{prompt: 'hello', response: 'done', time: ''}]}
        loading={false} controlsTop={controlsTop} />);
    });
    const bar = tree.root.findByProps({testID: 'chat-collapse-bar'});
    const style = StyleSheet.flatten(bar.props.style);
    if (controlsTop === undefined) {
      expect(style.position).toBeUndefined();
    } else {
      expect(style.position).toBe('absolute');
      expect(style.top).toBe(controlsTop);
      expect(style.left).toBeUndefined();
      expect(style.right).toBe(14);
      expect(style.height).toBe(44);
      expect(style.backgroundColor).toBe('transparent');
      expect(bar.props.pointerEvents).toBe('box-none');
      const scroll = tree.root.findByType(ScrollView);
      expect(StyleSheet.flatten(scroll.props.contentContainerStyle).paddingTop).toBe(controlsTop + 44);
      expect(style.borderWidth ?? 0).toBe(0);
    }
    const control = () => tree.root.findAll(n => n.props.testID === TestIds.detail.collapseAll && typeof n.props.onPress === 'function')[0];
    expect(control().props.accessibilityLabel).toBe('Collapse all');
    expect(control().findByType(Text).props.children).toBe('Collapse all');
    expect(control().findByType(Text).props.maxFontSizeMultiplier).toBe(1.35);
    act(() => control().props.onPress());
    act(() => jest.advanceTimersByTime(100));
    expect(control().props.accessibilityLabel).toBe('Expand all');
    expect(control().findByType(Text).props.children).toBe('Expand all');
    act(() => control().props.onPress());
    act(() => jest.advanceTimersByTime(100));
    expect(control().props.accessibilityLabel).toBe('Collapse all');
  } finally {
    if (tree) act(() => tree.unmount());
    jest.useRealTimers();
  }
});

// Out of full screen the host's chrome floats over the chat's top. The bar sat in the flow
// at y=0, under the chrome, where it could not be seen or tapped (%6, 2026-10-06: y=62
// under a chrome reaching 140). It now floats just under the chrome and rides its slide.
test('out of full screen the collapse bar sits under the chrome and moves with it', () => {
  const {Animated} = require('react-native');
  const slide = new Animated.Value(0);
  let tree!: renderer.ReactTestRenderer;
  act(() => {
    tree = renderer.create(<ChatView agent={agent} lines={[]} status="idle" fontSize={13}
      pal={paletteFor('dark')} lang="en" turns={[{prompt: 'hello', response: 'done', time: ''}]}
      loading={false} topPad={140} controlsTop={140}
      controlsShift={slide.interpolate({inputRange: [0, 1], outputRange: [0, -140]})} />);
  });
  const bar = tree.root.findAll(n => n.props.testID === 'chat-collapse-bar')[0];
  const style = StyleSheet.flatten(bar.props.style);
  expect(style.position).toBe('absolute');
  expect(style.top).toBe(140);
  expect(style.transform?.[0]).toHaveProperty('translateY');
  act(() => tree.unmount());
});

// The screen wires it: not in full screen, the bar's top is the chrome's height and it
// follows the chrome's collapse; in full screen it clears the safe area and stays put.
test('the detail screen hands the chat the chrome height and its slide', () => {
  // eslint-disable-next-line @typescript-eslint/no-var-requires
  const fs = require('fs') as {readFileSync: (p: string, e: string) => string};
  const req = require as unknown as {resolve: (m: string) => string};
  const src = fs.readFileSync(req.resolve('../screens/DetailScreen.tsx'), 'utf8');
  expect(src).toContain('controlsTop={fullscreen ? insets.top : chromeH + questionInset}');
  expect(src).toContain('const chatControlsShift = useMemo(');
  expect(src).toContain('collapse.interpolate({inputRange: [0, 1], outputRange: [0, -chromeH]})');
  expect(src).toContain('controlsShift={fullscreen ? undefined : chatControlsShift}');
});

test('entering and leaving full screen keeps the transform array valid for Android Fabric', () => {
  const {Animated}=require('react-native');const slide=new Animated.Value(0);
  const props={agent,lines:[],status:'idle' as const,fontSize:13,pal:paletteFor('dark'),lang:'en' as const,turns:[{prompt:'hello',response:'done',time:''}],loading:false};
  let tree!:renderer.ReactTestRenderer;
  act(()=>{tree=renderer.create(<ChatView {...props} controlsShift={slide.interpolate({inputRange:[0,1],outputRange:[0,-140]})} />);});
  for (const shift of [undefined,slide.interpolate({inputRange:[0,1],outputRange:[0,-140]}),undefined]) {
    act(()=>tree.update(<ChatView {...props} controlsShift={shift} />));
    const style=StyleSheet.flatten(tree.root.findAll(n=>n.props.testID==='chat-collapse-bar')[0].props.style);
    expect(Array.isArray(style.transform)).toBe(true);expect(style.transform).toHaveLength(1);
    if (!shift) expect(style.transform).toEqual([{translateY:0}]);
  }
  act(()=>tree.unmount());
});

test('CHP-003 floating Collapse all renders a compact opaque surface pill while keeping the outer bar transparent', () => {
  for (const mode of ['light', 'dark'] as const) {
    const pal = paletteFor(mode);
    let tree!: renderer.ReactTestRenderer;
    act(() => {
      tree = renderer.create(
        <ChatView
          agent={agent}
          lines={[]}
          status="idle"
          fontSize={13}
          pal={pal}
          lang="en"
          turns={[{prompt: 'hello', response: 'done', time: ''}]}
          loading={false}
          controlsTop={59}
        />,
      );
    });
    const bar = tree.root.findByProps({testID: 'chat-collapse-bar'});
    const barStyle = StyleSheet.flatten(bar.props.style);
    expect(barStyle.backgroundColor).toBe('transparent');
    expect(bar.props.pointerEvents).toBe('box-none');
    const pill = tree.root.findByProps({testID: 'chat-collapse-pill'});
    const pillStyle = StyleSheet.flatten(pill.props.style);
    expect(pillStyle.backgroundColor).toBe(pal.surface);
    expect(pillStyle.borderColor).toBe(pal.divider);
    expect(pillStyle.borderRadius).toBe(14);
    act(() => tree.unmount());
  }

  let inlineTree!: renderer.ReactTestRenderer;
  act(() => {
    inlineTree = renderer.create(
      <ChatView
        agent={agent}
        lines={[]}
        status="idle"
        fontSize={13}
        pal={paletteFor('light')}
        lang="en"
        turns={[{prompt: 'hello', response: 'done', time: ''}]}
        loading={false}
      />,
    );
  });
  const inlinePill = inlineTree.root.findByProps({testID: 'chat-collapse-pill'});
  expect(inlinePill.props.style).toBeUndefined();
  act(() => inlineTree.unmount());
});
