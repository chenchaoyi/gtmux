# Design: Host-side Push Notification Snooze

## Data Model & Persistence

`DeviceToken` gains `SnoozeUntil int64` (`json:"snooze_until,omitempty"`), stored atomically in `~/.config/gtmux/push-tokens.json` via the existing `PushManager.persist` generation-gated writer.

- When `Register` refreshes an already-registered token for the same owner (`DeviceID` and `Origin`), an active `prev.SnoozeUntil > now` is preserved so routine foreground re-registration does not cancel an active snooze.
- `handleRegister` explicitly clears any client-supplied `SnoozeUntil` from the request body so only `/api/push/snooze` mutates snooze state.

## Ownership & Isolation

`POST /api/push/snooze` requires an owner bearer token (`s.fullOnly`, returning `403` to guest share links) and `Cache-Control: no-store`.

Caller ownership is derived server-side from the authenticated bearer token:
- Paired device bearer: matches only tokens where `d.DeviceID == dev.ID`.
- Master bearer (when not resolved to a paired device): matches only tokens where `d.Origin == "master"`.
- Unattributed tokens match neither caller.

If `token` is supplied in the request body, it must be non-empty and `<= 512` bytes, and only that token is updated if owned by the caller. If `token` is omitted, all registered tokens owned by the caller are updated. Paired device A can never snooze or unsnooze paired device B's tokens even by guessing B's token string (`matched: 0`).

## Validation & Bounds

- Method must be `POST` (else `405`).
- Body size is bounded by `maxJSONControlBodyBytes` (`64 KiB`); oversized payloads return `413`, malformed JSON or trailing tokens return `400`.
- `duration_sec` is required (`*int`); values `< 0` or `> 86400` (`maxPushSnoozeSec`) return `400`.
- `duration_sec == 0` clears `SnoozeUntil` to `0` immediately.
- Response (`200`): `{"ok": true, "snooze_until": <unix_sec_or_0>, "duration_sec": <int>, "matched": <int>}`.
- `GET /api/push/tokens` includes `snooze_until` only while `d.SnoozeUntil > now`.

## Delivery Gating

- Visible alert emitters (`PushManager.dispatch` for `waiting`/`done`/`error`, and `PushManager.PushHQHighlight` for `hq-highlight`) skip any token where `d.SnoozeUntil > now`.
- Once `now >= d.SnoozeUntil`, visible alert delivery resumes automatically with zero client call.
- Non-alert sync paths (`pushBadge`, `pushDismissPane`, `PushLiveActivity*`) and explicit `Test()` pushes remain active while snoozed so badges and Lock Screen cards stay accurate.

## Mobile Client Integration

- `GtmuxClient.snoozePush(durationSec, token?, signal?)` sends `POST /api/push/snooze` and returns `{ok, status, snoozeUntil?, matched?, unsupported?}` where `unsupported` is `true` only on HTTP `404` or `405`.
- `RootPushListener` handles `SNOOZE_30M` by iterating `[target.url, ...alts]` with `snoozePush(1800, currentPushToken)`:
  - `200 ok`: cancels any existing legacy `snoozeTimers` entry for `target.url`, does not call `setServerPushEnabled(false)`, and schedules no JS timer.
  - `404`/`405`: falls back to the legacy `setServerPushEnabled(target.url, false)` + 30m timer for backward compatibility with older Macs.
  - Other `4xx` (`400`/`401`/`403`): stops trying alts cleanly without unregistering push.
  - Network/5xx errors: tries the next alt URL.
