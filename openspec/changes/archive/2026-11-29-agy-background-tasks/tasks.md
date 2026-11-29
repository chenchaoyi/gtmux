# Tasks: Antigravity (`agy`) Background-Running Task Indicator

- [x] 1. Seal and commit `docs/test/designs/agy-background-tasks-20261129.json` (`AGY-BG-001`) before adding test code
- [x] 2. Parse `fullyIdle` and `transcriptPath` in `internal/hook` to write/clear `bg/<pane>` for `agy` `Stop` hooks
- [x] 3. Add `internal/radar/agy_bg.go` screen reconciliation for `N task(s) · /tasks` and `● [HH:MM:SS] … running` on idle `agy` panes
- [x] 4. Surface `⧗ in the background` / `⧗ 后台运行中` in `mobileapp/src/screens/DetailScreen.tsx` header subtitle and title alert
- [x] 5. Add unit tests (`internal/hook/agy_bg_test.go`, `internal/radar/agy_bg_test.go`, `mobileapp/src/screens/DetailHeaderBg.test.ts`), refresh test catalogue, archive OpenSpec, and pass gates
