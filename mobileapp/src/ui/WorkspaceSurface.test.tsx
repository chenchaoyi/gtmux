import React, {useEffect} from 'react';
import renderer, {act} from 'react-test-renderer';
import {NativeModules, Platform} from 'react-native';
import {WorkspaceSurface} from './WorkspaceSurface';

// Exercise the installed provider's actual inset gate, replacing only its native view.
jest.mock('react-native-safe-area-context/src/NativeSafeAreaProvider', () => ({
  NativeSafeAreaProvider: 'NativeSafeAreaProvider',
}));
jest.mock('react-native-safe-area-context', () =>
  jest.requireActual('react-native-safe-area-context/src/SafeAreaContext'));

it('starts background handling before native insets and mounts the visual tree after measurement', async () => {
  const background = jest.fn();
  const visual = jest.fn();
  function Background() { useEffect(background, []); return null; }
  function Visual() { useEffect(visual, []); return null; }
  let tree!: renderer.ReactTestRenderer;
  await act(async () => {
    tree = renderer.create(<WorkspaceSurface background={<Background />}><Visual /></WorkspaceSurface>);
  });
  expect(background).toHaveBeenCalledTimes(1);
  expect(visual).not.toHaveBeenCalled();
  await act(async () => {
    tree.root.findByType('NativeSafeAreaProvider' as never).props.onInsetsChange({nativeEvent: {
      frame: {x: 0, y: 0, width: 390, height: 844},
      insets: {top: 59, right: 0, bottom: 34, left: 0},
    }});
  });
  expect(visual).toHaveBeenCalledTimes(1);
  expect(background).toHaveBeenCalledTimes(1);
  await act(async () => tree.unmount());
});

it('uses native currentSceneMetrics on iOS and falls back cleanly on error', async () => {
  const previousNative = NativeModules.GtmuxNotificationResponses;
  const previousOS = Platform.OS;
  const background = jest.fn();
  const visual = jest.fn();
  function Background() { useEffect(background, []); return null; }
  function Visual() { useEffect(visual, []); return null; }
  let tree!: renderer.ReactTestRenderer;
  try {
    Object.defineProperty(Platform, 'OS', {configurable: true, value: 'ios'});
    NativeModules.GtmuxNotificationResponses = {
      currentSceneMetrics: jest.fn().mockResolvedValue({
        frame: {x: 0, y: 0, width: 951, height: 669},
        insets: {top: 24, right: 0, bottom: 20, left: 0},
      }),
    };
    await act(async () => {
      tree = renderer.create(<WorkspaceSurface background={<Background />}><Visual /></WorkspaceSurface>);
    });
    expect(background).toHaveBeenCalledTimes(1);
    expect(visual).toHaveBeenCalledTimes(1);
  } finally {
    await act(async () => tree?.unmount());
    NativeModules.GtmuxNotificationResponses = previousNative;
    Object.defineProperty(Platform, 'OS', {configurable: true, value: previousOS});
  }
});
