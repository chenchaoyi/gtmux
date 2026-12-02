// Pure foldable posture and crease-geometry classifier isolated under src/duo/.
// Ordinary phones, iPads, and Android devices without a live hinge resolve to
// posture kind 'none' so shared layouts never branch on device names.

export type HingeStatus = 'unknown' | 'closed' | 'partiallyOpen' | 'fullyOpen';

export interface HingeState {
  available: boolean;
  status: HingeStatus;
  /** Hinge angle in radians from UIHinge.angle, or null when unavailable. */
  angle: number | null;
}

export type DuoPostureKind = 'none' | 'closed' | 'flat-landscape' | 'flat-portrait' | 'tabletop';
export type CreaseAxis = 'none' | 'vertical' | 'horizontal';

export interface DevicePosture {
  kind: DuoPostureKind;
  isFoldable: boolean;
  creaseAxis: CreaseAxis;
  /** Physical crease midpoint along the split axis in logical points. */
  creaseOffset: number;
  /** Safe clearance across the center crease so controls never straddle the fold. */
  gutterSize: number;
  /** Usable primary pane size (left in vertical crease, top in horizontal crease). */
  primarySize: number;
  /** Usable secondary pane size (right in vertical crease, bottom in horizontal crease). */
  secondarySize: number;
  /** Hinge angle converted to degrees for diagnostics/UI, or null. */
  angleDeg: number | null;
  width: number;
  height: number;
}

export const DEFAULT_CREASE_GUTTER = 16;

export const UNAVAILABLE_HINGE_STATE: HingeState = Object.freeze({
  available: false,
  status: 'unknown',
  angle: null,
});

const VALID_STATUSES: ReadonlySet<string> = new Set(['unknown', 'closed', 'partiallyOpen', 'fullyOpen']);

export function normalizeHingeState(raw: unknown): HingeState {
  if (!raw || typeof raw !== 'object') return UNAVAILABLE_HINGE_STATE;
  const candidate = raw as {available?: unknown; status?: unknown; angle?: unknown};
  const available = candidate.available === true;
  if (!available) return UNAVAILABLE_HINGE_STATE;
  const status: HingeStatus = typeof candidate.status === 'string' && VALID_STATUSES.has(candidate.status)
    ? (candidate.status as HingeStatus)
    : 'unknown';
  const angle = typeof candidate.angle === 'number' && Number.isFinite(candidate.angle)
    ? candidate.angle
    : null;
  return {available: true, status, angle};
}

function toDegrees(radians: number | null): number | null {
  if (radians === null || !Number.isFinite(radians)) return null;
  return Math.round((radians * 180) / Math.PI);
}

function splitAlong(total: number, gutterSize: number) {
  const safeTotal = Number.isFinite(total) && total > 0 ? total : 0;
  const creaseOffset = Math.round(safeTotal / 2);
  const halfGutter = gutterSize / 2;
  const primarySize = Math.max(0, Math.floor(creaseOffset - halfGutter));
  const secondarySize = Math.max(0, Math.floor(safeTotal - creaseOffset - halfGutter));
  return {creaseOffset, primarySize, secondarySize};
}

export function classifyPosture({
  width,
  height,
  hinge,
  gutterSize = DEFAULT_CREASE_GUTTER,
}: {
  width: number;
  height: number;
  hinge: HingeState;
  gutterSize?: number;
}): DevicePosture {
  const w = Number.isFinite(width) && width > 0 ? width : 0;
  const h = Number.isFinite(height) && height > 0 ? height : 0;
  const angleDeg = toDegrees(hinge.angle);

  if (!hinge.available || hinge.status === 'unknown') {
    return {
      kind: 'none',
      isFoldable: false,
      creaseAxis: 'none',
      creaseOffset: 0,
      gutterSize: 0,
      primarySize: 0,
      secondarySize: 0,
      angleDeg,
      width: w,
      height: h,
    };
  }

  if (hinge.status === 'closed') {
    return {
      kind: 'closed',
      isFoldable: true,
      creaseAxis: 'none',
      creaseOffset: 0,
      gutterSize: 0,
      primarySize: 0,
      secondarySize: 0,
      angleDeg,
      width: w,
      height: h,
    };
  }

  if (hinge.status === 'partiallyOpen') {
    const split = splitAlong(h, gutterSize);
    return {
      kind: 'tabletop',
      isFoldable: true,
      creaseAxis: 'horizontal',
      creaseOffset: split.creaseOffset,
      gutterSize,
      primarySize: split.primarySize,
      secondarySize: split.secondarySize,
      angleDeg,
      width: w,
      height: h,
    };
  }

  // hinge.status === 'fullyOpen'
  if (w >= h) {
    const split = splitAlong(w, gutterSize);
    return {
      kind: 'flat-landscape',
      isFoldable: true,
      creaseAxis: 'vertical',
      creaseOffset: split.creaseOffset,
      gutterSize,
      primarySize: split.primarySize,
      secondarySize: split.secondarySize,
      angleDeg,
      width: w,
      height: h,
    };
  }

  const split = splitAlong(h, gutterSize);
  return {
    kind: 'flat-portrait',
    isFoldable: true,
    creaseAxis: 'horizontal',
    creaseOffset: split.creaseOffset,
    gutterSize,
    primarySize: split.primarySize,
    secondarySize: split.secondarySize,
    angleDeg,
    width: w,
    height: h,
  };
}
