// The dedicated portrait simulator is seeded with the tinted icon as its newest
// photo. Normalize the three-column Photos grid to 40 pixels per thumbnail.
export const sampleWidth = 120;
const tile = sampleWidth / 3;

export function fixtureRow(screen: Uint8Array, icon: Uint8Array): number | null {
  if (icon.length !== tile * tile || screen.length % sampleWidth) return null;
  let best = 12; // Mean grayscale error on the 26.5 and 27.2 captures was below 7.
  let row: number | null = null;
  for (let y = 0; y + tile <= screen.length / sampleWidth; y++) {
    let error = 0;
    for (let j = 0; j < tile; j++) {
      for (let x = 0; x < tile; x++) {
        error += Math.abs(screen[(y + j) * sampleWidth + x] - icon[j * tile + x]);
      }
    }
    const mean = error / icon.length;
    if (mean < best) {
      best = mean;
      row = y + tile / 2;
    }
  }
  return row;
}

// Only the enabled system checkmark has a solid blue surround in the
// rightmost sixth of the toolbar. A gray or absent button is never tapped.
export function confirmationPoint(rgb: Uint8Array): {x: number; y: number} | null {
  let count = 0, sumX = 0, sumY = 0;
  for (let y = 16; y < 44; y++) {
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
