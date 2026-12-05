# Proposal: PBT Wave 2 & Wave 1 Edge-Defect Fixes

## Why

Wave 1 Property-Based Testing (`PBT-001`–`PBT-010`) immediately exposed two real edge-case behaviors in Go core parsers/extractors alongside the already-fixed `WriteBackgroundItems` conservation defect:

1. **`internal/dispatch` (`stripBoxChrome`)**: Stripping prompt markers (`❯`, `›`, `>`) on every continuation row inside a composer box caused wrapped payloads ending in a prompt glyph on their final row to lose that trailing row via `strings.TrimSpace`, making `DraftIsExactly` falsely refuse swallowed-Enter recovery.
2. **`internal/prompt` (`IsStartupGate` / `IsStartupPicker`)**: Scanning only `gateRegionLines` (24 lines) allowed a quoted trust/startup phrase sitting in conversation history *above* an active boxed composer to false-trigger as a live blocking startup gate.

In parallel, our PBT roadmap's highest-ROI Wave 2 state machines (`W2-1` `hqnudge`, `W2-2` `hqwake`, `W2-3` `server` share lattice, `W2-5` `usage` incremental conservation) remain unimplemented.

## What Changes

1. Fix `stripBoxChrome` in `internal/dispatch/region.go` so prompt markers (`❯`, `›`, `>`) are stripped only on the composer's first non-empty row, preserving wrapped continuation content and tightening `PBT-001` to test arbitrary chrome-terminated payloads across `W=20..240`.
2. Fix `IsStartupGate` / `IsStartupPicker` in `internal/prompt/prompt.go` to ignore historical gate/picker signatures sitting above a boxed active composer, and tighten `PBT-002` to test quoted phrases immediately above boxed composers (`0..24` filler lines).
3. Add Wave 2 PBT suites `PBT-011`–`PBT-014`:
   - `PBT-011` (`internal/hqnudge/pbt_test.go`): Wake queue priority, copy-mode hold, draft-clobber refusal, and Enter-only swallowed-Enter repair state machine.
   - `PBT-012` (`internal/hqwake/pbt_test.go`): Consumption watermark monotonicity, bootstrap, corrupt-file fail-safe, and skip-ahead non-advancement state machine.
   - `PBT-013` (`internal/server/share_pbt_test.go`): Share permission lattice (`input ⊆ view`), sorted deduplicated state, broadcast parity, and `pane_epoch` fail-closed state machine.
   - `PBT-014` (`internal/usage/pbt_test.go`): Algebraic conservation of incremental multi-chunk JSONL reads (including >8-day sleep gaps & partial trailing lines) vs single full read from byte 0.
4. Extend `Makefile`'s `test-pbt` / `test-pbt-deep` targets and update bilingual `docs/test/PBT.md` + `docs/test/PBT.zh.md` and `openspec/specs/ci-checks/spec.md`.

## Surfaces

- **Terminal / CLI**: Hardens `gtmux send`/`spawn`/HQ wake draft extraction (`internal/dispatch`) and startup-gate detection (`internal/prompt`), and adds `PBT-011`–`PBT-014` to `make test-pbt` / `make test-pbt-deep` (`CGO_ENABLED=0`).
- **macOS menu bar**: Benefits from reduced false `waiting·startup` radar states when agents quote trust/startup text above an active composer.
- **Phone (iOS & Android)**: Benefits from cleaner server-side waiting state and verified `ShareManager` permission lattice (`input ⊆ view`) and `pane_epoch` fail-closed invariants.
- **iPad**: Same server-side waiting-state and guest-share lattice guarantees as Phone.
- **Web**: Benefits from verified `ShareManager` guest view/input lattice and `pane_epoch` staleness invariants plus cleaner radar waiting states.
