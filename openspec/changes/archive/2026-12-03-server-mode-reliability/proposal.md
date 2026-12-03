# Change: Harden Server Mode Reliability Against Non-Battery False Exits

## Why

Production diagnostics and a full review of `internal/servermode`, `internal/app/servermodetick.go`, and `macapp/Sources/GtmuxBar/AppDelegate.swift` uncovered six remaining paths where Server Mode can unexpectedly turn off outside the 20% battery guardrail:

1. `state.json` is written non-atomically (`O_TRUNC`) while `OnFastTick` and async `OnSlowTick` read and write it concurrently, risking a truncated/corrupt stamp that halts heartbeats and triggers `stale-heartbeat`.
2. `serverModeFastHeartbeat` still runs inside `hub.run`'s single select loop alongside tmux/agent ticks, so a prolonged stall can starve the heartbeat.
3. A single transient `StateLapsed` reading immediately deletes `state.json` via `ClearStampForLapse()`, causing `sleepguard.sh` to execute `boot-reconcile` within 30s with no confirmation retry.
4. `staleSeconds = 120` (2m) and `bootGraceSeconds = 300` (5m) are tight for macOS reboots where root `sleepguard` starts at boot while user `LaunchAgent` `com.gtmux.serve` waits for desktop login.
5. `sleepguard.sh` parses the first `%` in `pmset -g ps` without filtering for `InternalBattery` (unlike Go's `parsePowerSource`), and Server Mode exit events are overwritten in `last-exit.json` without being logged to `gtmux` diagnostics.
6. The menu-bar Quit dialog puts "Turn off and quit" as the default Return-key button, making accidental Enter presses revoke Server Mode.

## What Changes

- Serialize and atomically replace `state.json` via temp-file + sync + rename under a mutex in `internal/servermode`.
- Run a dedicated context-scoped heartbeat goroutine in `gtmux serve` alongside the fast-tick refresh so hub stalls cannot starve `state.json`.
- Require 3 consecutive `StateLapsed` slow-tick samples before clearing the ownership stamp and notifying, logging transient vs confirmed lapses.
- Extend `StaleAfter` / `staleSeconds` to `300s` (5 min) and `bootGraceSeconds` to `900s` (15 min), filter `sleepguard.sh` charge parsing to `InternalBattery` from a single `pmset -g ps` call, and log every observed guard exit (`servermode.exit`) to `gtmux` diagnostics.
- Make "Quit anyway" the default first button in the menu-bar quit prompt when Server Mode is active, keeping "Turn off and quit" as an explicit second choice.

## Surfaces

- **Terminal (`gtmux serve` / `gtmux awake` / `gtmux logs`)**: Atomic heartbeat persistence, dedicated heartbeat loop, 3-sample lapse debounce, `servermode.exit` diagnostic log records, and widened guard grace windows on new `awake on` installs.
- **Menu-Bar App (`macapp/`)**: Quit dialog defaults to "Quit anyway" so pressing Return preserves Server Mode; "Turn off and quit" remains available explicitly.
- **Phone (`mobileapp/`)**: Receives stable `/api/awake` status without spurious lapse/stale drops during transient stalls or restarts.
- **iPad (`mobileapp/`)**: Same stable `/api/awake` status without spurious drops.
- **Web (`/api/awake`)**: Same stable Server Mode status and SSE `awake` events without transient false lapses.
