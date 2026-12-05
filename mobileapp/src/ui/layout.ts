// Layout breakpoints (MOBILE §5). One place to answer "can this canvas hold two
import {useWindowDimensions} from './windowMetrics';
// columns?", because the answer was being spelled out as `width >= 768` in three files
// and they must never disagree about what device they are on.

export const splitMinWidth = 768;

/**
 * splitMinHeight is the half of the test that was missing.
 *
 * A modern iPhone in LANDSCAPE is 852-932pt wide — comfortably past the width
 * breakpoint — and 393-430pt tall. Width alone therefore handed a phone the iPad's
 * sidebar-plus-detail layout on a canvas barely taller than the keyboard, which is the
 * inverse of the rule §5 opens with: an iPad is not a big phone, and a phone in landscape
 * is not a small iPad. 600 clears every iPad orientation (the shortest is 768pt) and no
 * phone in either.
 */
export const splitMinHeight = 600;

/** isSplitCanvas reports whether the window can carry the two-column layout. */
export function isSplitCanvas(width: number, height: number): boolean {
  return width >= splitMinWidth && height >= splitMinHeight;
}

/**
 * The two shells (MOBILE §5, change ipad-universal-app). `regular` is a sidebar beside a
 * main pane; `compact` is the phone's stack. This is the ONLY place a layout decision is
 * made from the window: screens receive the class (or a prop derived from it) and never
 * read the window size to pick a layout themselves — `shellDrift.test.ts` enforces it.
 */
export type SizeClass = 'regular' | 'compact';

export function sizeClassFor(width: number, height: number): SizeClass {
  return isSplitCanvas(width, height) ? 'regular' : 'compact';
}

export function useSizeClass(): SizeClass {
  const {width, height} = useWindowDimensions();
  return sizeClassFor(width, height);
}

/**
 * Ordinary single-screen phones stay on NativeStackNavigator so native iOS interactive
 * edge-swipe back and push transitions work natively. iPads, regular canvases, and
 * foldable hinge devices host selections inline in SplitShell to keep readers mounted
 * across compact <-> regular resizes and fold transitions.
 */
export function shouldUseInlineSplitShell(input: {
  sizeClass: SizeClass;
  isPad: boolean;
  hingeAvailable: boolean;
}): boolean {
  return input.sizeClass === 'regular' || input.isPad || input.hingeAvailable;
}

/** The sidebar's width on the regular shell: 300 on a wide window, 280 under 1000. */
export const sidebarWidth = (windowWidth: number): number => (windowWidth >= 1000 ? 300 : 280);

export const HQ_INSPECTOR_WIDTH = 360;
const HQ_CONSOLE_MIN_WIDTH = 440;

/** A regular shell can still have a narrow main pane, especially in portrait. */
export function hqInspectorFits(windowWidth: number, sidebarHidden = false): boolean {
  const mainWidth = windowWidth - (sidebarHidden ? 0 : sidebarWidth(windowWidth));
  return mainWidth >= HQ_CONSOLE_MIN_WIDTH + HQ_INSPECTOR_WIDTH;
}

/**
 * The reading width for chat, the HQ console and settings on the regular shell: text
 * wider than this is harder to read, not easier. The terminal never caps (more columns
 * is the point of the big screen).
 */
export const READING_WIDTH = 760;

/** Trace uses its measured tool canvas, including split windows and large text. */
export function traceSplitFits(contentWidth: number, fontScale: number): boolean {
  return contentWidth >= 820 && fontScale < 1.6;
}
export function useTraceSplit(contentWidth: number): boolean {
  return traceSplitFits(contentWidth, useWindowDimensions().fontScale);
}
