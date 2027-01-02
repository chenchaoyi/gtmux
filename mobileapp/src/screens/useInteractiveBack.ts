import {useEffect, useLayoutEffect, useMemo, useRef, useState} from 'react';
import {AccessibilityInfo, Animated, Easing, PanResponder} from 'react-native';

export const EDGE_BACK_ZONE_PX = 28;
export const EDGE_BACK_COMMIT_DX = 64;
export const EDGE_BACK_COMMIT_VX = 0.45;

export function shouldTriggerEdgeBackGesture(
  x0: number,
  dx: number,
  dy: number,
  enabled: boolean,
): boolean {
  return enabled && x0 >= 0 && x0 <= EDGE_BACK_ZONE_PX && dx > 14 && dx > Math.abs(dy) * 1.5;
}

export function shouldCommitEdgeBackGesture(dx: number, vx: number): boolean {
  return dx >= EDGE_BACK_COMMIT_DX || (dx >= 28 && vx >= EDGE_BACK_COMMIT_VX);
}

// This is only for a mounted inline workspace. Stack routes are driven by UIKit.
export function useInteractiveBack(
  enabled: boolean, width: number, revision: number, setShowList: (show: boolean) => void,
) {
  const [offset] = useState(() => new Animated.Value(0));
  const [revealing, setRevealing] = useState(false);
  const reduced = useRef(false);
  useEffect(() => {
    let reading = true;
    AccessibilityInfo.isReduceMotionEnabled().then(value => {
      if (reading) reduced.current = value;
    }, () => {});
    const sub = AccessibilityInfo.addEventListener('reduceMotionChanged', value => {
      reading = false;
      reduced.current = value;
    });
    return () => {reading = false; sub.remove();};
  }, []);

  const gesture = useMemo(() => {
    let startX: number | null = null;
    let dragging = false;
    let settling = false;
    let distance = 0;
    let active = false;
    let generation = 0;
    function track(x: number) {
      if (startX === null || !Number.isFinite(x)) return;
      distance = Math.max(0, Math.min(width, x - startX));
      offset.setValue(distance);
    }
    function finish(commit: boolean) {
      startX = null;
      if (!active || !dragging) return;
      dragging = false;
      settling = true;
      const owner = ++generation;
      const target = commit ? width : 0;
      const done = ({finished}: {finished: boolean}) => {
        if (!active || !settling || owner !== generation) return;
        settling = false;
        if (finished && commit) setShowList(true);
        else offset.setValue(0);
        setRevealing(false);
      };
      if (reduced.current || distance === target) {
        done({finished: true});
        return;
      }
      Animated.timing(offset, {
        toValue: target,
        duration: Math.min(220, 100 + Math.abs(target - distance) * 0.25),
        easing: Easing.out(Easing.cubic),
        useNativeDriver: true,
      }).start(done);
    }
    const responder = PanResponder.create({
      // PanResponder resets dx on grant. Use the original page coordinate
      // through the entire gesture, including the initial recognition slop.
      onStartShouldSetPanResponderCapture: ({nativeEvent}) => {
        if (!dragging) {
          startX = active && !settling && nativeEvent.touches.length === 1 ? nativeEvent.pageX : null;
        }
        return false;
      },
      onMoveShouldSetPanResponder: ({nativeEvent}, g) => {
        if (nativeEvent.touches.length !== 1) startX = null;
        return startX !== null && shouldTriggerEdgeBackGesture(startX, g.dx, g.dy, active);
      },
      onPanResponderGrant: ({nativeEvent}) => {
        if (!active || startX === null || settling) return;
        dragging = true;
        setRevealing(true);
        track(nativeEvent.pageX);
      },
      onPanResponderStart: ({nativeEvent}) => {
        if (nativeEvent.touches.length !== 1) finish(false);
      },
      onPanResponderMove: ({nativeEvent}) => {
        if (nativeEvent.touches.length !== 1) finish(false);
        else if (dragging) track(nativeEvent.pageX);
      },
      onPanResponderRelease: (_event, g) => finish(shouldCommitEdgeBackGesture(distance, g.vx)),
      onPanResponderTerminate: () => finish(false),
    });
    return {
      panHandlers: responder.panHandlers,
      bind() {
        active = enabled && width > 0;
        return () => {
          generation++;
          active = settling = dragging = false;
          startX = null;
          offset.stopAnimation();
          offset.setValue(0);
        };
      },
    };
  }, [enabled, width, offset, setShowList]);
  useLayoutEffect(() => {
    setRevealing(false);
    return gesture.bind();
  }, [gesture, revision]);
  return {offset, revealing, panHandlers: gesture.panHandlers};
}
