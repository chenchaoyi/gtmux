## ADDED Requirements

### Requirement: Relay supports full Live Activity lifecycle, source timestamps, and rich alert headers
Both `relay-worker/` and `relay/` SHALL emit identical APNs and FCM payloads for optional Live Activity fields (`event` start/update/end, source `timestamp`, `dismissal-date`, `relevance-score`, `attributes-type`, `attributes`, `apns-priority` 5/10) and alert fields (`thread-id`, `interruption-level`, `apns-expiration`, `android.collapse_key`, `agentKey`, `serverId`, `sessionId`, `homeId`, `promptId`, `errorText`, `dismissPane`), omitting unset optional keys for backwards compatibility.

#### Scenario: Live Activity end and start intents match across Worker and Go relay
- **WHEN** `event: "end"` includes `dismissalDate` or `event: "start"` includes `attributesType` and `attributes`
- **THEN** `relay-worker` and `relay` emit identical `aps` payloads and `apns-priority` headers

#### Scenario: FCM alert includes collapseId and error kind
- **WHEN** an Android `PushIntent` sets `kind: "error"` and `collapseId`
- **THEN** both relays set `android.collapse_key` alongside `data.collapseId` and preserve `data.kind = "error"`

### Requirement: Server Live Activity delivery is ordered, bounded, and lifecycle-complete
`hub` and `PushManager` SHALL sort waiters by recency so headline fields match `Items[0]`, bound `errored`/`bg`/`running` and `paneId`/`agent` within APNs size limits, serialize per-token updates with source timestamps, end with `dismissal-date` on unregister or empty fleet, evict prior same-device tokens, clear tokens on `Forget`, support Push-to-Start (`POST /api/push/activity-start`), and expose failure counters in `/api/push/tokens` and `doctor`.

#### Scenario: Two waiting agents keep headline, timer, and items aligned
- **WHEN** two agents are waiting with different `Since` timestamps
- **THEN** `Tally.WaitingSession`, `Tally.WaitingTitle`, `Tally.WaitingPane`, and `Tally.Items[0]` all refer to the same most-recent waiter

#### Scenario: Empty fleet or unregister dismisses the Lock Screen card immediately
- **WHEN** all worker sessions exit or `UnregisterActivity` is called
- **THEN** `PushManager` sends `event: "end"` with `dismissalDate` set to current time instead of refreshing a `0/0/0` state

### Requirement: Notifications isolate multi-host collapse IDs, avoid badge storms, dismiss resolved prompts, and guard quick replies
`PushManager` and `hub` SHALL scope `apns-collapse-id` by server identity, emit silent `pushBadge` only when `Waiting` changes, send targeted `dismissPane` silent pushes when a waiting pane resolves, step and cap re-nudges (`5m -> 15m -> 30m`, max 3), prepend the prompt headline above numbered choices in `optionsBody`, and reject `POST /api/send` with `409 Conflict` when a supplied `prompt_id` no longer matches the pane's current prompt.

#### Scenario: Working-to-idle transition with unchanged zero waiting count does not emit silent badge zero
- **WHEN** a worker finishes (`working -> idle`) while `Waiting` stays `0`
- **THEN** `done` alert is dispatched without an extra `pushBadge(0)` silent push

#### Scenario: Resolved waiting pane emits targeted silent dismiss
- **WHEN** a waiting pane transitions to `working` or `idle`
- **THEN** `PushManager` sends a targeted `silent: true` push with `dismissPane` set to that pane

#### Scenario: Quick reply with stale prompt_id is refused
- **WHEN** `POST /api/send` carries a `prompt_id` that does not match the pane's live waiting prompt
- **THEN** the server responds `409 Conflict` without typing into the pane
