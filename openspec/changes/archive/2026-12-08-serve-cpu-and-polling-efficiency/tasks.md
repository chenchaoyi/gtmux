# Tasks

## 1. OpenSpec & Test Design
- [x] 1.1 Validate OpenSpec change `serve-cpu-and-polling-efficiency` with `--strict`
- [x] 1.2 Create, review, seal, and commit `docs/test/designs/serve-cpu-and-polling-efficiency.json` before editing tests

## 2. HQ slow-tick & fast-tick fixes
- [x] 2.1 Move `selfRotateSensor` pacing gate ahead of `hqpane.Find()`, `usage.ForSession`, and `FirstMessageTime` in `internal/hq/selfrotate.go`
- [x] 2.2 Reuse `radar.CachedAgents()` in `SlowTickEval` (`internal/hq/slowtick.go`) and throttle empty-dir `pruneTerminalWakeEvidence` in `internal/hqnudge/wake_evidence.go`

## 3. ServerMode probe caching
- [x] 3.1 Cache static `osVersion` and `settingRecognized` probes in `internal/servermode/support.go` and reuse `ReadSleepDisabled` result in `internal/servermode/servermode.go`

## 4. Radar, transcript & state stat-validated caches
- [x] 4.1 Add stat-validated caches for `BuiltinIconPath`, `LoadProfiles`, and `gitInfo`, and tune `procCacheTTL` to 4s in `internal/radar/agents.go`
- [x] 4.2 Add stat-validated caches for `readAgyAnnotationTitle`, `agyLastMessageError`, `lastMessageTimeInFile`, and `codexLastTurnEventIn` in `internal/transcript/`
- [x] 4.3 Add dir-keyed in-memory caching and unchanged write throttling in `internal/state/frame.go` and `internal/state/cpu.go`

## 5. Docs, deterministic performance guards & verification
- [x] 5.1 Add bilingual performance guard architecture guide (`docs/design/performance-guards.md` + `docs/design/performance-guards.zh.md`)
- [x] 5.2 Implement deterministic performance guard tests (`SPR-001`–`SPR-006`) and refresh `docs/test/implementations.json`
- [x] 5.3 Run tests, `./scripts/check-design.sh`, `openspec archive serve-cpu-and-polling-efficiency --yes`, verify PR history, and push PR 2
