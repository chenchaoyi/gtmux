import type {NativeStackNavigationOptions} from '@react-navigation/native-stack';

// Keep the edge gesture everywhere. Only session routes opt into content pop.
export const APP_STACK_OPTIONS: NativeStackNavigationOptions = {
  headerShown: false,
  fullScreenGestureEnabled: false,
};

export function sessionStackOptions(os: string, version: string | number): NativeStackNavigationOptions {
  // UIKit's content pop on iOS 26+ yields to horizontal scroll views. Earlier
  // versions emulate it with a competing pan. Leave gestureEnabled to ImageMarkup.
  return {fullScreenGestureEnabled: os === 'ios' && parseInt(String(version), 10) >= 26};
}
