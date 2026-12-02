// Pure foldable layout helpers isolated inside src/duo/.
// Non-foldable devices (posture.kind === 'none') always fall through to standard layout rules.

import {DevicePosture} from './posture';

export interface SplitSidebarGeometry {
  sidebarWidth: number;
  gutterWidth: number;
  alignedToCrease: boolean;
}

/**
 * On an unfolded landscape foldable (e.g. iPhone Duo 951x669 pt), align the sidebar
 * seam to the physical center crease with a safe gutter so cards and dividers never
 * straddle the hinge. Ordinary devices return their standard sidebar width unchanged.
 */
export function duoSplitSidebarGeometry(
  posture: DevicePosture,
  standardSidebarWidth: number,
  leftInset = 0,
): SplitSidebarGeometry {
  if (posture.kind === 'flat-landscape' && posture.creaseAxis === 'vertical' && posture.primarySize >= 260) {
    const safeLeft = Number.isFinite(leftInset) && leftInset > 0 ? leftInset : 0;
    const adjusted = Math.max(0, posture.primarySize - safeLeft);
    if (adjusted >= 220) {
      return {
        sidebarWidth: adjusted,
        gutterWidth: posture.gutterSize,
        alignedToCrease: true,
      };
    }
  }
  return {
    sidebarWidth: standardSidebarWidth,
    gutterWidth: 0,
    alignedToCrease: false,
  };
}

/**
 * Dual-screen Chat + Terminal workbench is available on unfolded landscape foldables
 * for tmux agent sessions (plain panes have no chat transcript; native sessions have no terminal).
 */
export function canUseDuoDualScreen(
  posture: DevicePosture,
  isPlainPane: boolean,
  isNative: boolean,
): boolean {
  return posture.kind === 'flat-landscape' && !isPlainPane && !isNative;
}

export function shouldUseDuoDualScreen(
  posture: DevicePosture,
  userEnabled: boolean,
  isPlainPane: boolean,
  isNative: boolean,
  fullscreen: boolean,
): boolean {
  return !fullscreen && userEnabled && canUseDuoDualScreen(posture, isPlainPane, isNative);
}

/**
 * Half-folded tabletop flex layout activates automatically when UIHinge reports
 * partiallyOpen and the reader is not in immersive fullscreen mode.
 */
export function shouldUseDuoTabletop(posture: DevicePosture, fullscreen: boolean): boolean {
  return !fullscreen && posture.kind === 'tabletop' && posture.creaseAxis === 'horizontal';
}
