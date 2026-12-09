# Tasks: Proactive HQ Phase 4

- [x] Add `KindApproval`, bilingual positive-preference lexicon (`isApprovalShaped`), correction precedence, and per-project focus ledger (`projects.json`, `TopProjects`) in `internal/mine`, plus `spoolFromMined` / `mine --status` rendering in `internal/hq/mine.go`.
- [x] Add `EligibleForL3` (`Decided >= 5 && TakenRate >= 0.85`) and `CalibrationSummary` to `internal/advice`, expose per-category calibration in `gtmux advice --tally [--json]`, and attach zero-change-preserving calibration hints in `internal/hq/distill.go`.
- [x] Add overlapping and stale (>90d unreinforced) `KindPreference` drift detection and conditional temporal-supersession instruction to `internal/knowledge/dream.go`.
- [x] Bump HQ Playbook to v83 (`en` + `zh` + fingerprint), update `docs/design/PROACTIVE-HQ.{md,zh.md}`, document `PBT-027` in `docs/test/PBT.{md,zh.md}`, and update `Makefile` `test-pbt*` targets.
- [x] Implement unit tests (`PHP4-001`–`PHP4-004`) and property-based tests (`PBT-027`), archive OpenSpec, refresh test design catalogue, and verify all CI gates (`go vet`, `go test -race`, `CGO_ENABLED=0 go build`, `check-design.sh --source-only`, `--pr-history`).
