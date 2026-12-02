import {classifyPosture, UNAVAILABLE_HINGE_STATE} from './posture';
import {canUseDuoDualScreen, duoSplitSidebarGeometry, shouldUseDuoDualScreen, shouldUseDuoTabletop} from './layout';

test('non-foldable devices keep standard sidebar width with zero crease gutter and disable all Duo modes', () => {
  const ipad = classifyPosture({width: 951, height: 669, hinge: UNAVAILABLE_HINGE_STATE});
  expect(duoSplitSidebarGeometry(ipad, 280)).toEqual({
    sidebarWidth: 280,
    gutterWidth: 0,
    alignedToCrease: false,
  });
  expect(canUseDuoDualScreen(ipad, false, false)).toBe(false);
  expect(shouldUseDuoDualScreen(ipad, true, false, false, false)).toBe(false);
  expect(shouldUseDuoTabletop(ipad, false)).toBe(false);
});

test('unfolded flat-landscape Duo aligns sidebar to physical center crease and enables dual-screen only for tmux agents', () => {
  const duoFlat = classifyPosture({
    width: 951,
    height: 669,
    hinge: {available: true, status: 'fullyOpen', angle: Math.PI},
  });
  expect(duoSplitSidebarGeometry(duoFlat, 280)).toEqual({
    sidebarWidth: 468,
    gutterWidth: 16,
    alignedToCrease: true,
  });
  expect(shouldUseDuoDualScreen(duoFlat, true, false, false, false)).toBe(true);
  expect(shouldUseDuoDualScreen(duoFlat, false, false, false, false)).toBe(false);
  expect(shouldUseDuoDualScreen(duoFlat, true, true, false, false)).toBe(false);
  expect(shouldUseDuoDualScreen(duoFlat, true, false, true, false)).toBe(false);
  expect(shouldUseDuoDualScreen(duoFlat, true, false, false, true)).toBe(false);
  expect(shouldUseDuoTabletop(duoFlat, false)).toBe(false);
});

test('half-folded tabletop Duo activates tabletop layout unless fullscreen and leaves sidebar standard', () => {
  const tabletop = classifyPosture({
    width: 951,
    height: 669,
    hinge: {available: true, status: 'partiallyOpen', angle: Math.PI * 0.6},
  });
  expect(duoSplitSidebarGeometry(tabletop, 280)).toEqual({
    sidebarWidth: 280,
    gutterWidth: 0,
    alignedToCrease: false,
  });
  expect(shouldUseDuoDualScreen(tabletop, true, false, false, false)).toBe(false);
  expect(shouldUseDuoTabletop(tabletop, false)).toBe(true);
  expect(shouldUseDuoTabletop(tabletop, true)).toBe(false);
});
