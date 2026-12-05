import {NativeModules} from 'react-native';
import {apnsEnv} from './liveActivity';

// apnsEnv maps the native APNS_ENV constant (which mirrors Apple's aps-environment
// value, "development"/"production") to the APNs endpoint contract ("sandbox"/
// "production"). The bug this guards: a Release-configuration DEV build (__DEV__ is
// false) reporting "development" must resolve to SANDBOX, not fall through to
// production — otherwise its sandbox token is routed to the wrong APNs host and
// every backgrounded push / Live Activity update is silently dropped.
describe('apnsEnv', () => {
  const set = (v: unknown) => {
    (NativeModules as {LiveActivityModule?: {apnsEnv?: unknown}}).LiveActivityModule = {apnsEnv: v};
  };

  it("maps Apple's 'development' to sandbox", () => {
    set('development');
    expect(apnsEnv()).toBe('sandbox');
  });

  it('passes through the endpoint contract values', () => {
    set('sandbox');
    expect(apnsEnv()).toBe('sandbox');
    set('production');
    expect(apnsEnv()).toBe('production');
  });

  it('falls back to __DEV__ only when the constant is absent/garbage', () => {
    set(undefined);
    expect(apnsEnv()).toBe(__DEV__ ? 'sandbox' : 'production');
  });
});

// The lock screen shows the server's name as the user named it on this phone. The name is
// a static attribute of the activity, so a rename used to leave the old name until the
// activity ended; a different name now starts it again (the native side replaces it).
describe('a renamed server restarts the activity under its new name', () => {
  it('starts once, updates, and restarts on a new name', () => {
    jest.isolateModules(() => {
      const start = jest.fn().mockResolvedValue('id');
      const update = jest.fn();
      const end = jest.fn();
      // eslint-disable-next-line @typescript-eslint/no-var-requires
      const RN = require('react-native');
      RN.NativeModules.LiveActivityModule = {start, update, end, getPushToken: jest.fn().mockResolvedValue('')};
      RN.Platform.OS = 'ios';
      // eslint-disable-next-line @typescript-eslint/no-var-requires
      const {LiveActivity} = require('./liveActivity');
      LiveActivity.sync(1, 0, 0, 't', 's', [], 0, 'Mac Studio');
      LiveActivity.sync(1, 1, 0, 't', 's', [], 0, 'Mac Studio');
      expect(start).toHaveBeenCalledTimes(1);
      expect(update).toHaveBeenCalledTimes(1);
      LiveActivity.sync(1, 1, 0, 't', 's', [], 0, 'Studio (renamed)');
      expect(start).toHaveBeenCalledTimes(2);
      expect(start.mock.calls[1][6]).toBe('Studio (renamed)');
      LiveActivity.sync(2, 1, 0, 't', 's', [], 0, 'Studio (renamed)');
      expect(update).toHaveBeenCalledTimes(2);
    });
  });
});

describe('SPC-001 LiveActivity.sync dedupes steady-state payloads, bounds field sizes, and backs off on start rejection', () => {
  it('skips duplicate updates, clamps oversized titles, and suppresses immediate retries after start failure', async () => {
    await new Promise<void>((resolve, reject) => {
      jest.isolateModules(async () => {
        try {
          const start = jest.fn().mockResolvedValue('id-1');
          const update = jest.fn();
          const end = jest.fn();
          const RN = require('react-native');
          RN.NativeModules.LiveActivityModule = {start, update, end, getPushToken: jest.fn().mockResolvedValue('')};
          RN.Platform.OS = 'ios';
          const {LiveActivity} = require('./liveActivity');
          const {summarizeActivityTally} = require('../state/activityItems');

          // Oversized waiting title and session name are clamped well below ActivityKit's 4KB ContentState limit.
          const hugeTitle = 'x'.repeat(500);
          const hugeSession = 's'.repeat(300);
          const tally = summarizeActivityTally(
            [
              {
                pane_id: '%1',
                agent: 'Codex',
                session: hugeSession,
                status: 'waiting',
                title: hugeTitle,
              },
            ],
            false,
          );
          expect(tally.waitingTitle.length).toBeLessThanOrEqual(120);
          expect(tally.waitingSession.length).toBeLessThanOrEqual(64);
          expect(tally.items[0].title.length).toBeLessThanOrEqual(96);

          // Identical steady-state payload must not re-fire native M.update.
          LiveActivity.sync(1, 1, 0, tally.waitingTitle, tally.waitingSession, tally.items, 0, 'Mac');
          expect(start).toHaveBeenCalledTimes(1);
          LiveActivity.sync(1, 1, 0, tally.waitingTitle, tally.waitingSession, tally.items, 0, 'Mac');
          expect(update).toHaveBeenCalledTimes(0);
          LiveActivity.sync(2, 1, 0, tally.waitingTitle, tally.waitingSession, tally.items, 0, 'Mac');
          expect(update).toHaveBeenCalledTimes(1);
          LiveActivity.sync(2, 1, 0, tally.waitingTitle, tally.waitingSession, tally.items, 0, 'Mac');
          expect(update).toHaveBeenCalledTimes(1);

          // Rejected start() backs off instead of retrying every 1.5s SSE tick.
          start.mockRejectedValueOnce(new Error('ActivityAuthorizationError'));
          LiveActivity.sync(1, 0, 0, '', '', [], 0, 'Mac2', 'srv-2');
          await Promise.resolve();
          await Promise.resolve();
          expect(start).toHaveBeenCalledTimes(2);
          LiveActivity.sync(1, 0, 0, '', '', [], 0, 'Mac2', 'srv-2');
          expect(start).toHaveBeenCalledTimes(2);
          resolve();
        } catch (err) {
          reject(err);
        }
      });
    });
  });
});

