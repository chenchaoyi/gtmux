# Design: PBT Wave 2 & Wave 1 Edge-Defect Fixes

## 1. `stripBoxChrome` Continuation-Row Prompt Preservation (`internal/dispatch/region.go`)

- In real agent TUIs (Claude Code, Codex, Antigravity, OpenCode), the prompt indicator (`❯`, `›`, `>`) appears only on the first non-empty row of the composer; wrapped continuation rows carry indentation and/or outer box walls (`│` / `┃`) only.
- `stripBoxChrome` will track `promptDone bool`. Leading/trailing box walls (`│`, `┃`) continue to be stripped on every row; `▌` (left-gutter bar) remains allowed on any row; `❯`, `›`, `>` prompt prefixes are stripped only while `!promptDone`. Once the first non-empty row is processed (whether or not it started with a prompt marker), `promptDone` becomes `true`.
- Result: wrapped payloads ending in `❯`/`›`/`>` (or containing Markdown `> quote` on continuation lines) retain those runes intact without relaxing `DraftIsExactly`'s strict refusal of user edits.

## 2. `IsStartupGate` & `IsStartupPicker` Boxed-Composer Isolation (`internal/prompt/prompt.go`)

- Add `hasBoxedComposerBelow(lines []string) bool`: scans `lines` after a matched signature line for a horizontal box border (`isHorizontalRule` with `>= 3` rule runes) followed by a bare composer line (`isBareComposerLine` that does NOT match a numbered option `1.` / `2.`).
- Both `IsStartupGate` and `IsStartupPicker` skip any match that has a boxed active composer below it.
- Real startup dialogs (even boxed ones) have numbered options (`❯ 1. Yes, proceed`) inside the dialog and never render a separate boxed idle composer underneath; synthetic borderless boundary tests (`quoted + ok*21 + "❯ "`) stay intact.

## 3. Wave 2 PBT Architecture (`PBT-011`–`PBT-014`)

- **`PBT-011` (`internal/hqnudge/pbt_test.go`)**: Uses `rapid.StateMachine` over `fake.io()` with isolated `t.TempDir()` (`HOME`). Interleaves multi-tier enqueues, user typing/clearing drafts, copy-mode toggles, swallowed-Enter toggles, and `drain(x, "%1")`. Asserts zero draft clobbering, Enter-only recovery on `.stuck` (zero extra `pastes`), and eventual delivery once reachable.
- **`PBT-012` (`internal/hqwake/pbt_test.go`)**: Uses `rapid.StateMachine` over `Consume`, `ConsumeRead`, `Consumed`, and file corruption injection in isolated `HOME`. Asserts monotonicity, bootstrap from `WatermarkUnset`, skip-ahead `from > wm` non-advancement, and corrupt-file fail-safe (`0`, never `WatermarkUnset`).
- **`PBT-013` (`internal/server/share_pbt_test.go`)**: Uses `rapid.StateMachine` over `NewShareManager`, `SetConfig`, `SetEpochSource`, `GrantsStale`, and `StampEpoch`. Asserts `input ⊆ view`, sorted/deduplicated pane lists, exact save & broadcast parity, and fail-closed `GrantsStale()`.
- **`PBT-014` (`internal/usage/pbt_test.go`)**: Uses `rapid.Check` over randomized Claude-style per-turn and Codex-style cumulative JSONL logs appended across random chunk boundaries (including >8-day clock jumps and split lines). Asserts incremental `updateDaily` totals equal a fresh single-pass read from byte 0.
