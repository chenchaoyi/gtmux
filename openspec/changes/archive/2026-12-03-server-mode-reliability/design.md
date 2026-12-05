# Design: Server Mode Reliability Hardening

## Atomic State Writes & Dedicated Heartbeat Loop

- `internal/servermode` wraps `writeStamp`, `Heartbeat`, `HeartbeatIfOwnedAt`, and `clearStamp` with a package mutex and writes `state.json` via a temp file in `StateDir()`, `Sync()`, `Chmod(0o644)`, and `os.Rename()` so concurrent readers (`LoadState`, `sleepguard.sh`) never see a 0-byte or half-written file.
- `cmdServe` starts a lightweight `startServerModeHeartbeatLoop(ctx)` ticker (15s) that only calls `serverModeFastHeartbeat(time.Now())`, completely independent of `hub.run` and `OnSlowTick`.

## Lapse Confirmation & Observability

- `serverModeTick` tracks consecutive `StateLapsed` readings (`lapsedConfirmThreshold = 3`). Readings 1..2 emit `diag.Info("servermode.lapse_transient", ...)` and keep the stamp; reading 3 confirms the lapse, emits `diag.Warn("servermode.lapsed", ...)`, notifies once, and clears the stamp. `StateOn` and `StateOff` reset the counter; `StateUnknown` leaves it unchanged.
- `announceServerModeExit` records `diag.Warn("servermode.exit", ...)` whenever a new `last-exit.json` timestamp is observed so `gtmux logs` retains a full history across overwrites of `last-exit.json`.

## Guard Script & Menu-Bar Quit Safety

- `internal/servermode/guard.go` sets `staleSeconds = 300` (matching `StaleAfter = 300 * time.Second`) and `bootGraceSeconds = 900`, and captures `pmset -g ps` once while filtering `%` extraction to `InternalBattery` lines (matching `sample.go`).
- `macapp/Sources/GtmuxBar/AppDelegate.swift` extracts `ServerModeQuitChoice` with `.quitKeepingServerMode` as button 1 (default), `.turnOffAndQuit` as button 2, and `.cancel` as button 3.
