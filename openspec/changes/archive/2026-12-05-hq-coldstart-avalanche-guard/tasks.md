## Tasks

- [x] Create OpenSpec proposal, design, delta spec, and task checklist
- [x] Seal test design (`HCA-001`–`HCA-006`) and commit before implementation
- [x] Add `DropExpiredOffline` audit reason and `hqnudge.CollapseStaleOnStart`
- [x] Add `hqwake.AnchorTick` and `internal/hq/bootstrap.go` (fresh baseline anchoring + 5m startup cooldown)
- [x] Wire startup cooldown and long-absence rebuild cutoff into `unread.go`, `distill.go`, `selfcheck.go`, `mine.go`, `slowtick.go`, `hq.go`, and `launchtarget.go`
- [x] Bound automatic first-pass `mineSensor` lookback (24h) and candidate cap (15)
- [x] Implement unit tests `HCA-001`–`HCA-006`, map in `docs/test/implementations.json`, refresh catalogue
- [x] Archive OpenSpec change, run all tests and repo gates, open PR, and merge on green CI
