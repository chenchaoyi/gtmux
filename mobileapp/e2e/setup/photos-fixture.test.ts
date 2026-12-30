import {confirmationPoint, fixtureRow, sampleWidth} from './photos-fixture';

test('IPDIS-005 seeded thumbnail moves with the privacy banner and unrelated content never matches', () => {
  const icon = Uint8Array.from({length: 1600}, (_, i) => i % 200);
  const screen = new Uint8Array(sampleWidth * 260).fill(240);
  expect(fixtureRow(screen, icon)).toBeNull();
  for (const top of [42, 90]) {
    screen.fill(240);
    for (let j = 0; j < 40; j++) screen.set(icon.slice(j * 40, j * 40 + 40), (top + j) * sampleWidth);
    expect(fixtureRow(screen, icon)).toBe(top + 20);
    expect(fixtureRow(screen, new Uint8Array(1600))).toBeNull();
  }
  const duo = new Uint8Array(sampleWidth * 175).fill(240);
  for (let y = 0; y < 39; y++) {
    for (let x = 0; x < 39; x++) {
      duo[(63 + y) * sampleWidth + 2 + x] = icon[Math.round(y * 39 / 38) * 40 + Math.round(x * 39 / 38)];
    }
  }
  expect(fixtureRow(duo, icon)).toBe(82.5);
  for (const [pixels, cx, cy] of [[screen.length, 109, 30], [duo.length, 107, 67]]) {
    const rgb = new Uint8Array(pixels * 3).fill(210);
    expect(confirmationPoint(rgb)).toBeNull();
    for (let y = cy - 5; y < cy + 5; y++) {
      for (let x = cx - 5; x < cx + 5; x++) rgb.set([0, 120, 255], 3 * (y * sampleWidth + x));
    }
    expect(confirmationPoint(rgb)).toEqual({x: cx, y: cy});
  }
});
