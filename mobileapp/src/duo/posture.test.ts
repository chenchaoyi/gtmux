import {classifyPosture, DEFAULT_CREASE_GUTTER, normalizeHingeState, UNAVAILABLE_HINGE_STATE} from './posture';

test('non-hinge or unknown hinge state resolves cleanly to posture none', () => {
  expect(normalizeHingeState(null)).toEqual(UNAVAILABLE_HINGE_STATE);
  expect(normalizeHingeState({available: false, status: 'fullyOpen', angle: 3.14})).toEqual(UNAVAILABLE_HINGE_STATE);

  const ordinaryPhone = classifyPosture({width: 393, height: 852, hinge: UNAVAILABLE_HINGE_STATE});
  expect(ordinaryPhone).toMatchObject({
    kind: 'none',
    isFoldable: false,
    creaseAxis: 'none',
    creaseOffset: 0,
    gutterSize: 0,
  });

  const unknownHinge = classifyPosture({
    width: 951,
    height: 669,
    hinge: {available: true, status: 'unknown', angle: null},
  });
  expect(unknownHinge.kind).toBe('none');
  expect(unknownHinge.isFoldable).toBe(false);
});

test('closed foldable device resolves to closed posture without crease split', () => {
  const closed = classifyPosture({
    width: 466,
    height: 678,
    hinge: {available: true, status: 'closed', angle: 0},
  });
  expect(closed).toMatchObject({
    kind: 'closed',
    isFoldable: true,
    creaseAxis: 'none',
    creaseOffset: 0,
    gutterSize: 0,
    angleDeg: 0,
  });
});

test('fullyOpen iPhone Duo inner landscape (951x669) computes vertical center crease and 50/50 halves', () => {
  const landscape = classifyPosture({
    width: 951,
    height: 669,
    hinge: {available: true, status: 'fullyOpen', angle: Math.PI},
  });
  expect(landscape).toMatchObject({
    kind: 'flat-landscape',
    isFoldable: true,
    creaseAxis: 'vertical',
    creaseOffset: 476,
    gutterSize: DEFAULT_CREASE_GUTTER,
    primarySize: 468,
    secondarySize: 467,
    angleDeg: 180,
  });
});

test('fullyOpen portrait (669x951) and partiallyOpen tabletop compute horizontal crease geometry', () => {
  const portrait = classifyPosture({
    width: 669,
    height: 951,
    hinge: {available: true, status: 'fullyOpen', angle: Math.PI},
  });
  expect(portrait).toMatchObject({
    kind: 'flat-portrait',
    isFoldable: true,
    creaseAxis: 'horizontal',
    creaseOffset: 476,
    primarySize: 468,
    secondarySize: 467,
  });

  const tabletop = classifyPosture({
    width: 951,
    height: 669,
    hinge: {available: true, status: 'partiallyOpen', angle: Math.PI * 0.6},
  });
  expect(tabletop).toMatchObject({
    kind: 'tabletop',
    isFoldable: true,
    creaseAxis: 'horizontal',
    creaseOffset: 335,
    primarySize: 327,
    secondarySize: 326,
    angleDeg: 108,
  });
});
