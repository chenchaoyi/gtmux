# Proposal: Phase 3 Hidden Performance Gaps (Go Core + macOS Menu Bar)

## Why

After Phase 1 (HQ workspace compaction & zero-rewrite idle scans) and Phase 2 (self-rotate gating, servermode/radar/transcript/state caches), several hidden steady-state polling bottlenecks remain in both `gtmux serve` (Go core) and `GtmuxBar` (macOS menu bar):

1. **Duplicate Codex frontend verification & per-gather storms**: `CodexFrontendForPaneReadiness` runs `frontendProof(f, false)` and `frontendProof(f, true)` back-to-back (duplicating `frontendProcess(f.BridgePID)`), and `gatherAgentsScoped` re-queries `resume.LoadLive` / `boundResume` / `CodexFrontendForPane` 4–6× per pane on every 1.5s radar tick.
2. **Idle `dshfeed` disk churn**: `dshfeed.Reconciler.Tick` performs an atomic temp-file+rename `saveProgress` write every 3 seconds per `dsh` attachment even when zero bytes were appended.
3. **Unthrottled `remote-clients.json` heartbeats**: `hub.tick()` rewrites `remote-clients.json` every 1.5s whenever an SSE client is connected.
4. **Repeated `hqpane.Find()`, `last-seen-hq` writes, and `installRestoreClosedHook` probes**: Slow-tick sensors call `hqpane.Find()` multiple times per tick (each running `tmux list-panes` and rewriting `last-seen-hq`), and `installRestoreClosedHook` runs `tmux show-hooks` every 20s forever once verified.
5. **Per-record `ps` forks in `native.Live`**: Exact-snapshot native sessions fork one `ps -p` subprocess per record on every radar gather.
6. **macOS Menu Bar steady-state churn**: `GtmuxBar` leaves `resourceTimer` and `ServerModeStore` timers running during display/system sleep, allocates+invalidates a new `URLSession` + `OperationQueue` every 1.5s, double-decodes `[Agent]`, publishes unchanged `@Published` arrays (triggering redundant SwiftUI/AppKit icon redraws), forks CLI processes for `resource` and `awake` even when local `gtmux serve` is running, and runs `awakeTimer` at 8 FPS instead of 2 FPS.

## What Changes

- Deduplicate `BridgePID` verification inside `CodexFrontendForPaneReadiness` and cache `LoadLive` / `boundResume` / `CodexFrontendForPane` per `gatherAgentsScoped` pass (including `applyHQThreadTitles`).
- Skip `dshfeed.saveProgress` when progress is unchanged on idle ticks.
- Throttle steady-state `hub.tick()` `onClients` heartbeats to 5s (strictly below legacy 8s menu-bar staleness; raise menu-bar `clientsStaleAfter` to 20s) while keeping immediate connect/disconnect emissions.
- Throttle `hqpane.stampSeen` disk writes to at most once per 30s (immediate refresh on pane/path/mtime change), add a scoped `hqpane.CacheScope` for `SlowTickEval`, and pace `maybeInstallRestoreClosedHook` to re-check every 5 minutes once confirmed.
- Batch live exact-snapshot PID verification in `native.Live` into a single `launchhost.ReadAgents` `ps -p pid1,pid2,...` call.
- Expose owner-only `GET /api/resource` in `gtmux serve`, and update `GtmuxBar` to reuse local `gtmux serve` for `/api/resource` and `/api/awake`, reuse a single ephemeral `URLSession`, decode `[Agent]` once, suppress no-op `@Published` updates on unchanged polls, pause `resourceTimer` and `ServerModeStore` on sleep, and lower `awakeTimer` cadence from 8 FPS to 2 FPS.
- Add deterministic CI performance regression guards (`SPR-007`..`SPR-012`) and update `docs/design/performance-guards.{md,zh.md}`.

## Surfaces

- `terminal`: CLI radar (`agents`, `digest`, `resource`, `awake`) and `gtmux serve` benefit from fewer `ps`/`tmux` subprocesses, zero-rewrite idle `dshfeed`, throttled `remote-clients.json` / `last-seen-hq` writes, and owner-only `GET /api/resource`.
- `menubar`: `GtmuxBar` pauses resource/awake timers on sleep, reuses one `URLSession`, eliminates double `[Agent]` decode and no-op SwiftUI publishes, reads `/api/resource` and `/api/awake` from local `gtmux serve` with CLI fallback, raises `clientsStaleAfter` to 20s, and runs `awakeTimer` at 2 FPS.
- `phone`: No breaking API or UI changes; SSE/push behavior is preserved with lower host CPU load.
- `iPad`: No breaking API or UI changes; shares the same mobile client and serve contract.
- `Web`: No breaking API or UI changes; owner sessions may also read `GET /api/resource` (guest sessions remain forbidden with 403).
