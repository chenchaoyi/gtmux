# Property-Based Testing (PBT) Design & Evolution Guide

[中文](PBT.zh.md) · [Test system](TEST-PLAN.md) · [Design workflow](DESIGN-WORKFLOW.md) · [Case catalogue](CASES.md)

Property-Based Testing (PBT) is a first-class verification discipline in `gtmux`, complementing example-based unit tests across **L1** (pure logic, parsers, algebraic laws, fuzzing) and **L2** (model-based state machines over isolated storage/components).

---

## 1. Why PBT & Triage Rules (When to Write PBT vs Example Tests)

An audit of 763 historical `fix` commits on `main` showed that **54.4% of all historical defects — and 79.0% of the most recent 100 fixes** — belong to stateful lifecycle/identity/race invariants or parser/algebra/redaction invariants. Instead of mechanically converting every historical commit into a brittle one-off check, triage every bug fix or new capability into three tiers:

| Tier | Defect Class | Use PBT? | Technique & Stack |
|---|---|---|---|
| **Tier A — Stateful / Lifecycle / Concurrency** | Pane identity & cross-agent reuse, subagent `bg` conservation, wake queue & stranded repair, watermark/gap reads, share/epoch/revocation, multi-host client caches & optimistic echo | **YES (highest ROI)** | Model-based state machines (`rapid.StateMachine` in Go, `fc.commands` / sequence arbitraries in `fast-check`) |
| **Tier B — Pure Logic / Parser / Algebra / Security** | Terminal width wrapping inverse, ANSI/SGR parsing, prompt option/gate disambiguation, bipartite attribution (`AuthorOf`), credential redaction, knowledge graph folding, resource severity monotonicity | **YES** | Universal algebraic properties (`pgregory.net/rapid`, `fast-check`) + coverage-guided fuzz targets (`testing.F`) |
| **Tier C — Visual / Native Platform / Infra** | SwiftUI/RN layout aesthetics, Dynamic Type, iOS native gestures, Xcode signing/notarization, CI workflow YAML, copy polish | **NO** | Keep targeted L2/L3/L4/M checks; do not force synthetic PBT onto visual perception |

---

## 2. Mandatory 4-Part PBT Design Specification

Before writing or expanding any `PBT-*` test, record its sealed design in `docs/test/designs/<change>.json` (following [DESIGN-WORKFLOW.md](DESIGN-WORKFLOW.md)) and document four explicit fields in this catalog:

