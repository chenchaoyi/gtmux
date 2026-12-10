## 1. OpenSpec & Sealed Test Design
- [x] 1.1 Create and strictly validate `openspec/changes/proactive-hq-phase5` (`proposal.md`, `design.md`, delta `specs/`, `tasks.md`)
- [x] 1.2 Author, review, seal, and commit `docs/test/designs/proactive-hq-phase5.json` before any test code edits

## 2. SilentEvo Core Engine (Go)
- [x] 2.1 Extend `internal/advice` with `HarmTier` (`low`/`medium`/`high`), `OutcomeOmission`, `GiveWithHarm`, `RecordOmission`, Dual-Window Hold Gate (`StatsByAboutAt`), high-harm conservative floor, omission recovery (`ThrottleRecovered`), and `CalibrationSummaryExtended`
- [x] 2.2 Extend `internal/hqworkspace/proposals.go` with optional `HarmTier` and harm-first sorting in `OpenProposals`
- [x] 2.3 Extend `internal/server/hq_proactive.go` `HQNotifyRequest` and `EvaluateHQNotifyGate` with `HarmTier` final-slot budget reservation (`harm-budget-reserved`)
- [x] 2.4 Implement `internal/hq/silentevo.go` (`EvaluateVoI`, `SelectSilentSpotChecks`, `DetectPassiveOmissions`) and wire silent spot-check hints into `selfCheckSensor` and recovery/hold hints into `distillCalibrationHint`

## 3. CLI, Playbook v84 & Cross-Surface Proposal Badges
- [x] 3.1 Update `internal/app/advicecmd.go` (`--harm`, `--omission`, enhanced `--tally`) and `internal/app/hq_proactive.go` (`--harm` on `proposals create` and `notify`)
- [x] 3.2 Update Web (`hq-hub.js`, `style.css`), Mobile (`hqWorkspace.ts`, `HQOverview.tsx`), and macOS (`HQWorkspaceModels.swift`, `HQWorkspaceOverview.swift`) Proposal cards to show a calm `High impact` / `高影响` badge when `harm_tier == "high"`
- [x] 3.3 Update bilingual HQ Playbooks (`internal/hq/playbook/{en,zh}/{dispatch,maintenance}.md`), bump `hqPlaybookVersion` to `84`, and record fingerprint `84` in `internal/hq/hq.go`

## 4. Tests, PBT-030, Docs & Verification
- [x] 4.1 Add unit tests (`PHP5-001` through `PHP5-005`) and property-based tests (`PBT-030`) across Go core and Web/Mobile/macOS surfaces
- [x] 4.2 Update `docs/design/PROACTIVE-HQ.{md,zh.md}` and `docs/test/PBT.{md,zh.md}` with Phase 5 and `PBT-030`
- [x] 4.3 Archive OpenSpec change, update `docs/test/implementations.json`, refresh test registry, run full verification (`go test -race`, Web/Mobile/macOS tests, `check-design.sh`, `test_design.py --pr-history`), and merge PR after green CI
