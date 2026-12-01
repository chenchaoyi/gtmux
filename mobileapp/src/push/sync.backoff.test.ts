import {PUSH_RETRY_MAX_MS, PushSyncPolicy, syncServerPush, PushTarget} from './sync';

test('PDS-001 PushSyncPolicy escalates offline backoff up to 6 hours and prefers hydrated working route', async () => {
  const policy = new PushSyncPolicy();
  const intent = 'offline-mac-intent';
  let now = 1_000_000;

  // Backoff escalates past the old 5-minute ceiling smoothly up to 6 hours.
  const expectedDelays = [
    30_000,
    60_000,
    120_000,
    240_000,
    480_000,
    960_000,
    1_920_000,
    3_840_000,
    7_680_000,
    15_360_000,
    PUSH_RETRY_MAX_MS,
    PUSH_RETRY_MAX_MS,
  ];
  for (const expectedDelay of expectedDelays) {
    expect(policy.claim(intent, false, now, true)).toBe(true);
    expect(policy.complete(intent, false, undefined, now)).toBe(true);
    expect(policy.pendingRetryAt).toBe(now + expectedDelay);
    // Still blocked 1ms before the backoff window elapses.
    expect(policy.claim(intent, false, now + expectedDelay - 1, true)).toBe(false);
    now += expectedDelay;
  }

  // Persisted preferredUrl survives fresh policy construction and intent initialization.
  const hydrated = new PushSyncPolicy('https://tunnel.example/p35047');
  expect(hydrated.claim('fresh-intent', false, 1000, true)).toBe(true);
  expect(hydrated.preferredUrl).toBe('https://tunnel.example/p35047');

  const attempted: string[] = [];
  const factory = (url: string): PushTarget => ({
    registerPush: async () => {
      attempted.push(url);
      return url === 'https://tunnel.example/p35047';
    },
    unregisterPush: async () => false,
  });
  const ok = await syncServerPush(
    {
      url: 'https://dead-cf.example',
      alts: ['https://tunnel.example/p35047'],
      token: 'tok',
      name: 'Mac',
    },
    'apns-tok',
    true,
    ['waiting'],
    'production',
    factory,
    {preferredUrl: hydrated.preferredUrl},
  );
  expect(ok).toBe(true);
  // Dead primary URL is never probed when hydrated working route answers first.
  expect(attempted).toEqual(['https://tunnel.example/p35047']);
});
