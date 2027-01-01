'use strict';

// Android's input tap gives DOWN and UP the same event time even on a busy host.
async function tapRow(row, driver, adb) {
  await row.waitForDisplayed({timeout: 15000});
  const {x, y, width, height} = await driver.getElementRect(await row.elementId);
  if (![x, y, width, height].every(Number.isSafeInteger) ||
      x < 0 || y < 0 || width < 1 || height < 1) {
    throw new Error('Invalid session row bounds');
  }
  return adb('shell', 'input', 'tap', String(x + Math.floor(width / 2)), String(y + Math.floor(height / 2)));
}

module.exports = {tapRow};
