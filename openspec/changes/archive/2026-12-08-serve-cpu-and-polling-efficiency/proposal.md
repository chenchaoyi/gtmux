# Proposal: Serve, radar, slow-tick, and server-mode CPU and I/O efficiency

## Why

Live profiling and periodic-loop auditing of `gtmux serve` (v1.0.247) identified high baseline CPU, subprocess spawning, and disk I/O even when the fleet is idle:

1. **`selfRotateSensor` pre-gate bug**: Runs `hqpane.Find()`, `usage.ForSession` (1 MiB tail JSONL parse), and `transcript.FirstMessageTime` (64 KiB + Codex glob) every 20s BEFORE checking its 300s pacing gate, discarding 93% of the work.
2. **Uncached `servermode` static probes**: `servermode.Current()` spawns 6 subprocesses every 20s (including uncached `sw_vers`, `pmset -a disablesleep 1`, and a duplicate `ioreg`) even when Server Mode is off.
3. **Uncached 1.5s radar file I/O**: Every 1.5s poll re-reads full built-in PNG icons (`BuiltinIconPath`), re-reads `agents.json` (`LoadProfiles`), walks up to 64 directories for `.git/HEAD` (`gitInfo`), re-reads 256 KiB transcript tails (`agyLastMessageError`, `codexLastTurnEventIn`) and 64 KiB tails (`LastMessageTime`), re-parses `.pbtxt` (`AgySessionTitle`), and truncates/rewrites `frame/<pane>` + `cpu/<pane>` files on every poll.
4. **Slow-tick and fast-tick duplication**: `SlowTickEval` bypasses `radar.CachedAgents()` and calls `hqpane.Find()` multiple times per tick; `ObserveWakeEvidence` acquires the `wake-terminal-prune` flock every 3s even when `acceptedWakeDir()` is empty.

## What Changes

- **Gate `selfRotateSensor` before expensive probes** (`internal/hq/selfrotate.go`).
- **Cache static platform probes and deduplicate `ioreg`** in `internal/servermode/support.go` and `internal/servermode/servermode.go`.
- **Add stat-validated caches** in `internal/radar/agents.go` (`BuiltinIconPath`, `LoadProfiles`, `gitInfo`) and `internal/transcript/` (`AgySessionTitle`, `agyLastMessageError`, `lastMessageTimeInFile`, `codexLastTurnEventIn`), and align `procCacheTTL` to 4s.
- **Add process-local caching + write throttling** in `internal/state/frame.go` and `internal/state/cpu.go` (immediate flush on change, 3s throttle on unchanged heartbeats, keeping cross-process baselines well within the 6s stale window).
- **Eliminate duplicate slow/fast-tick work** in `internal/hq/slowtick.go` (reuse `radar.CachedAgents()`), `internal/hqpane/hqpane.go` (1s short-lived Find cache), and `internal/hqnudge/wake_evidence.go` (60s throttle for empty-dir terminal wake pruning).
- **Add deterministic CI-safe performance regression guards** across `internal/hq`, `internal/servermode`, `internal/radar`, `internal/transcript`, `internal/state`, and `internal/hqnudge`.

## Surfaces

- **terminal / CLI**: Faster `gtmux agents`, `gtmux awake`, and `gtmux serve` with lower baseline CPU and `tmux`/`ps` load; no CLI contract changes.
- **macOS menubar (`GtmuxBar`)**: Lower host CPU and thermal load from background `gtmux serve`; no UI contract change.
- **phone / iPad (mobileapp)**: Same `/api/agents`, `/api/events`, and `/api/awake` contracts with steadier server responsiveness.
- **Web**: Same HTTP/SSE contracts with reduced host CPU pressure.

## Impact

- Affected packages: `internal/hq`, `internal/hqpane`, `internal/hqnudge`, `internal/servermode`, `internal/radar`, `internal/transcript`, `internal/state`.
- Documentation: bilingual performance architecture & CI guard guide (`docs/design/performance-guards.md` + `docs/design/performance-guards.zh.md`).
