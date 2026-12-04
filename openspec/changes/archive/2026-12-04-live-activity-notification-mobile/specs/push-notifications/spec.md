## ADDED Requirements

### Requirement: Mobile Live Activity aligns state, lifecycle, Push-to-Start, and deep links
The iOS Widget, ActivityKit module, and RN Live Activity layer SHALL sort waiters by recency, exclude `statusOnlyDesktop` rows, render `errored`/`bg`/`running` and bundled agent icons, freeze timers and dim Dynamic Island when stale, avoid idle `0` in compact trailing, serialize ActivityKit lifecycle calls, subscribe to `onPushToken`/`onPushToStartToken`/`activityStateUpdates`, support multi-host cards, and deep-link card/row taps via `gtmux://pane?...`.

#### Scenario: Waiter headline and items stay aligned while statusOnlyDesktop rows are excluded
- **WHEN** multiple workers are waiting and a `statusOnlyDesktop` session is present
- **THEN** `buildActivityItems` and `AgentsContext` exclude the status-only desktop row and align headline fields with the most-recent waiter in `items[0]`

#### Scenario: Cold-start stop and token lookup never rely solely on JS memory flags
- **WHEN** the app restarts after a crash with an existing Live Activity still on the Lock Screen
- **THEN** `LiveActivity.stop()` invokes native `end()` and `getPushToken()` falls back to `Activity.activities`

### Requirement: Mobile notifications handle errors, native sessions, inline reply, foreground targeting, and Android parity
The iOS and Android notification layers SHALL render `kind == "error"` distinctly, support native sessions without tmux panes, ignore `gtmux-test` taps, keep `PushBridge` active on `ServersScreen`, route by `serverId` first, fall back across `alts` with `prompt_id` on quick/inline replies, natively dismiss resolved waiting banners, suppress foreground banners only for the exact active pane, and on Android use split HIGH/LOW channels where `silent badge=0` never cancels `done`/`error` alerts.

#### Scenario: Android silent badge zero preserves done and error notifications
- **WHEN** Android receives a silent `badge=0` push for a server that has an active `done` or `error` notification
- **THEN** only waiting-channel notifications for that server are canceled while `done` and `error` notifications remain visible

#### Scenario: Multi-host notification routes by stable serverId and ignores gtmux-test taps
- **WHEN** two paired Macs share a display name and a push arrives with `serverId`, or a user taps a `gtmux-test` sample notification
- **THEN** `sourceForPush` resolves the exact Mac via `serverId`, and tapping `gtmux-test` does not navigate to a broken pane screen
