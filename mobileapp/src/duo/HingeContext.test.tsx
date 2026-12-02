import React from 'react';
import renderer, {act} from 'react-test-renderer';
import {NativeEventEmitter, NativeModules, Platform, Text, View} from 'react-native';
import {WindowMetricsProvider} from '../ui/windowMetrics';
import {HingeProvider, useDevicePosture} from './HingeContext';

function PostureProbe() {
  const posture = useDevicePosture();
  return <Text testID="posture-json">{JSON.stringify(posture)}</Text>;
}

const originalOS = Platform.OS;
const originalHinge = NativeModules.GtmuxHinge;

afterEach(() => {
  Object.defineProperty(Platform, 'OS', {configurable: true, value: originalOS});
  NativeModules.GtmuxHinge = originalHinge;
  jest.restoreAllMocks();
});

test('HingeProvider is a complete no-op when native GtmuxHinge is absent', async () => {
  Object.defineProperty(Platform, 'OS', {configurable: true, value: 'ios'});
  NativeModules.GtmuxHinge = undefined;
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <WindowMetricsProvider>
        <HingeProvider>
          <PostureProbe />
        </HingeProvider>
      </WindowMetricsProvider>,
    );
  });
  const parsed = JSON.parse(tree.root.findByProps({testID: 'posture-json'}).props.children);
  expect(parsed.kind).toBe('none');
  expect(parsed.isFoldable).toBe(false);
  await act(async () => tree.unmount());
});

test('HingeProvider observes native GtmuxHinge state and live events on iOS and reacts to root resize', async () => {
  Object.defineProperty(Platform, 'OS', {configurable: true, value: 'ios'});
  let emitHinge: ((payload: any) => void) | undefined;
  const remove = jest.fn();
  jest.spyOn(NativeEventEmitter.prototype, 'addListener').mockImplementation((event, cb) => {
    if (event === 'gtmuxHingeChange') emitHinge = cb as any;
    return {remove} as any;
  });
  NativeModules.GtmuxHinge = {
    currentHingeState: jest.fn().mockResolvedValue({available: true, status: 'closed', angle: 0}),
    addListener: jest.fn(),
    removeListeners: jest.fn(),
  };

  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <WindowMetricsProvider>
        <HingeProvider>
          <PostureProbe />
        </HingeProvider>
      </WindowMetricsProvider>,
    );
  });
  const read = () => JSON.parse(tree.root.findByProps({testID: 'posture-json'}).props.children);
  const layout = (width: number, height: number) =>
    act(async () => {
      tree.root.findAllByType(View).find(n => n.props.testID === 'window-metrics-root')!.props.onLayout({
        nativeEvent: {layout: {x: 0, y: 0, width, height}},
      });
    });

  await layout(466, 678);
  expect(read().kind).toBe('closed');

  await layout(951, 669);
  await act(async () => emitHinge?.({available: true, status: 'fullyOpen', angle: Math.PI}));
  expect(read()).toMatchObject({kind: 'flat-landscape', creaseAxis: 'vertical', primarySize: 468});

  await act(async () => emitHinge?.({available: true, status: 'partiallyOpen', angle: Math.PI / 2}));
  expect(read()).toMatchObject({kind: 'tabletop', creaseAxis: 'horizontal', angleDeg: 90});

  await act(async () => tree.unmount());
  expect(remove).toHaveBeenCalledTimes(1);
});

test('HingeProvider override lets tests simulate Duo postures deterministically', async () => {
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(
      <WindowMetricsProvider>
        <HingeProvider override={{available: true, status: 'partiallyOpen', angle: 1.8}}>
          <PostureProbe />
        </HingeProvider>
      </WindowMetricsProvider>,
    );
  });
  const parsed = JSON.parse(tree.root.findByProps({testID: 'posture-json'}).props.children);
  expect(parsed.kind).toBe('tabletop');
  expect(parsed.isFoldable).toBe(true);
  await act(async () => tree.unmount());
});
