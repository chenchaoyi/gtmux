# Proposal: Host-side Push Notification Snooze (`POST /api/push/snooze`)

## Why

The mobile notification quick action `SNOOZE_30M` previously muted a Mac by calling `setServerPushEnabled(target.url, false)` (which unregisters the device push token on the Mac) and scheduling an in-memory JavaScript `setTimeout` for 30 minutes to re-enable push. On iOS and Android, background quick-reply launches are suspended or killed by the OS shortly after the action completes, so the JS timer is lost and the Mac stays silently muted until the user manually notices and toggles notifications back on. Unregistering also stops silent badge syncs and Live Activity updates during the snooze window.

## What Changes

1. Add a persisted `snooze_until` Unix-second timestamp on `DeviceToken` in `internal/server/push.go` (`push-tokens.json`), managed via `PushManager.Snooze(deviceID, origin, token, durationSec, now)`.
2. Expose owner-only `POST /api/push/snooze` (`duration_sec` in `[0, 86400]`, optional caller-owned `token`) and surface active `snooze_until` on `GET /api/push/tokens`.
3. Suppress visible alert pushes (`waiting`, `done`, `error`, `hq-highlight`) for tokens whose `SnoozeUntil > now`, while continuing silent badge sync, silent dismiss, and Live Activity updates; automatically resume alerts once `SnoozeUntil <= now` without any client action.
4. Update mobile `GtmuxClient.snoozePush` and `RootPushListener`'s `SNOOZE_30M` handler to call `POST /api/push/snooze` across `[target.url, ...alts]`, cancelling any legacy in-memory snooze timer on `200`, falling back to legacy unregister+timer only on `404`/`405` (older Macs), and stopping cleanly on authoritative `400`/`401`/`403` without unregistering push.

## Surfaces

- **Terminal**: `gtmux serve` enforces and persists per-token snooze across restarts; master inspection via `GET /api/push/tokens` surfaces active `snooze_until`. No new interactive terminal CLI flag is added.
- **Menubar**: Unchanged; the macOS menu-bar app consumes local radar status and does not register mobile push tokens.
- **Phone**: `GtmuxClient.snoozePush` calls `POST /api/push/snooze` on `SNOOZE_30M` notification actions with alt-URL failover, preserving registration, silent badge sync, and Live Activity updates on current servers while retaining `404`/`405` fallback for older servers.
- **iPad**: Shares the React Native `GtmuxClient` and `RootPushListener` implementation with Phone and receives identical host-side snooze and legacy fallback behavior.
- **Web**: Unchanged; the Web UI does not register APNs/FCM push tokens.
