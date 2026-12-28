import {ChildProcess} from 'child_process';
import {startupBudget, startSession} from './appium-startup';
import {alertCapabilities, alertMode, captureStartupCapabilities, headlessCapabilities, sessionConnectionOptions, storeCaptureTimeout} from './capabilities';

// What a session does with an alert has to be the run's explicit choice. The default
// (dismiss) also cancels the APP's own confirmations, which is how a Revoke that "did
// nothing" was nearly reported as a product bug (2026-10-05); manual must leave every
// alert to the test.
describe('alert handling is chosen per run', () => {
  test('manual handles nothing on the test’s behalf', () => {
    const caps = alertCapabilities(alertMode({GTMUX_E2E_ALERTS: 'manual'}));
    expect(caps).not.toHaveProperty('appium:autoDismissAlerts');
    expect(caps).not.toHaveProperty('appium:autoAcceptAlerts');
  });

  test('the default dismisses, and the older accept switch still accepts', () => {
    expect(alertCapabilities(alertMode({}))).toEqual({'appium:autoDismissAlerts': true});
    expect(alertCapabilities(alertMode({GTMUX_E2E_ACCEPT_ALERTS: '1'}))).toEqual({'appium:autoAcceptAlerts': true});
  });

  test('the explicit mode wins over the older switch', () => {
    expect(alertMode({GTMUX_E2E_ALERTS: 'manual', GTMUX_E2E_ACCEPT_ALERTS: '1'})).toBe('manual');
  });

  test('a misspelt mode stops the run instead of falling back to dismiss', () => {
    expect(() => alertMode({GTMUX_E2E_ALERTS: 'manaul'})).toThrow(/manual/);
  });
});

test('headless capture is explicit and local GUI runs keep their behavior', () => {
  expect(headlessCapabilities({})).toEqual({});
  expect(headlessCapabilities({GTMUX_E2E_HEADLESS: '0'})).toEqual({});
  expect(headlessCapabilities({GTMUX_E2E_HEADLESS: '1'})).toEqual({'appium:isHeadless': true});
});

test('only explicit hosted capture separates WDA build and readiness with one bounded connection', () => {
  for (const env of [{}, {GTMUX_E2E_CAPTURE_CI: '0'}, {GTMUX_E2E_HEADLESS: '1'}]) {
    expect(captureStartupCapabilities(env)).toEqual({});
    expect(startupBudget(env)).toBe(60_000);
    expect(sessionConnectionOptions(env)).toEqual({connectionRetryTimeout: 360_000});
  }
  const env = {GTMUX_E2E_CAPTURE_CI: '1'};
  expect(startupBudget(env)).toBe(180_000);
  expect(captureStartupCapabilities(env)).toEqual({
    'appium:usePrebuiltWDA': true,
    'appium:wdaLaunchTimeout': 240_000,
    'appium:wdaStartupRetries': 1,
    'appium:showXcodeLog': true,
  });
  expect(captureStartupCapabilities(env)).not.toHaveProperty('appium:prebuildWDA');
  expect(sessionConnectionOptions(env)).toEqual({connectionRetryTimeout: 900_000, connectionRetryCount: 0});
});

test('only hosted multi-screen store captures receive the longer journey budget', () => {
  expect(storeCaptureTimeout({})).toBe(120_000);
  expect(storeCaptureTimeout({GTMUX_E2E_HEADLESS: '1'})).toBe(120_000);
  expect(storeCaptureTimeout({GTMUX_E2E_CAPTURE_CI: '1'})).toBe(300_000);
});

describe('Appium startup', () => {
  const server = () => Object.assign(new ChildProcess(), {pid: 12345});
  const status = (ready: boolean) => ({ok: true, json: async () => ({value: {ready}})} as Response);
  const originalFetch = global.fetch;

  beforeEach(() => {
    jest.useFakeTimers();
    jest.spyOn(process, 'kill').mockReturnValue(true);
  });
  afterEach(() => {
    jest.useRealTimers();
    jest.restoreAllMocks();
    global.fetch = originalFetch;
  });

  test('waits for a slow hosted server and opens one session', async () => {
    const open = jest.fn(async () => 'session');
    const start = Date.now();
    global.fetch = jest.fn(async () => status(Date.now() > start + 60_000));
    const pending = startSession(server(), jest.fn(), open, startupBudget({GTMUX_E2E_CAPTURE_CI: '1'}));
    await jest.advanceTimersByTimeAsync(60_000);
    expect(open).not.toHaveBeenCalled();
    await jest.advanceTimersByTimeAsync(250);
    await expect(pending).resolves.toBe('session');
    expect(open).toHaveBeenCalledTimes(1);
    expect(process.kill).not.toHaveBeenCalled();
  });

  test('bounds a stalled probe and reclaims the owned process group', async () => {
    const open = jest.fn();
    global.fetch = jest.fn((_url: unknown, init?: RequestInit) => new Promise<Response>((_, reject) => {
      init?.signal?.addEventListener('abort', () => reject(new Error('aborted')));
    }));
    const failed = expect(startSession(server(), jest.fn(), open, 3500)).rejects.toThrow('3500ms');
    await jest.advanceTimersByTimeAsync(3500);
    await failed;
    expect(global.fetch).toHaveBeenCalledTimes(2);
    expect(open).not.toHaveBeenCalled();
    expect(process.kill).toHaveBeenCalledWith(-12345, 'SIGKILL');
  });

  test('stops on early exit and cleans up failed session creation', async () => {
    const dead = Object.assign(server(), {exitCode: 1});
    global.fetch = jest.fn(async () => status(true));
    await expect(startSession(dead, jest.fn(), jest.fn())).rejects.toThrow('exited');
    expect(global.fetch).not.toHaveBeenCalled();
    expect(process.kill).not.toHaveBeenCalled();
    await expect(startSession(server(), jest.fn(), async () => {
      throw new Error('session failed');
    })).rejects.toThrow('session failed');
    expect(process.kill).toHaveBeenCalledWith(-12345, 'SIGKILL');
  });
});
