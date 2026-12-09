import fc from 'fast-check';
import {TranscriptTurn} from '../api/client';
import {mergeHistory} from './model';

const generated = require('../../../internal/server/web/trace-model.js') as {
  mergeHistory: typeof mergeHistory;
};

const NUM_RUNS = Math.max(10, Number(process.env.FAST_CHECK_NUM_RUNS) || 100);
const SEED = process.env.FAST_CHECK_SEED ? Number(process.env.FAST_CHECK_SEED) : undefined;
const fcOpts = SEED !== undefined ? {numRuns: NUM_RUNS, seed: SEED} : {numRuns: NUM_RUNS};

function makeTurn(ordinal: number, opts?: {session?: string; recordPrefix?: string; response?: string; prompt?: string}): TranscriptTurn {
  const session = opts?.session ?? 'session-a';
  const prefix = opts?.recordPrefix ?? 'rec';
  return {
    session_id: session,
    record_id: `${prefix}:${ordinal}`,
    turn_ordinal: ordinal,
    time: `2026-11-01T00:00:${String(ordinal % 60).padStart(2, '0')}Z`,
    prompt: opts?.prompt ?? `prompt ${ordinal}`,
    response: opts?.response ?? `reply ${ordinal}`,
  };
}

function assertNoDuplicateRecords(turns: TranscriptTurn[]): void {
  const ids = turns.map(t => `${t.session_id ?? ''}:${t.record_id ?? ''}:${t.turn_ordinal ?? ''}`);
  expect(new Set(ids).size).toBe(ids.length);
}

test('PBT-023 mergeHistory prevents duplicate turns, prevents stale-poll truncation, and detects gaps accurately', () => {
  // Property (a): sliding windows, wider windows, stale polls, and true gaps over a monotonic session.
  fc.assert(
    fc.property(
      fc.integer({min: 2, max: 16}),
      fc.integer({min: 0, max: 15}),
      fc.integer({min: 0, max: 15}),
      fc.integer({min: 0, max: 15}),
      fc.integer({min: 0, max: 15}),
      (total, rawA, rawB, rawC, rawD) => {
        const a = Math.min(rawA, rawB) % total;
        const b = Math.max(rawA, rawB) % total;
        const heldStart = Math.min(a, b);
        const heldEnd = Math.max(a, b);
        const c = Math.min(rawC, rawD) % total;
        const d = Math.max(rawC, rawD) % total;
        const latestStart = Math.min(c, d);
        const latestEnd = Math.max(c, d);

        const canonical = Array.from({length: total}, (_, i) => makeTurn(i + 1));
        const held = canonical.slice(heldStart, heldEnd + 1);
        const latest = canonical.slice(latestStart, latestEnd + 1).map(t => ({...t, response: `${t.response}-stream`}));

        const res = mergeHistory(held, latest);
        expect(generated.mergeHistory(held, latest)).toEqual(res);
        assertNoDuplicateRecords(res.turns);

        if (latestEnd < heldStart || latestStart > heldEnd + 1) {
          // Disjoint non-adjacent window: must report gap and retain held untouched.
          expect(res.gap).toBe(true);
          expect(res.turns).toEqual(held);
        } else if (latestEnd < heldEnd) {
          // Stale poll ending strictly before held's tail: never silently truncate held.
          expect(res.gap).toBe(false);
          expect(res.turns).toEqual(held);
        } else if (latestStart >= heldStart) {
          // Overlapping or adjacent forward advance.
          expect(res.gap).toBe(false);
          const expectedOrdinals = Array.from(
            {length: latestEnd - heldStart + 1},
            (_, i) => heldStart + i + 1,
          );
          expect(res.turns.map(t => t.turn_ordinal)).toEqual(expectedOrdinals);
          // Latest streaming responses must apply to the overlapped/new tail.
          expect(res.turns[res.turns.length - 1].response).toContain('-stream');
        } else {
          // Wider window starting earlier than held[0] and reaching at least held's tail.
          expect(res.gap).toBe(false);
          const expectedOrdinals = Array.from(
            {length: latestEnd - latestStart + 1},
            (_, i) => latestStart + i + 1,
          );
          expect(res.turns.map(t => t.turn_ordinal)).toEqual(expectedOrdinals);
        }
      },
    ),
    fcOpts,
  );

  // Property (b): arbitrary middle-turn matches with foreign prefixes or mid-overlap divergence
  // must NEVER duplicate earlier turns or silently join diverged history.
  fc.assert(
    fc.property(
      fc.integer({min: 3, max: 12}),
      fc.integer({min: 1, max: 11}),
      (n, rawMid) => {
        const held = Array.from({length: n}, (_, i) => makeTurn(i + 1));
        const mid = 1 + (rawMid % (n - 1));

        // Foreign prefix before an overlapping middle turn.
        const foreignPrefix = [
          makeTurn(999, {recordPrefix: 'foreign'}),
          ...held.slice(mid),
          makeTurn(n + 1),
        ];
        const resForeign = mergeHistory(held, foreignPrefix);
        expect(resForeign).toEqual({turns: held, gap: true});
        expect(generated.mergeHistory(held, foreignPrefix)).toEqual(resForeign);
        assertNoDuplicateRecords(resForeign.turns);

        // Mid-overlap divergence: latest[0] matches held[mid - 1], but the next turn diverges.
        const diverged = [
          held[mid - 1],
          makeTurn(mid + 1, {recordPrefix: 'forked'}),
          makeTurn(n + 1),
        ];
        const resDiverged = mergeHistory(held, diverged);
        expect(resDiverged).toEqual({turns: held, gap: true});
        expect(generated.mergeHistory(held, diverged)).toEqual(resDiverged);
        assertNoDuplicateRecords(resDiverged.turns);

        // Cross-session adjacent ordinal must still report a gap.
        const otherSession = [makeTurn(n + 1, {session: 'session-b'})];
        const resOther = mergeHistory(held, otherSession);
        expect(resOther).toEqual({turns: held, gap: true});
        expect(generated.mergeHistory(held, otherSession)).toEqual(resOther);
      },
    ),
    fcOpts,
  );
});
