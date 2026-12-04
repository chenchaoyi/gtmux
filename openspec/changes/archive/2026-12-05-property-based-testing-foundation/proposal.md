# Proposal: Property-Based Testing (PBT) Foundation & Wave 1 Invariants

## Why

A full-history audit of 763 `fix` commits in `gtmux` (2,112 commits on `main`) showed that **54.4% of all historical bugs — and 79.0% of the most recent 100 bugs** — belong to stateful lifecycle/identity/race invariants (Tier A) or parser/algebra/redaction invariants (Tier B). Example-based unit tests catch single known shapes, yet repeatedly miss cross-width wrapping edge cases, permutation-sensitive matching, cross-agent pane reuse races, and credential redaction leaks.

Rather than mechanically converting every historical bug into a fragile one-off test, we introduce a first-class **Property-Based Testing (PBT)** track anchored in clear test designs (`docs/test/PBT.md` / `.zh.md` + sealed `docs/test/designs/pbt-wave1.json`) and a durable **Bug → Property → Corpus** iteration loop.

## What Changes

- **Methodology & Continuous Governance**: Add bilingual `docs/test/PBT.md` + `docs/test/PBT.zh.md`, link them from `TEST-PLAN.md`/`.zh.md` and `DESIGN-WORKFLOW.md`/`.zh.md`, defining Tier A/B/C triage, the mandatory 4-part PBT case specification (Bug Family, Universal Invariant, Generator & Shrinking, Oracle & Corpus Pinning), and the continuous bug-to-property iteration workflow.
- **Tooling (CGO-free & CI-safe)**:
  - Go core: add pure-Go `pgregory.net/rapid` (supports generators, shrinking, and `rapid.StateMachine`) alongside standard-library `testing.F` fuzz targets (`CGO_ENABLED=0` preserved).
  - Mobile (`mobileapp/`): add `fast-check` in `devDependencies` (runs inside existing `jest --ci` with deterministic shrinking).
  - `Makefile`: add `make test-pbt` (fast PR budget) and `make test-pbt-deep` (extended check/fuzz budget for deep/nightly runs).
- **Wave 1 High-Value PBT Suites (`PBT-001`–`PBT-010`)**:
  - `PBT-001`: Dispatch draft protection, full-width wrap inverse (`W ∈ [20..240]`), user-edit refusal, and SGR-2 faint transparency (`internal/dispatch/pbt_test.go`).
  - `PBT-002`: Prompt option parser & startup-gate fuzzing and scrollback-quote isolation (`internal/prompt/pbt_test.go`, including `FuzzParseOptions` & `FuzzIsStartupGate`).
  - `PBT-003`: Event `AuthorOf` bipartite attribution permutation invariance, 1-to-1 bijection, and symmetric tie abstention (`internal/events/pbt_test.go`).
  - `PBT-004`: Go credential redaction zero-leakage and idempotence (`internal/diag/pbt_test.go`).
  - `PBT-005`: Resource severity monotonicity, 0-remaining critical fail-safe, and AC/incomplete-reading invariants (`internal/resource/pbt_test.go`).
  - `PBT-006`: Pane binding, cross-agent isolation, and parallel subagent `bg` conservation `rapid.StateMachine` (`internal/state/pbt_test.go`).
  - `PBT-007`: Knowledge graph/entry rendering determinism and supersede-cycle termination (`internal/knowledge/pbt_test.go`).
  - `PBT-008`: Mobile credential redaction zero-leakage and idempotence matching Go's contract (`mobileapp/src/diag/pbt.test.ts`).
  - `PBT-009`: Mobile chat optimistic echo reconciliation invariants (`mobileapp/src/screens/pendingChatEcho.pbt.test.ts`).
  - `PBT-010`: Mobile ANSI parser safety/fidelity and ActivityKit payload bounding (`mobileapp/src/ui/ansi.pbt.test.ts`).

## Surfaces

- **Terminal / CLI**: Exercises core Go packages (`dispatch`, `prompt`, `events`, `diag`, `resource`, `state`, `knowledge`) via `go test -race ./...`, `make test-pbt`, and `make test-pbt-deep`; stays 100% `CGO_ENABLED=0`.
- **Menu bar (macOS)**: Benefits indirectly from core Go invariants (prompt parsing, resource tiers, state isolation); macOS Swift build/tests unchanged.
- **Phone (iOS / Android)**: Adds `fast-check` PBT suites inside `mobileapp` Jest (`diag` redaction, optimistic chat echo, ANSI parser, Live Activity 4KB payload bounds).
- **iPad**: Shares all `mobileapp` TypeScript PBT suites.
- **Web**: Unchanged runtime behavior; Web logic continues to share core Go server invariants and can adopt `fast-check` in Wave 2.

## Impact

- Adds 1 pure-Go test dependency (`pgregory.net/rapid`) and 1 RN `devDependency` (`fast-check`).
- Default PR CI runs fast bounded iterations (~100 checks/property, <3s total added runtime); deep budgets are opt-in via `make test-pbt-deep`.
