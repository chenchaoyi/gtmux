import { useEffect, useMemo, useRef, useState } from 'react';
import {
  AccessibilityInfo,
  Animated,
  Easing,
  Keyboard,
  Platform,
  type KeyboardEvent,
} from 'react-native';
import { isDocked, type Frame } from './keyboardFrame';
import { CHROME_ANIM_MS } from './liveEdge';

function visibleFrame(frame: Frame) {
  // Android reports visibility independently of iOS window coordinates.
  return Platform.OS === 'ios' && typeof frame.screenY === 'number'
    ? isDocked(frame)
    : frame.height > 0;
}

/** Keyboard visibility and scroll position independently fold the same floating chrome. */
export function useKeyboardChrome(scrollCollapse: Animated.Value) {
  const [keyboardVisible, setKeyboardVisible] = useState(() => {
    const frame = Keyboard.metrics?.();
    return frame ? visibleFrame(frame) : Keyboard.isVisible();
  });
  const shown = useRef(keyboardVisible);
  const [keyboardCollapse] = useState(
    () => new Animated.Value(keyboardVisible ? 1 : 0),
  );
  const reducedMotion = useRef(true);
  const collapse = useMemo(
    () =>
      Animated.add(scrollCollapse, keyboardCollapse).interpolate({
        inputRange: [0, 1, 2],
        outputRange: [0, 1, 1],
        extrapolate: 'clamp',
      }),
    [scrollCollapse, keyboardCollapse],
  );
  useEffect(() => {
    let active = true;
    AccessibilityInfo.isReduceMotionEnabled().then(
      value => {
        if (active) reducedMotion.current = value;
      },
      () => {},
    );
    const motion = AccessibilityInfo.addEventListener(
      'reduceMotionChanged',
      value => {
        reducedMotion.current = value;
      },
    );
    const move = (visible: boolean, event: KeyboardEvent) => {
      if (shown.current === visible) return;
      shown.current = visible;
      setKeyboardVisible(visible);
      keyboardCollapse.stopAnimation();
      Animated.timing(keyboardCollapse, {
        toValue: visible ? 1 : 0,
        duration: reducedMotion.current ? 0 : event.duration ?? CHROME_ANIM_MS,
        easing: Easing.inOut(Easing.ease),
        useNativeDriver: true,
      }).start();
    };
    const change = (event: KeyboardEvent) =>
      move(visibleFrame(event.endCoordinates), event);
    const frames =
      Platform.OS === 'ios'
        ? [
            Keyboard.addListener('keyboardWillChangeFrame', change),
            Keyboard.addListener('keyboardDidChangeFrame', change),
          ]
        : [];
    const show = Keyboard.addListener(
      Platform.OS === 'ios' ? 'keyboardWillShow' : 'keyboardDidShow',
      change,
    );
    const hide = Keyboard.addListener(
      Platform.OS === 'ios' ? 'keyboardWillHide' : 'keyboardDidHide',
      e => move(false, e),
    );
    return () => {
      active = false;
      frames.forEach(sub => sub.remove());
      show.remove();
      hide.remove();
      motion.remove();
      keyboardCollapse.stopAnimation();
    };
  }, [keyboardCollapse]);
  return { collapse, keyboardVisible };
}
