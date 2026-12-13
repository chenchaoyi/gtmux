import {GtmuxClient} from './client';
import {toAgent} from './types';

describe('review flag API client and decoding', () => {
  const origFetch = global.fetch;

  afterEach(() => {
    global.fetch = origFetch;
    jest.restoreAllMocks();
  });

  test('toAgent decodes review flag fields and defaults cleanly when absent', () => {
    const flagged = toAgent({
      pane_id: '%12',
      agent: 'Claude Code',
      status: 'idle',
      needs_review: true,
      review_source: 'manual',
      review_at: 1700001234,
    });
    expect(flagged.needs_review).toBe(true);
    expect(flagged.review_source).toBe('manual');
    expect(flagged.review_at).toBe(1700001234);

    const legacy = toAgent({pane_id: '%13', agent: 'Codex', status: 'idle'});
    expect(legacy.needs_review).toBeUndefined();
    expect(legacy.review_source).toBeUndefined();
    expect(legacy.review_at).toBeUndefined();
  });

  test('setReviewFlag posts JSON payload and handles 200, legacy 404/405, and network errors cleanly', async () => {
    const calls: Array<{url: string; init: RequestInit}> = [];
    const client = new GtmuxClient('https://mac.example', 'tok123');

    const headers = {get: () => null};
    global.fetch = jest.fn(async (url: any, init: any) => {
      calls.push({url: String(url), init});
      return {ok: true, status: 200, headers} as any;
    });
    expect(await client.setReviewFlag('%12', 'auto_clear')).toBe(true);
    expect(calls[0].url).toBe('https://mac.example/api/review-flag');
    expect(calls[0].init.method).toBe('POST');
    expect(JSON.parse(String(calls[0].init.body))).toEqual({pane: '%12', action: 'auto_clear'});

    expect(await client.setReviewFlag(null, 'clear_all')).toBe(true);
    expect(JSON.parse(String(calls[1].init.body))).toEqual({action: 'clear_all'});

    // Legacy servers without /api/review-flag return 404 or 405 cleanly without throwing.
    global.fetch = jest.fn(async () => ({ok: false, status: 404, headers} as any));
    expect(await client.setReviewFlag('%12', 'auto_clear')).toBe(false);

    global.fetch = jest.fn(async () => ({ok: false, status: 405, headers} as any));
    expect(await client.setReviewFlag('%12', 'mark')).toBe(false);

    // Network failure resolves false cleanly.
    global.fetch = jest.fn(async () => {
      throw new Error('offline');
    });
    expect(await client.setReviewFlag('%12', 'clear')).toBe(false);
  });
});
