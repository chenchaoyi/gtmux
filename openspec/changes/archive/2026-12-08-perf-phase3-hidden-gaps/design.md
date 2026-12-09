# Design: Phase 3 Hidden Performance Gaps

## Part A — Go Core (`internal/`)

### 1. Codex Frontend Proof & Per-Gather Resume Cache
- `internal/resume/frontend_binding_readiness.go`: Add `frontendProofStrictWithPane(f CodexFrontend) error` called by `CodexFrontendForPaneReadiness`. It verifies `Retired`, freshness age, and `frontendProcess(f.BridgePID)` once, then checks `frontendPaneView` (preserving exact `pane-proof-unavailable` and `pane-changed` errors and retryability), then verifies `BackendPID` and `frontendTarget`.
- `internal/radar/agents.go`: Introduce a per-gather `gatherResumeCache` inside `gatherAgentsScoped` that memoizes `resume.LoadLive(loc)`, `boundResume(loc, agent)`, and `CodexFrontendForPane(pane)` (delegating to `foreignCodexFrontend` so tests remain injectable) for the duration of one gather pass. Pass cached resolvers to `codexTurnEnded`, `codexCompletedTurnContradictsFrame`, `codexActiveEndedTurn`, `idleSince`, `paneCompletion`, and `applyHQThreadTitles`.

### 2. `dshfeed` Zero-Rewrite Idle Progress
- `internal/dshfeed/feed.go`: Snapshot `orig := p` right after `readProgress`. After scanning, call `saveProgress` only when `changed || p != orig`. Track writes via `perfProgressWrites atomic.Int64`.

### 3. `remote-clients.json` Heartbeat Throttling & `GET /api/resource`
- `internal/server/events.go`: Track `lastClientsBeat time.Time` on `hub` with `clientsHeartbeatInterval = 5 * time.Second` (below legacy `GtmuxBar` 8s staleness for mixed-version safety, while updating `GtmuxBar` `clientsStaleAfter` to 20s). `subscribe` and `unsubscribe` emit immediately and reset `lastClientsBeat`; `tick()` only emits heartbeats when `len(snap) > 0` and `now.Sub(lastClientsBeat) >= clientsHeartbeatInterval`.
- `internal/server/server.go` & `internal/server/access.go`: Add `ResourceJSON func() ([]byte, error)` to `Deps`, route `GET /api/resource` (owner-only, guest returns 403, missing dep returns 503), and classify `"/api/resource": "usage"` in `accessRoutes`. Wire `ResourceJSON` in `internal/app/serve.go` using `radar.ResourceJSONBytes`.

### 4. `hqpane` Deduplication & `installRestoreClosedHook` Pacing
- `internal/hqpane/hqpane.go`:
  - Throttle `stampSeen(pane string)` writes with a mutex-guarded `(path, pane, at, modNs)` cache and `seenStampInterval = 30 * time.Second`. Skip disk writes when path/pane match, elapsed < 30s, and `os.Stat(path)` confirms the file still exists with the recorded `modNs`.
  - Add `CacheScope() func()` used exclusively by `hq.SlowTickEval()` (invalidated by `Stamp`/`Unstamp`/`ClearStamps`) so multiple slow-tick sensors share one `lister()` pass without breaking direct unit tests that mutate `lister` between calls.
- `internal/app/restore_closed.go` & `internal/app/serve.go`: Return `bool` from `installRestoreClosedHook(binary)` indicating verified presence/install. Add `maybeInstallRestoreClosedHook(binary string, now time.Time)` called from `serve.go` `OnSlowTick`, pacing re-verification to every 5 minutes once confirmed for the same binary (retrying immediately on failure).

### 5. Batched `native.Live` Process Inspection
- `internal/launchhost/agent.go` & `launchhost.go`: Add `ReadAgents(pids []int) map[int]AgentProcess` running a single bounded `ps -p pid1,pid2,... -o pid=,ppid=,lstart=,comm=` call with identical `LC_ALL=C`, `TZ=UTC`, and `lstart` parsing.
- `internal/native/native.go`: In `Live(now)`, collect candidate PIDs for exact-snapshot records (`ProcessStart != ""`, `PID > 1`, `kill(pid,0) != ESRCH`) and resolve them in one `readAgentProcesses(pids)` batch when `readAgentProcess` is not overridden by a unit test. Zero records incur zero `ps` forks.

## Part B — macOS Menu Bar (`macapp/Sources/GtmuxBar/`)

### 1. Pause Timers on Sleep (`AppDelegate.swift` & `ServerModeStore.swift`)
- Add `startResourceTimer()` in `AppDelegate`, add `stop()` / `resume()` on `ServerModeStore`, and stop both `resourceTimer` and `serverMode` on `screensDidSleepNotification` / `willSleepNotification` and resume them cleanly on wake.

### 2. Shared `URLSession`, Single Decode, and No-Op Publish Suppression
- `RadarSnapshotReader.swift`: Refactor `RadarSnapshotHTTP` to hold one reusable ephemeral `URLSession` + serial `OperationQueue` with per-task state keyed by `taskIdentifier` and a weak-owner delegate (zero retain cycle), reusing `RadarSnapshotHTTP.shared` across polls while preserving redirect-blocking, 200-only, and 4MB cap invariants.
- Add `captureAgents() -> [Agent]?`, `captureResource() -> ResourceReport?`, and `captureAwake() -> ServerModeStatus?` to `RadarSnapshotReader`, reading `/api/agents`, `/api/resource`, and `/api/awake` from local `gtmux serve` with single JSON decode and standalone CLI fallback (preserving the 2-arg `init(readHTTP:readCLI:)` behavior for existing tests).
- `AgentStore.swift` & `ServerModeStore.swift`: Suppress `@Published` writes when decoded snapshots equal the current state (after initial successful refresh and when not recovering from a failed read). Keep `NotificationManager.shared.reconcile` running on `AppDelegate`'s poll timer so lost-FSEvent recovery remains intact without triggering SwiftUI/AppKit redraws.
- `RemoteAccess.swift`: Raise `clientsStaleAfter` from `8` to `20`.

### 3. Breathing Cadence (`AppDelegate.swift`)
- Change `awakeTimer` interval from `0.125s` (8 FPS) to `0.5s` (2 FPS) with phase increment `0.5 / 2.4`.
