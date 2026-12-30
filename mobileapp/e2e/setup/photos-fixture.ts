// The dedicated portrait simulator is seeded with the tinted icon as its newest
// photo. Photos can inset its three-column grid on wider phones.
export const sampleWidth = 120;
const tile = sampleWidth / 3;

export function fixtureRow(screen: Uint8Array, icon: Uint8Array): number | null {
  if (icon.length !== tile * tile || screen.length % sampleWidth) return null;
  let best = 12; // Mean grayscale error below 11 on standard and inset Photos captures.
  let row: number | null = null;
  for (let inset = 0; inset <= 4; inset++) {
    const size = Math.round((sampleWidth - 2 * inset) / 3);
    const source = Array.from({length: size}, (_, i) => Math.floor((i + 0.5) * tile / size));
    for (let y = 0; y + size <= screen.length / sampleWidth; y++) {
      let error = 0;
      for (let j = 0; j < size; j++) {
        const start = (y + j) * sampleWidth + inset;
        for (let x = 0; x < size; x++) {
          error += Math.abs(screen[start + x] - icon[source[j] * tile + source[x]]);
        }
      }
      const mean = error / (size * size);
      if (mean < best) {
        best = mean;
        row = y + size / 2;
      }
    }
  }
  return row;
}

// Only the enabled system checkmark has a solid blue surround in the
// rightmost sixth of the toolbar. A gray or absent button is never tapped.
export function confirmationPoint(rgb: Uint8Array): {x: number; y: number} | null {
  let count = 0, sumX = 0, sumY = 0;
  if (rgb.length % (3 * sampleWidth)) return null;
  // Duo stacks its controls down the side instead of across the top.
  const height = rgb.length / (3 * sampleWidth);
  const top = height < sampleWidth * 1.65 ? 52 : 16;
  for (let y = top; y < Math.min(top + 28, height); y++) {
    for (let x = 100; x < sampleWidth; x++) {
      const i = 3 * (y * sampleWidth + x);
      if (rgb[i + 2] > 175 && rgb[i + 2] - rgb[i] > 100 && rgb[i + 2] - rgb[i + 1] > 40) {
        count++;
        sumX += x;
        sumY += y;
      }
    }
  }
  return count >= 55 ? {x: sumX / count + 0.5, y: sumY / count + 0.5} : null;
}
