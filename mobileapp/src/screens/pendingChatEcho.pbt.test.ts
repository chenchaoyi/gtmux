import fc from 'fast-check';
import type {TranscriptTurn} from '../api/client';
import {beginChatEcho, chatEchoRecord, chatEchoRecorded, noteChatEchoReceipt} from './pendingChatEcho';

const NUM_RUNS = Math.max(10, Number(process.env.FAST_CHECK_NUM_RUNS) || 100);
const SEED = process.env.FAST_CHECK_SEED ? Number(process.env.FAST_CHECK_SEED) : undefined;
const fcOpts = SEED !== undefined ? {numRuns: NUM_RUNS, seed: SEED} : {numRuns: NUM_RUNS};

const nonBlankPromptArb = fc
  .string({minLength: 1, maxLength: 32})
  .filter(s => s.trim().length > 0);

const turnArb = fc.record<TranscriptTurn>({
  prompt: nonBlankPromptArb,
  response: fc.string({maxLength: 32}),
  time: fc.constantFrom('', '2026-12-05T00:01:00Z', '2026-12-05T00:02:00Z'),
});

test('PBT-009 optimistic chat echo reconciliation never falsely confirms pre-existing prompts and preserves receipt timers', () => {
  fc.assert(
    fc.property(
      fc.array(turnArb, {maxLength: 12}),
      nonBlankPromptArb,
      fc.array(turnArb, {maxLength: 6}),
      fc.constantFrom('', '2026-12-05T00:01:00Z', '2026-12-05T00:09:00Z'),
      fc.integer({min: 1_700_000_000_000, max: 1_800_000_000_000}),
      (history, sentPrompt, extraUnrelated, newTime, nowMs) => {
        const echo = beginChatEcho('send-1', sentPrompt, history);

        // Pre-existing turns (even containing identical prompts) must never confirm the new send.
        expect(chatEchoRecorded(echo, history)).toBe(false);
        expect(chatEchoRecord(echo, history)).toBe(-1);

        // Appending unrelated turns (strictly distinct prompts) keeps the echo unconfirmed.
        const filteredExtra = extraUnrelated.filter(t => t.prompt.trim() !== sentPrompt.trim());
        expect(chatEchoRecorded(echo, [...history, ...filteredExtra])).toBe(false);

        // Appending a matching turn confirms the echo regardless of interleaved turns.
        const matchingTurn: TranscriptTurn = {prompt: sentPrompt, response: 'done', time: newTime};
        const withMatch = [...history, ...filteredExtra, matchingTurn];
        expect(chatEchoRecorded(echo, withMatch)).toBe(true);
        expect(chatEchoRecord(echo, withMatch)).toBeGreaterThanOrEqual(0);

        // Queued deliveries must never arm the short expiry timer.
        const queuedEcho = beginChatEcho('send-q', sentPrompt, history);
        noteChatEchoReceipt(queuedEcho, 'queued', nowMs);
        expect(queuedEcho.receiptExpiresAt).toBeUndefined();

        // Non-queued ack arms receiptExpiresAt once and repeated acks never extend it.
        noteChatEchoReceipt(echo, 'submitted', nowMs);
        const firstExpiry = echo.receiptExpiresAt;
        expect(firstExpiry).toBe(nowMs + 2500);
        noteChatEchoReceipt(echo, 'submitted', nowMs + 10_000);
        expect(echo.receiptExpiresAt).toBe(firstExpiry);
      },
    ),
    fcOpts,
  );
});
