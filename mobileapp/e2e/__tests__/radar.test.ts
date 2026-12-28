import {getDriver} from '../setup/driver';
import {screenshot, captureOnFailure} from '../setup/screenshot';
import {launchWithFlags, openFirstAgentDetail, readDebugLog} from '../setup/app';
import {TestIds} from '../../src/constants/testIds';
import {startFake, Fake} from '../fake-serve/server';

/**
 * Deeper UI-scenario test, powered by the launch-arg debug layer
 * (src/debug + native DebugSettings), against the in-process fake serve — never a real
 * machine's serve and its panes.
 *
 * It launches with GTMUX_DEBUG_PAIR_* (auto-pair, skip the manual pairing
 * screen), GTMUX_DEBUG_NO_PUSH (no permission prompt over the UI), and
 * GTMUX_DEBUG_LOG_NET (record every API call). It drives radar → a pane's
 * Detail, then asserts on the recorded NETWORK log — exercising the UI and its
 * underlying calls together, the way a user scenario would. The assertion that no call
 * failed is what made the fake grow `/api/addresses`: the app asks it on every
 * connection, and the fake used to answer 404.
 */
let fake: Fake;
beforeAll(async () => {
  fake = await startFake({inputCatalog: true});
});
afterAll(async () => {
  await fake?.close();
});

describe('radar (debug-driven)', () => {
  it('auto-pairs, opens a pane, and the network calls are recorded', async () => {
    const driver = getDriver();
    await launchWithFlags({
      GTMUX_DEBUG_PAIR_URL: fake.url,
      GTMUX_DEBUG_PAIR_TOKEN: fake.token,
      GTMUX_DEBUG_NO_PUSH: '1',
      GTMUX_DEBUG_LOG_NET: '1',
    });

    // 1. Auto-pair lands straight on the radar.
    const radar = driver.$(`~${TestIds.radar.screen}`);
    try {
      await radar.waitForDisplayed({timeout: 25_000});
    } catch (err) {
      return captureOnFailure('no-radar', err);
    }
    await screenshot('radar');

    // 2. Open the first agent row → Detail (retry-wrapped against SSE re-renders).
    if (!(await openFirstAgentDetail())) {
      return captureOnFailure('no-detail', new Error('could not reach Detail after retries'));
    }
    const back = driver.$(`~${TestIds.detail.back}`);
    await screenshot('detail');

    // 3. Back to the radar.
    await back.click();
    await radar.waitForDisplayed({timeout: 10_000});

    // 4. Assert the UNDERLYING network calls happened (debug log written by the
    //    app to Documents/gtmux-debug.jsonl, read back via simctl). This is the
    //    "deeper" check: the UI flow drove real /api/agents + /api/pane calls.
    const log = readDebugLog();
    const net = log.filter(e => e.event === 'net');
    const paths = net.map(e => String(e.path));
    expect(paths.some(p => p.startsWith('/api/agents'))).toBe(true);
    expect(paths.some(p => p.startsWith('/api/pane'))).toBe(true);
    expect(net.some(e => String(e.path).startsWith('/api/input-capabilities?') && e.status === 200)).toBe(true);
    // None should be a client/server error — EXCEPT tolerated version skew: the
    // app probes optional endpoints that an older live serve may not have yet
    // (e.g. /api/awake shipped after 0.43.x; the client maps its 404 to "no
    // server-mode chip" and moves on). A 404 there is graceful degradation, not
    // a defect — while a 404 on a core surface (/api/agents, /api/pane) or any
    // 5xx must still fail the test.
    const versionSkewOk = (e: Record<string, unknown>) =>
      e.status === 404 && String(e.path).startsWith('/api/awake');
    const bad = net.filter(
      e => typeof e.status === 'number' && (e.status as number) >= 400 && !versionSkewOk(e),
    );
    if (bad.length) {
      // eslint-disable-next-line no-console
      console.error('[radar] non-2xx API calls:', JSON.stringify(bad));
    }
    expect(bad).toHaveLength(0);
  });
});