1. **Bug Family & Historical Anchors**: The real failure class and representative commits/PRs subsumed by the property.
2. **Universal Property (Invariant)**: The exact predicate that MUST hold for every generated input or interleaved action sequence (avoid tautologies that merely re-run the implementation's own formula).
3. **Generator & Shrinking Strategy**: Input domain, adversarial corner-case weighting (empty, Unicode/CJK, ANSI escapes, narrow/wide widths, cycles, cross-agent pane reuse, ties), and automatic shrinking.
4. **Oracle & Counterexample Pinning**: Reference model (state machine) or independent algebraic law (round-trip inverse, idempotence, monotonicity, permutation invariance, zero-leakage), plus permanent regression pinning of any shrunk counterexample.

---

## 3. Running PBT Locally & in CI

| Command | Scope & Budget | When to Run |
|---|---|---|
| `go test -race ./...` | Runs all Go `PBT-*` properties (default `rapid` budget: 100 checks/property) + `testing.F` seed corpora | Every PR & `make check` (<2s added) |
| `cd mobileapp && npm run check` | Runs all Mobile `fast-check` properties (`numRuns: 100` by default) inside `jest --ci` | Every Mobile PR (<1.5s added) |
| `make test-pbt` | Runs only the Go + Mobile PBT suites with standard budget | Fast local iteration on invariants |
| `make test-pbt-deep` | Extended budget (`-rapid.checks=2000`, `go test -fuzz=... -fuzztime=15s`, `FAST_CHECK_NUM_RUNS=500`) | Pre-release / exploratory deep sweeps |

### Reproducing & Pinning a Shrunk Counterexample

- **Go (`rapid`)**: Re-run with the printed `-rapid.seed=<N>` flag (`go test ./internal/<pkg> -run <TestName> -rapid.seed=<N>`). Once fixed, add the minimal counterexample to the test's deterministic seed corpus or extend the generator's edge-case pool.
- **Go (`testing.F`)**: `go test` automatically writes failing fuzz inputs to `testdata/fuzz/<FuzzName>/`; commit sanitized synthetic corpora so every future `go test` replays them.
- **Mobile (`fast-check`)**: Re-run with `FAST_CHECK_SEED=<seed> npx jest <file>`.

---

## 4. Wave 1 Implemented PBT Catalog (`PBT-001`–`PBT-010`)

| ID | Layer | Stack & File | Bug Family & Anchors | Universal Invariants (Oracle) | Generator / Model |
|---|---|---|---|---|---|
| **PBT-001** | L1 | Go (`rapid`) · `internal/dispatch/pbt_test.go` | Draft protection, wrap chrome & faint ghost (#1297, #1294, #733, #488, #1979) | (a) Full-width wrap inverse `DraftIsExactly(Extract(Wrap(p, W)), p) == true` for `W ∈ [20..240]`; (b) any non-whitespace/non-edge edit returns `false`; (c) SGR-2 faint text inside a structured box yields `DraftOfColored == ""` while normal text survives. | Arbitrary multi-line wake/task payloads, box chrome (`│`, `┃`, `❯`, `›`, `>`, `▌`), widths `20..240`, SGR-2/normal spans, and single-rune mutations. |
| **PBT-002** | L1 | Go (`rapid` + `testing.F`) · `internal/prompt/pbt_test.go` | Approval menu & startup gate parsing (#1346, #1341, #2028) | (a) Zero panics on arbitrary byte/ANSI/Unicode captures; (b) `ParseOptions` returns strictly contiguous `1..N` indices with zero residual ANSI escapes; (c) `PromptHeadline` length `<= 120` runes; (d) quoted menus/trust lines buried in history above a clean composer box never false-trigger. | `FuzzParseOptions`, `FuzzIsStartupGate`, plus `rapid` structured transcript+box captures. |
| **PBT-003** | L1 | Go (`rapid`) · `internal/events/pbt_test.go` | Bipartite prompt attribution (#1504, #1156) | (a) Permutation invariance: `AuthorOf(perm(recs)) == AuthorOf(recs)`; (b) 1-to-1 bijection (each send claims `<= 1` prompt, each prompt claimed by `<= 1` send); (c) refused/failed sends claim 0 prompts; (d) exact symmetric ties abstain (never guess). | Multi-pane `UserPromptSubmit` + `gtmux:audit:send` event logs with random permutations, outcomes, timestamps, and forced symmetric ties. |
| **PBT-004** | L1 | Go (`rapid`) · `internal/diag/pbt_test.go` | Log & URL credential redaction (#1444, #1120) | (a) Zero secret leakage: no generated secret (`len >= 8`) survives in `Redact(s)` across `#c=`, `#code=`, `#g=`, `#t=`, `&code=`, `Bearer`, `Authorization`, or registered secrets; (b) non-sensitive keys preserved; (c) idempotence `Redact(Redact(s)) == Redact(s)`. | Arbitrary URL/JSON/log templates embedding random credentials and registered secrets. |
| **PBT-005** | L1 | Go (`rapid`) · `internal/resource/pbt_test.go` | Disk/battery/load severity & missing-probe fail-safe (#1460, #1456, #1462) | (a) Severity tier is monotone non-increasing with free disk/battery and non-decreasing with load; (b) valid 0 GB free (`DiskUsePct > 0`) and valid 0% draining battery (`Present && !OnAC`) are always `TierRed`; (c) `OnAC` or `!Present` is always `TierNormal` for battery; (d) incomplete readings report `Complete() == false`. | Random `Machine` snapshots + threshold configs covering boundaries (`0`, thresholds ±1, AC vs battery, partial readings). |
| **PBT-006** | L2 | Go (`rapid.StateMachine`) · `internal/state/pbt_test.go` | Pane binding, cross-agent isolation & parallel subagent `bg` (#1990, #2054, #2055) | Reference-model equivalence at every step: (a) cross-agent pane reuse never leaks prior agent's `bg`, `turn-error`, or mismatched `resume` binding; (b) `bg` count conservation (`count > 0 <=> HasBg`); (c) distinct `%N` panes remain strictly isolated. | `rapid.StateMachine` interleaving `BindResume`, `ReuseOtherAgent`, `SetBg`, `ClearBg`, `SetTurnOutcome`, `ClearPaneLifecycle`, `MarkActive/Waiting/Finished` across panes & agents. |
| **PBT-007** | L1 | Go (`rapid`) · `internal/knowledge/pbt_test.go` | Knowledge graph determinism & supersede cycles (#1212, #1174, #1166) | (a) Arbitrary entry graphs including `supersedes` cycles terminate without looping; (b) entry rendering & index/match folding is deterministic regardless of input ordering; (c) `Slug` is deterministic, ASCII-safe, and non-empty for non-blank titles. | Random knowledge entry sets with random orderings, Unicode titles, `[[links]]`, and intentional `supersedes` chains & cycles. |
| **PBT-008** | L1 | Mobile (`fast-check`) · `mobileapp/src/diag/pbt.test.ts` | Cross-platform credential redaction parity (#1444) | Matches Go `PBT-004`: random secrets (`len >= 8`) across `#c=`, `#code=`, `#g=`, `#t=`, `Bearer`, `Authorization`, and registered secrets never appear in recorded diagnostic entries/text; redaction is idempotent. | `fast-check` arbitrary secret strings + URL/header/JSON wrappers. |
| **PBT-009** | L1 | Mobile (`fast-check`) · `mobileapp/src/screens/pendingChatEcho.pbt.test.ts` | Optimistic chat echo reconciliation (#1bfc97424, #80c92f03f) | (a) Pre-existing identical prompts never falsely confirm a new send; (b) appending a matching turn confirms exactly once regardless of interleaved turns; (c) repeated receipt acks never extend `receiptExpiresAt`; (d) `queued` delivery never arms the short expiry timer. | `fast-check` arbitrary turn histories (with/without timestamps, duplicate prompts) + interleaved new turns & receipt acks. |
| **PBT-010** | L1 | Mobile (`fast-check`) · `mobileapp/src/ui/ansi.pbt.test.ts` | ANSI SGR/OSC8 safety & Live Activity 4KB payload bounding (#95fb0179c, #2057) | (a) `parseAnsi` never throws on arbitrary SGR/OSC8/control streams, emits zero residual ESC sequences, and preserves printable text in order; (b) `summarizeActivityTally` always enforces `waitingTitle <= 120`, `waitingSession <= 64`, `items.length <= 4`, each `item.title <= 96`, and `items.length + more == activeNonIdleCount`. | `fast-check` arbitrary ANSI/Unicode strings + random multi-status fleets with oversized titles/sessions. |
| **PBT-011** | L2 | Go (`rapid.StateMachine`) · `internal/hqnudge/pbt_test.go` | HQ wake queue delivery, draft protection & swallowed-Enter repair (#1294, #647) | (a) Zero draft clobbering: user drafts never merge into submitted wake history; (b) copy-mode holds never paste; (c) swallowed-Enter `.stuck` repair submits with zero extra `pastes` (Enter-only); (d) once reachable and empty, draining delivers all queued wakes. | `rapid.StateMachine` interleaving multi-tier enqueues, user draft edits/clears, copy-mode toggles, swallowed-Enter injection, and `drain`. |
| **PBT-012** | L2 | Go (`rapid.StateMachine`) · `internal/hqwake/pbt_test.go` | HQ consumption watermark monotonicity & skip-ahead refusal (`hq-watermark-wakes`) | (a) Strict monotonicity (watermark never rewinds on stale/lower seq); (b) skip-ahead `ConsumeRead(from, to)` with `from > wm` never advances watermark; (c) clean bootstrap from `WatermarkUnset`; (d) corrupt/negative files read as `0`, never `WatermarkUnset`. | `rapid.StateMachine` interleaving `Consume`, contiguous/skip-ahead `ConsumeRead`, negative inputs, and file corruption against a reference model. |
| **PBT-013** | L2 | Go (`rapid.StateMachine`) · `internal/server/share_pbt_test.go` | Guest share permission lattice & `pane_epoch` fail-closed staleness | (a) Lattice invariant `input_panes ⊆ view_panes` at every step; (b) `Panes` and `ViewPanes` strictly sorted, deduplicated, non-empty; (c) broadcast fires iff pane lists change with exact matching slices; (d) `GrantsStale()` fails closed whenever `curEpoch != "" && curEpoch != stampedEpoch`. | `rapid.StateMachine` interleaving partial `SetConfig` updates, tmux epoch transitions, and `StampEpoch`. |
| **PBT-014** | L1 | Go (`rapid`) · `internal/usage/pbt_test.go` | Daily usage incremental log-scan conservation (%12 sleep-gap double-count) | Incremental `updateDaily` across arbitrary random byte-chunk appends (including split lines and >8-day clock sleep gaps before resuming) equals a single fresh `updateDaily` from byte 0 bit-for-bit across all retained days. | `rapid` multi-day Claude per-turn and Codex cumulative JSONL generators with random chunk cuts and sleep-gap jumps. |
| **PBT-015** | L2 | Go (`rapid.StateMachine`) · `internal/hqworkspace/pbt_test.go` | HQ workspace snapshot bloat, idle rewrites & archived relay re-ingestion (#2107, #2109) | (a) `HasPendingMessages` matches fresh `Read` with 0 decodes on repeated unchanged checks; (b) archived relays never re-enter `Reconciliations` on disk rescan and trigger 0 writes; (c) `Compact` bounds hot `Changes`, preserves active/non-terminal/`IntentAttempts` records, and conserves `manifest.json` totals; (d) idle `ScanGoals` performs 0 snapshot writes. | `rapid.StateMachine` interleaving matter/message mutations, event ingest, disk-resident relay rescans, `ClaimAndAssess`, `ArmIntentAttempt`, `ScanGoals`, multi-day clock jumps, and `Compact`. |
| **PBT-016** | L2 | Go (`rapid.StateMachine`) · `internal/state/pbt_test.go` | Frame/CPU disk-truncate storm & cross-process cache drift (#2108) | (a) Cached `PaneFrameWorking`/`PaneCPUWorking` match pure reference model across polls, clock jumps, external file edits, and removals; (b) unchanged polls within the 3s throttle window trigger 0 disk reads/writes; (c) content/CPU changes flush immediately. | `rapid.StateMachine` interleaving `PollFrame`, `PollCPU`, `AdvanceClock(0..8s)`, `ExternalWriteFrame`, and `RemoveFiles`. |
| **PBT-017** | L1 | Go (`rapid.StateMachine`) · `internal/transcript/pbt_test.go` | Transcript stat-cache soundness & 256 KiB tail re-read storm (#2108) | (a) Cached `AgySessionTitle`, `agyLastMessageError`, `lastMessageTimeInFile`, and `codexLastTurnEventIn` match fresh disk reads bit-for-bit across arbitrary mutations; (b) unchanged repeat reads trigger 0 `PerfFileReadMisses`. | `rapid.StateMachine` interleaving `ReadAll`, `RewriteTitle`, `AppendAgyLine`, `AppendCodexTurn`, and `TruncateOrDelete`. |

---

## 5. Continuous Iteration Process ("Bug → Property → Corpus")

Every time a Tier A or Tier B bug is fixed in `gtmux`:

1. **Ask the Property Question first**: *"What universal invariant did this bug violate, and what input/action sequence would have discovered it automatically?"*
2. **Extend before proliferating**:
   - If an existing `PBT-*` family covers this domain, **add the missing action/edge-case to its generator or state machine** and seal the design update.
   - If this is a new recurring bug family, **allocate the next `PBT-xxx` ID** in a sealed design file and add it to the catalog above.
3. **Pin the minimal counterexample**: Never rely solely on random luck to re-discover a fixed bug — keep a deterministic regression seed or corpus entry alongside the property.

### Wave 2 Prioritized Backlog (Remaining Iterations)

| Priority | Status | Target Package / Surface | Planned Invariant Family |
|---|---|---|---|
| **W2-1** | Shipped (`PBT-011`) | `internal/hqnudge` | `rapid.StateMachine` for wake queue delivery, draft protection, copy-mode hold, and Enter-only swallowed-Enter `.stuck` repair. |
| **W2-2** | Shipped (`PBT-012`) | `internal/hqwake` | `rapid.StateMachine` for HQ watermark monotonicity, bootstrap, corrupt fail-safe, and skip-ahead non-advancement. |
| **W2-3** | Shipped (`PBT-013`) | `internal/server` | `rapid.StateMachine` for share permission lattice (`input_panes ⊆ view_panes`), broadcast parity, and `pane_epoch` fail-closed staleness. |
| **W2-4** | Planned | `internal/radar` + `internal/hook` | `rapid.StateMachine` for full pane-binding / tmux-epoch / subagent hook ordering races / idle warning redraw anti-flicker. |
| **W2-5** | Shipped (`PBT-014`) | `internal/usage` | Algebraic conservation property: arbitrary multi-chunk incremental log reads (including >8-day sleep gaps & split lines) equal a single full read from byte 0. |
| **W2-6** | Planned | `mobileapp/src/state` & `internal/server/web` | `fast-check` multi-server switch & stale in-flight response cancellation state machine + shared terminal wrap width `<= cols` across CJK/emoji. |
