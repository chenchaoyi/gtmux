# Design: Serve, radar, slow-tick, and server-mode CPU and I/O efficiency

## Context

Phase 1 eliminated the 56 MiB workspace JSON churn. Phase 2 targets the remaining baseline CPU, subprocess spawning, and file I/O hotspots inside `gtmux serve`'s 1.5s radar loop, 3s fast tick, and 20s slow tick.

## Decisions

### 1. `selfRotateSensor` pacing gate before probes (`internal/hq/selfrotate.go`)
- Check `st := readRotateState(); st.CheckedAt != 0 && now-st.CheckedAt < cfg.SelfRotateCheckSec` at the top of `selfRotateSensor(now)` before calling `hqpane.Find()`, `hqSessionRef()`, `ctxFracFor()`, or `transcript.FirstMessageTime()`.
- Inject package-level probe hooks (`selfRotateFindPane`, `selfRotateCtxFrac`, `selfRotateFirstMsg`) so deterministic tests verify 0 probes on gated ticks.

### 2. `servermode` static probe caching & deduplicated `ioreg` (`internal/servermode/`)
- Cache `osVersion()` (`sw_vers -productVersion`) and `settingRecognized()` (`pmset -a disablesleep 1`) per process (protected by mutex + cache flag, with test reset hooks) since OS version and power-tool argument support do not change while a process is running.
- In `Current()`, pass the already-queried `known` boolean from `ReadSleepDisabled()` into `supportedWithReadback(known)` instead of invoking a second `ioreg` subprocess.

### 3. Stat-validated radar and transcript caches
- `internal/radar/agents.go`:
  - `BuiltinIconPath(key)`: cache `(path, size, modNs, perm)` after first verification so steady polls perform 1 `os.Lstat` and 0 `os.ReadFile`/`bytes.Equal`.
  - `LoadProfiles()`: cache `agents.json` by `(path, exists, size, modNs)` so steady polls perform 0 `os.ReadFile`/`json.Unmarshal`.
  - `gitInfo(cwd)`: cache `(cwd -> project, headPath, headSize, headModNs, branch)` with 1 `os.Stat(headPath)` check on hit, falling back to full directory walk on miss or changed stat.
  - `procCacheTTL`: adjust from `2s` to `4s` (still strictly below `cpuStaleSec = 6s` and matching `frameActiveSec = 4s`), halving full-table `ps -axo` spawns on a 1.5s radar cadence.
- `internal/transcript/`:
  - Add bounded stat-validated `(path, size, modNs)` caches for:
    - `readAgyAnnotationTitle` (`agy.go`)
    - `agyLastMessageError` (`agy.go`)
    - `lastMessageTimeInFile` (`transcript.go`)
    - `codexLastTurnEventIn` (`codex.go`)
  - Every cache caps its map size (e.g., 512 entries) to prevent unbounded memory growth.

### 4. Process-local `frame/` and `cpu/` tracking with change-driven flush (`internal/state/`)
- `PaneFrameWorking` and `PaneCPUWorking` maintain a bounded process-local cache keyed by `(dir, pane)`.
- When the cached entry is fresh (`now >= prevPoll && now-prevPoll <= staleSec`), compute state from memory without `os.ReadFile`.
- Flush to disk immediately whenever the hash/working state or significant CPU delta changes, or once every 3s (`flushIntervalSec = 3`, strictly below `staleSec = 6`) so external CLI processes always observe a fresh baseline while eliminating redundant `open + ftruncate + write` churn on static idle panes.
- Cache is automatically bypassed if an external file's mtime is newer than the in-memory `lastFlushedAt` (or on isolated new temp dirs).

### 5. Slow-tick and fast-tick deduplication
- `internal/hq/slowtick.go`: use `radar.CachedAgents()` in `SlowTickEval` so the 20s slow tick reuses the 1.5s SSE hub snapshot instead of forcing a duplicate full `GatherAgents()`.
- `internal/hqnudge/wake_evidence.go`: when `acceptedWakeDir()` is empty, throttle `pruneTerminalWakeEvidence(now)` to once every 60 seconds (`emptyPruneInterval = 60s`), eliminating 20 flock/readdir cycles per minute when no wakes are pending.

### 6. CI-safe deterministic performance guards
- Every optimization ships with deterministic counter-based unit tests (subprocess call counts, file read/decode counts, disk write counts) that execute in milliseconds under `go test -race` without wall-clock timing assumptions.
