const {tapRow} = require('./rowTap.cjs');

test('AJR002 taps the displayed session row once and propagates errors', async () => {
  const row = {
    waitForDisplayed: jest.fn(),
    elementId: 'session',
  };
  const driver = {
    getElementRect: jest.fn().mockResolvedValue({x: 13, y: 80, width: 101, height: 37}),
  };
  const adb = jest.fn();
  await tapRow(row, driver, adb);
  expect(row.waitForDisplayed).toHaveBeenCalledTimes(1);
  expect(driver.getElementRect).toHaveBeenCalledWith('session');
  expect(adb.mock.calls).toEqual([['shell', 'input', 'tap', '63', '98']]);

  adb.mockClear();
  driver.getElementRect.mockResolvedValueOnce({x: 0, y: 1, width: 0, height: 27});
  await expect(tapRow(row, driver, adb)).rejects.toThrow(/bounds/);
  driver.getElementRect.mockResolvedValueOnce({x: NaN, y: 1, width: 27, height: 14});
  await expect(tapRow(row, driver, adb)).rejects.toThrow(/bounds/);
  row.waitForDisplayed.mockRejectedValueOnce(new Error('row hidden'));
  await expect(tapRow(row, driver, adb)).rejects.toThrow('row hidden');
  expect(adb).not.toHaveBeenCalled();

  adb.mockImplementation(() => { throw new Error('device disconnected'); });
  await expect(tapRow(row, driver, adb)).rejects.toThrow('device disconnected');
  expect(adb).toHaveBeenCalledTimes(1);
});
