## Tasks

- [x] 1. Seal and commit test design `docs/test/designs/restore-robust-startup-output.json`
- [x] 2. Add batched `radar.LivePaneAgents()` helper in `internal/radar/driverkey.go` with unit tests
- [x] 3. Implement two-phase `launching` → `confirmed` / `process-running` / `startup-timeout` verification and 8s smart-exit `settle()` in `internal/app/restore_serial.go` and `internal/app/agent_resume.go`
- [x] 4. Redesign structured terminal output across `internal/app/restore_results.go`, `internal/app/restore_paneids.go`, `internal/app/restore_plan.go`, `internal/app/restorecheck.go`, and `internal/app/restore.go`
- [x] 5. Add `launching` and `process-running` bilingual state labels to `mobileapp/src/screens/RestoreSessionsSheet.tsx` and update tests
- [x] 6. Update `docs/test/implementations.json`, refresh test catalogue, validate PR commit ordering, archive OpenSpec change, and pass all CI gates (`make check`, `./scripts/check-design.sh`, Go & Jest tests)
