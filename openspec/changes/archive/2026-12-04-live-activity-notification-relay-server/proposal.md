# Proposal: Harden Live Activity & Notification Relay and Server

## Why

An end-to-end audit of gtmux's Live Activity and Notification stack uncovered high-impact bugs and reliability gaps in the Go server and push relays:
- Multiple waiting agents mismatch headline vs `items[0]` sorting, corrupting timers and dropping/duplicating rows.
- Remote Live Activity `event: "end"` omits `dismissal-date`, leaving `"Waiting for server…"` on the Lock Screen for up to 4 hours, while empty fleets keep refreshing `0/0/0`.
- Concurrent Live Activity pushes race out of order with relay-stamped timestamps; `gtmux devices --forget-push` leaves Live Activity tokens active; `activityFails` is never surfaced in `gtmux doctor`.
- `OnTally` fires `silent badge=0` on every non-waiting tally change, wiping Android `"done"` notifications and clobbering multi-host badges; iOS `apns-collapse-id` collides across Macs on `%N`.
- Errored and background-running (`bg`) sessions are invisible on Live Activities; resolved waiting notifications are never dismissed on the phone; waiting option notifications omit the prompt headline and lack `prompt_id` safety verification on `/api/send`; re-nudges repeat infinitely every 5 minutes; and Live Activities lack iOS 17.2+ push-to-start support.

## What Changes

1. **Backwards-compatible APNs & FCM relay contract (`relay-worker/`, `relay/`, `api/testdata/apns-contract.json`)**:
   - Live Activity: add optional source `timestamp`, `dismissalDate` (`dismissal-date`), `priority` (`5`/`10`), `relevanceScore` (`relevance-score`), and push-to-start `event: "start"` with `attributesType` + `attributes` + optional `alert`; empty `event` defaults to `"update"`.
   - Alerts/Silent: add optional `threadId` (`aps.thread-id`), `interruptionLevel` (`aps.interruption-level`), `expiration` (`apns-expiration`), `sound`, `agentKey`, `serverId`, `sessionId`, `homeId`, `promptId`, `errorText`, `dismissPane`, and top-level FCM `android.collapse_key`.
2. **Go Server Live Activity & Notification overhaul (`internal/server/`, `internal/app/`, `internal/prompt/`)**:
   - Align waiter headline and `items[0]` sorting (`Since` desc); include `Errored`, `Bg`, `Running`, `WaitingPane`, `WaitingAgent`, `Items[].PaneID`, `Items[].Agent` with APNs 4KB payload truncation.
   - Serialize & coalesce per-token Live Activity pushes with source timestamps, priority `5` heartbeats, `dismissal-date: now` on `end` and empty-fleet dismissal, same-device token eviction, unicast initial sync, `--forget-push` cleanup, and persisted iOS 17.2+ Push-to-Start registration (`POST /api/push/activity-start`).
   - Surface `activityFails`/`pushFails` in `GET /api/push/tokens` and `gtmux doctor`.
   - Scope `apns-collapse-id` by server identity; send `pushBadge` only when `t.Waiting` changes; emit targeted silent dismiss (`dismissPane`) when a waiting pane resolves; fan out pushes concurrently; cap re-nudge cadence (`5m -> 15m -> 30m`, max 3); prepend `prompt.PromptHeadline` in `optionsBody`; and verify optional `prompt_id` on `POST /api/send` (returning `409 Conflict` if the prompt changed).

## Surfaces

- **Terminal**: `gtmux doctor` and `gtmux devices --forget-push` surface push/Live Activity failures and fully clear activity + start tokens; `serve` sends richer, safer intents.
- **Menubar**: Consumes updated `/api/push/tokens` diagnostics cleanly; no breaking UI changes.
- **Phone**: Receives accurate multi-waiter Live Activity tallies (with `error`/`bg`), immediate `end` dismissal, Push-to-Start support, non-colliding multi-host collapse IDs, targeted waiting-dismiss pushes, prompt headlines in approval alerts, and `prompt_id`-guarded quick replies.
- **iPad**: Shares the same push and Live Activity server/relay protocol as Phone.
- **Web**: SSE `alert` events retain backwards-compatible fields (`kind: "error"`, `error_text`, `prompt_id`) with zero breaking changes.
