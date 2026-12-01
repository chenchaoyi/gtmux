import {AppState, AppStateStatus} from 'react-native';
import {ApiWatch, DiagBuffer, apiWatch, diagBuffer} from './index';
import {countProblems, describeEntry, diagLines} from './lines';
import {GtmuxClient} from '../api/client';
import {abortAtDeadline} from '../api/requestAbort';

test('PDS-002 ApiWatch exponentially widens quiet window on persistent failures and classifies suspended timeouts as info', async () => {
  // 1. Exponential quiet window: 60s -> 120s -> 240s -> 480s ... capped at 64m.
  let t = 0;
  const buf = new DiagBuffer(null, () => new Date('2026-12-01T15:00:00.000Z'));
  const watch = new ApiWatch(buf, () => t, 60_000);
  const route = 'POST /api/push/register';
  const origin = 'https://offline.example';

  // Simulate an offline server retried every 5 minutes for 4 hours (48 retries).
  for (let i = 0; i < 48; i++) {
    t = i * 5 * 60_000;
    watch.failed(route, {status: 530}, 100, origin);
  }
  const written = buf.entries().filter(e => e.event === 'api.failed');
  // Without exponential quiet window this would write 48 entries; with exponential
  // widening (1m -> 2m -> 4m -> 8m -> 16m -> 32m -> 64m) it stays bounded to <= 10.
  expect(written.length).toBeLessThanOrEqual(10);
  expect(written.some(e => (Number(e.attrs?.repeats) || 0) > 0)).toBe(true);

  // Recovery still emits total failures across all quiet windows.
  t = 48 * 5 * 60_000;
  watch.ok(route, origin);
  const rec = buf.entries().find(e => e.event === 'api.recovered');
  expect(rec?.attrs?.failures).toBe(48);

  // 2. Suspended timeout classification in tfetch + diag lines.
  const origState = AppState.currentState;
  const origFetch = global.fetch;
  let onStateChange: ((s: AppStateStatus) => void) | undefined;
  const subSpy = jest.spyOn(AppState, 'addEventListener').mockImplementation((_ev, fn) => {
    onStateChange = fn as (s: AppStateStatus) => void;
    return {remove: jest.fn()};
  });
  const recordSpy = jest.spyOn(diagBuffer, 'record');
  const watchSpy = jest.spyOn(apiWatch, 'failed');

  try {
    AppState.currentState = 'active';
    const controller = new AbortController();
    global.fetch = jest.fn((_url: any, init?: any) => new Promise((_resolve, reject) => {
      init?.signal?.addEventListener('abort', () => reject(new Error('aborted')));
    })) as any;

    const client = new GtmuxClient('https://tunnel.example/p35047', 'tok');
    const req = client.registerPush('apns-tok', ['waiting'], 'production', controller.signal);
    await Promise.resolve();
    // App moves to background while request is in flight, then deadline fires on resume.
    AppState.currentState = 'background';
    onStateChange?.('background');
    abortAtDeadline(controller, 20_000);
    await expect(req).rejects.toThrow('aborted');

    expect(watchSpy).toHaveBeenCalledWith(
      'POST /p35047/api/push/register',
      expect.objectContaining({reason: 'suspended', timeoutMs: 20_000}),
      expect.any(Number),
      'https://tunnel.example',
    );
    const suspendedEntry = recordSpy.mock.calls
      .map(c => c[0])
      .find(e => e.event === 'api.failed' && e.attrs?.reason === 'suspended');
    expect(suspendedEntry?.level).toBe('info');

    const fullEntry = {ts: '2026-12-01T15:00:00.000Z', component: 'phone' as const, ...suspendedEntry!};
    expect(describeEntry(fullEntry, false).title).toBe('Interrupted while suspended');
    expect(describeEntry(fullEntry, true).title).toBe('应用挂起期间中断');
    expect(diagLines([fullEntry], false)[0].problem).toBe(false);
    expect(countProblems([fullEntry])).toBe(0);
  } finally {
    global.fetch = origFetch;
    AppState.currentState = origState;
    subSpy.mockRestore();
    recordSpy.mockRestore();
    watchSpy.mockRestore();
  }
});
