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
  const rgb = new Uint8Array(screen.length * 3).fill(210);
  expect(confirmationPoint(rgb)).toBeNull();
  for (let y = 25; y < 35; y++) {
    for (let x = 104; x < 114; x++) rgb.set([0, 120, 255], 3 * (y * sampleWidth + x));
  }
  expect(confirmationPoint(rgb)).toEqual({x: 109, y: 30});
});
