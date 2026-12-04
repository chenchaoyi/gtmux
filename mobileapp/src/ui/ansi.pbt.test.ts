import fc from 'fast-check';
import type {Agent} from '../api/types';
import {parseAnsi} from './ansi';
import {summarizeActivityTally} from '../state/activityItems';

const NUM_RUNS = Math.max(10, Number(process.env.FAST_CHECK_NUM_RUNS) || 100);
const SEED = process.env.FAST_CHECK_SEED ? Number(process.env.FAST_CHECK_SEED) : undefined;
const fcOpts = SEED !== undefined ? {numRuns: NUM_RUNS, seed: SEED} : {numRuns: NUM_RUNS};

const ESC = '\x1b';

const printableArb = fc
  .array(fc.constantFrom(...'abcdefghijklmnopqrstuvwxyz0123456789 _-./:中文测试'.split('')), {minLength: 0, maxLength: 24})
  .map(chars => chars.join(''));

const sgrArb = fc.constantFrom(
  `${ESC}[0m`,
  `${ESC}[1m`,
  `${ESC}[2m`,
  `${ESC}[31m`,
  `${ESC}[38;5;196m`,
  `${ESC}[38;2;10;20;30m`,
  `${ESC}[48;5;236m`,
  `${ESC}[22m`,
);

test('PBT-010 parseAnsi strips escape sequences while preserving printable text and summarizeActivityTally bounds Live Activity payload sizes', () => {
  // Property A: parseAnsi safety, zero residual ESC sequences, and exact printable preservation.
  fc.assert(
    fc.property(
      fc.array(fc.tuple(sgrArb, printableArb), {minLength: 1, maxLength: 10}),
      fc.boolean(),
      (chunks, wantBg) => {
        const input = chunks.map(([sgr, txt]) => `${sgr}${txt}`).join('');
        const expectedText = chunks.map(([, txt]) => txt).join('');
        const lines = parseAnsi(input, {bg: wantBg});
        const joined = lines.map(line => line.map(span => span.text).join('')).join('\n');
        expect(joined).not.toContain(ESC);
        expect(joined).toBe(expectedText);
      },
    ),
    fcOpts,
  );

  // Property B: summarizeActivityTally always bounds every field under ActivityKit's 4KB cap.
  const agentArb: fc.Arbitrary<Agent> = fc.record({
    pane_id: fc.string({minLength: 2, maxLength: 8}).map(s => `%${s}`),
    session: fc.string({minLength: 1, maxLength: 200}),
    window: fc.constant('0'),
    pane: fc.constant('0'),
    loc: fc.constant('s:0.0'),
    source: fc.constant('tmux'),
    agent: fc.constantFrom('Claude Code', 'Codex', 'Antigravity', 'Kimi'),
    status: fc.constantFrom('waiting', 'working', 'idle', 'running'),
    task: fc.string({minLength: 0, maxLength: 400}),
    title: fc.string({minLength: 0, maxLength: 400}),
    latest: fc.boolean(),
    activity: fc.boolean(),
    error: fc.boolean(),
    bg: fc.boolean(),
  });

  fc.assert(
    fc.property(fc.array(agentArb, {maxLength: 20}), agents => {
      const tally = summarizeActivityTally(agents);
      expect(tally.waitingTitle.length).toBeLessThanOrEqual(120);
      expect(tally.waitingSession.length).toBeLessThanOrEqual(64);
      expect(tally.items.length).toBeLessThanOrEqual(4);
      for (const item of tally.items) {
        expect(item.title.length).toBeLessThanOrEqual(96);
      }
      // Every item shown plus overflow count must stay non-negative and bounded by fleet size.
      expect(tally.more).toBeGreaterThanOrEqual(0);
      expect(tally.items.length + tally.more).toBeLessThanOrEqual(agents.length);
    }),
    fcOpts,
  );
});
