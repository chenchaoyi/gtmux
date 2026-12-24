import React, { useCallback, useLayoutEffect, useRef, useState } from 'react';
import {
  Dimensions,
  Keyboard,
  KeyboardAvoidingView as NativeAvoider,
  Platform,
  View,
  type KeyboardEvent,
  type ViewProps,
} from 'react-native';

type Frame = KeyboardEvent['endCoordinates'];

// A floating keyboard must not lift the entire reader. Sheet bounds and the
// keyboard are both measured in window coordinates, not relative to a parent.
export function keyboardOverlap(frame: Frame | undefined, bottom: number) {
  if (
    !frame ||
    frame.height <= 0 ||
    frame.screenY <= 0 ||
    frame.screenY + frame.height < Dimensions.get('window').height - 1
  ) {
    return 0;
  }
  return Math.max(0, Math.min(frame.height, bottom - frame.screenY));
}

export const KeyboardDocked = React.createContext<boolean | undefined>(
  undefined,
);

function IOSAvoider({ style, children, ...props }: ViewProps) {
  const view = useRef<View>(null);
  const bottom = useRef(Dimensions.get('window').height);
  const frame = useRef<Frame | undefined>(undefined);
  const [padding, setPadding] = useState(() => {
    frame.current = Keyboard.metrics?.();
    return keyboardOverlap(frame.current, bottom.current);
  });
  const target = useRef(padding);
  const update = useCallback((event?: KeyboardEvent) => {
    const next = keyboardOverlap(frame.current, bottom.current);
    if (next === target.current) return;
    target.current = next;
    if (event && event.duration > 0) Keyboard.scheduleLayoutAnimation(event);
    setPadding(next);
  }, []);
  const measure = useCallback(() => {
    view.current?.measureInWindow((_x, y, _w, height) => {
      if (height > 0 && view.current) {
        bottom.current = y + height;
        update();
      }
    });
  }, [update]);

  useLayoutEffect(() => {
    const change = (event: KeyboardEvent) => {
      frame.current = event.endCoordinates;
      update(event);
    };
    const hide = (event: KeyboardEvent) => {
      frame.current = undefined;
      update(event);
    };
    const subs = [
      Keyboard.addListener('keyboardWillShow', change),
      Keyboard.addListener('keyboardWillChangeFrame', change),
      Keyboard.addListener('keyboardDidChangeFrame', change),
      Keyboard.addListener('keyboardDidShow', change),
      Keyboard.addListener('keyboardWillHide', hide),
      Keyboard.addListener('keyboardDidHide', hide),
    ];
    return () => subs.forEach(sub => sub.remove());
  }, [update]);

  return (
    <View
      {...props}
      ref={view}
      collapsable={false}
      onLayout={measure}
      style={[style, { paddingBottom: padding }]}
    >
      <KeyboardDocked.Provider value={padding > 0}>
        {children}
      </KeyboardDocked.Provider>
    </View>
  );
}

export function KeyboardAvoidingView(props: ViewProps) {
  return Platform.OS === 'ios' ? (
    <IOSAvoider {...props} />
  ) : (
    <NativeAvoider {...props} behavior="height" />
  );
}
