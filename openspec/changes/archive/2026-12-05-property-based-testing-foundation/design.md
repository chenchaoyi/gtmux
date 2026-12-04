# Design: Property-Based Testing (PBT) Foundation & Wave 1

## Architecture & Layer Placement

Property-based tests are not a separate parallel pyramid outside `docs/test/TEST-PLAN.md` — they strengthen **L1** (pure parsers, algebraic laws, redaction, fuzzing) and **L2** (state-machine models over isolated storage/components) using stable `PBT-xxx` design IDs tracked in `docs/test/designs/` and `docs/test/implementations.json`.

### Tooling Choices

| Stack | Library | Why | Budget (PR CI vs Deep) |
|---|---|---|---|
| Go core | `pgregory.net/rapid` + stdlib `testing.F` | Pure Go (`CGO_ENABLED=0`), first-class `rapid.StateMachine`, automatic shrinking, zero external binaries; `testing.F` gives coverage-guided fuzzing + corpus replay inside normal `go test`. | PR: `rapid` default 100 checks + fuzz seed corpus (<2s total). Deep: `-rapid.checks=2000` + `-fuzztime=15s`. |
| Mobile TS | `fast-check` (`devDependencies`) | Native TypeScript arbitraries, automatic shrinking, deterministic seed replay via `FAST_CHECK_SEED`, runs directly in `jest --ci`. | PR: `numRuns: 100` (<1.5s total). Deep: `FAST_CHECK_NUM_RUNS=500`. |

### Mandatory 4-Part PBT Case Specification

Every `PBT-*` design entry in `docs/test/designs/` and `docs/test/PBT.md` MUST explicitly document:

1. **Bug Family & Historical Anchors**: Which real defect class (and representative commits/PRs) the property subsumes.
2. **Universal Property (Invariant)**: The exact predicate that must hold for ALL valid or adversarial inputs/action sequences.
3. **Generator & Shrinking Strategy**: What domain/action alphabet is generated and how edge cases (empty, unicode, ANSI, cycles, cross-agent reuse, extreme widths) are weighted.
4. **Oracle & Counterexample Pinning**: Reference model or algebraic law, plus how shrunk counterexamples / seeds become permanent regression entries.

### Continuous Iteration Loop ("Bug → Property → Corpus")

1. Triage every new bug fix into Tier A (stateful/lifecycle), Tier B (pure/parser/algebra/redaction), or Tier C (visual/native/CI).
2. For Tier A/B bugs: extend the matching `PBT-*` generator/state machine (or add a new `PBT-*` family when none fits) and pin the shrunk failing input as a deterministic seed/regression case.
3. Keep `docs/test/PBT.md` and `docs/test/PBT.zh.md` as the single living catalog tracking Wave 1 (implemented) and Wave 2 (next state-machine backlog: `hqnudge`, `events` watermark, `server` share/revocation, `radar` reconciliation, `usage` incremental conservation).
