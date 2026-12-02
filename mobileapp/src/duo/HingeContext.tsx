import React, {createContext, useContext, useEffect, useMemo, useState} from 'react';
import {NativeEventEmitter, NativeModules, Platform} from 'react-native';
import {useWindowDimensions} from '../ui/windowMetrics';
import {
  classifyPosture,
  DevicePosture,
  HingeState,
  normalizeHingeState,
  UNAVAILABLE_HINGE_STATE,
} from './posture';

const HingeContext = createContext<HingeState>(UNAVAILABLE_HINGE_STATE);

const HINGE_EVENT = 'gtmuxHingeChange';

function sameHingeState(a: HingeState, b: HingeState): boolean {
  return a.available === b.available && a.status === b.status && a.angle === b.angle;
}

/**
 * Observes the isolated native GtmuxHinge module (iOS 27.1+ UIHingeInteraction).
 * Complete no-op on ordinary iPhones, iPads, older iOS, and Android.
 * Accepts an explicit `override` for deterministic testing without foldable hardware.
 */
export function HingeProvider({
  override,
  children,
}: {
  override?: HingeState;
  children: React.ReactNode;
}) {
  const [nativeState, setNativeState] = useState<HingeState>(UNAVAILABLE_HINGE_STATE);

  useEffect(() => {
    if (override) return;
    if (Platform.OS !== 'ios') return;
    const mod = NativeModules.GtmuxHinge;
    if (!mod || typeof mod.currentHingeState !== 'function') return;

    let live = true;
    const apply = (raw: unknown) => {
      if (!live) return;
      const next = normalizeHingeState(raw);
      setNativeState(prev => (sameHingeState(prev, next) ? prev : next));
    };

    const subscription =
      typeof mod.addListener === 'function' && typeof mod.removeListeners === 'function'
        ? new NativeEventEmitter(mod).addListener(HINGE_EVENT, apply)
        : undefined;

    Promise.resolve(mod.currentHingeState()).then(apply).catch(() => {});

    return () => {
      live = false;
      subscription?.remove();
    };
  }, [override]);

  const effective = override ?? nativeState;
  return <HingeContext.Provider value={effective}>{children}</HingeContext.Provider>;
}

export function useHingeState(): HingeState {
  return useContext(HingeContext);
}

export function useDevicePosture(): DevicePosture {
  const hinge = useHingeState();
  const {width, height} = useWindowDimensions();
  return useMemo(() => classifyPosture({width, height, hinge}), [width, height, hinge]);
}
