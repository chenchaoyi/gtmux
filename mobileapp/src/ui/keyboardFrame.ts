import { Dimensions, type KeyboardEvent } from 'react-native';

export type Frame = KeyboardEvent['endCoordinates'];

// A floating keyboard must not lift the entire reader. Sheet bounds and the
// keyboard are both measured in window coordinates, not relative to a parent.
export function keyboardOverlap(frame: Frame | undefined, bottom: number) {
  if (!frame || !isDocked(frame)) return 0;
  return Math.max(0, Math.min(frame.height, bottom - frame.screenY));
}

export function isDocked(frame: Frame) {
  const height = Dimensions.get('window').height;
  return (
    frame.height > 0 &&
    frame.screenY > 0 &&
    frame.screenY < height &&
    frame.screenY + frame.height >= height - 1
  );
}
