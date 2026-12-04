# Design: Live Activity & Notification Relay and Server Overhaul

## Relay Wire Contract (`relay-worker/` + `relay/`)

All new fields are strictly optional and omitted from APNs/FCM output when unset, preserving 100% compatibility with existing `api/testdata/apns-contract.json` fixtures and v1.0.234 clients.

### Live Activity APNs
- `event`: non-empty string, defaulting empty/omitted to `"update"`. Supports `"start"`, `"update"`, `"end"`.
- `timestamp`: source observation epoch seconds when positive; otherwise relay `nowSec`.
- `dismissalDate`: emitted as `aps["dismissal-date"]` when positive.
- `relevanceScore`: emitted as `aps["relevance-score"]` when number in `[0, 100]`.
- `attributesType` & `attributes`: emitted on `event == "start"` as `aps["attributes-type"]` and `aps["attributes"]`, plus optional `aps["alert"]`.
- `priority`: `apns-priority` header (`"5"` or `"10"`, defaulting to `"10"`).

### Alert & Silent APNs / FCM
- APNs: optional `aps["thread-id"]`, `aps["interruption-level"]`, `apns-expiration` header, optional `sound: "none"` omission, and optional top-level keys (`agentKey`, `serverId`, `sessionId`, `homeId`, `promptId`, `errorText`, `dismissPane`).
- FCM: sets top-level `android.collapse_key` when `collapseId` is present; forwards optional string fields in `data`.

## Go Server (`internal/server/` + `internal/app/` + `internal/prompt/`)

1. **Waiter Headline & Tally Parity**:
   - `hub.tick()` sorts `waiters` by `Since` descending before selecting `WaitingTitle`, `WaitingSession`, `WaitingPane`, `WaitingAgent`, guaranteeing headline == `Items[0]`.
   - `AgentStatus` carries `Bg`, `BgCount`, `BgText` from `radar.Pane`.
   - `Tally` adds `Errored`, `Bg`, `Running`, `WaitingPane`, `WaitingAgent`; `TallyItem` adds `PaneID`, `Agent`.
   - `PushLiveActivity` truncates strings to keep serialized `ContentState` strictly below 3,200 bytes.
2. **Per-Token Serialized Live Activity Delivery & Lifecycle**:
   - Per-token worker coalesces pending updates (latest wins) so rapid transitions never arrive out of order.
   - `PushLiveActivityBeat` sends with `Priority: 5`; state transitions send with `Priority: 10`.
   - Empty fleet (`waiting+working+idle+errored+bg == 0`) sends `Event: "end", DismissalDate: now` instead of `0/0/0` updates; `UnregisterActivity` likewise sends `DismissalDate: now`.
   - `RegisterActivityFor` evicts older activity tokens for the same `deviceID` and unicasts the current tally only to the newly registered token.
   - `POST /api/push/activity-start` persists `ActivityStartToken` on the device's `DeviceToken` record; when active work starts for a device with no active `activityToken`, `PushManager` sends `Event: "start"` (rate-limited per device).
   - `Forget()` clears matching `activityTokens` and `ActivityStartToken`.
3. **Notification Precision & Safety**:
   - `OnTally` tracks `lastBadgeWaiting` and calls `pushBadge(t.Waiting)` only when `t.Waiting` actually changes.
   - When a waiting pane transitions out of `waiting`, `hub.tick()` invokes `onWaitingResolved` to emit a targeted `Silent: true, Pane: pane, DismissPane: pane` push.
   - `alertCollapseID` scopes pane IDs with a short hash of `serverID`/`serverName` so `%N` never collides across Macs.
   - Re-nudge backoff steps `5m -> 15m -> 30m` and caps at 3 re-nudges per waiting episode (reset when pane leaves `waiting`).
   - `optionsBody` prepends `prompt.PromptHeadline(text)` above numbered options; `PushIntent.PromptID` carries a deterministic prompt hash, and `POST /api/send` rejects mismatched `prompt_id` with `409 Conflict`.
   - `dispatch` and `pushBadge` fan out concurrently across devices (bounded concurrency) and track `pushFails` / `lastPushFailAt` alongside `activityFails` / `lastFailAt` in `/api/push/tokens` and `gtmux doctor`.
