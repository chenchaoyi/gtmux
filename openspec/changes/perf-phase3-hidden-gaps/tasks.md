# Tasks: Phase 3 Hidden Performance Gaps

- [ ] Author and seal test design `docs/test/designs/perf-phase3-hidden-gaps.json` (`SPR-007`..`SPR-012`) and commit before test code
- [ ] Part A.1: Deduplicate `BridgePID` check in `CodexFrontendForPaneReadiness` and add per-gather resume/frontend cache in `internal/radar/agents.go` + `applyHQThreadTitles`
- [ ] Part A.2: Skip idle `dshfeed.saveProgress` rewrites and add `SPR-007` guard test
- [ ] Part A.3: Throttle `hub.tick()` `onClients` heartbeats, add owner-only `GET /api/resource`, update `RemoteAccess.swift` `clientsStaleAfter`, and add `SPR-008` guard test
- [ ] Part A.4: Throttle `hqpane.stampSeen`, add `hqpane.CacheScope` for `SlowTickEval`, pace `maybeInstallRestoreClosedHook` in `serve.go`, and add `SPR-010` guard tests
- [ ] Part A.5: Batch exact-snapshot PID inspection in `launchhost.ReadAgents` + `native.Live` and add `SPR-011` guard test
- [ ] Part B.1–B.4: Update `AppDelegate.swift`, `RadarSnapshotReader.swift`, `AgentStore.swift`, `ServerModeStore.swift` (sleep pause, shared `URLSession`, single decode, no-op publish suppression, `/api/resource` + `/api/awake` HTTP reuse, 2 FPS `awakeTimer`) and add `SPR-012` Swift guard tests
- [ ] Update `docs/design/performance-guards.md` and `docs/design/performance-guards.zh.md`
- [ ] Archive OpenSpec, update `docs/test/implementations.json`, refresh catalogue, and run all Go, Swift, and design/history gates
