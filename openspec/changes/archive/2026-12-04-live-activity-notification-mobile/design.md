# Design: Mobile Live Activity & Notification Overhaul

## Architecture

1. **Backwards-compatible ActivityKit & WidgetKit contract**:
   - All new fields on `GtmuxActivityAttributes` (`serverId`) and `ContentState` (`errored`, `bg`, `running`, `waitingPane`, `waitingAgent`, `serverId`) and `Item` (`paneId`, `agent`) use `decodeIfPresent` with zero/empty defaults so older servers still decode cleanly.
   - `LiveActivityModule` serializes all `start`/`update`/`end` work through a Swift `actor` queue, keeps per-server `Activity` instances (keyed by `serverId` or `server` name), observes `activityStateUpdates` + `pushTokenUpdates` per activity, and observes iOS 17.2+ `Activity<GtmuxActivityAttributes>.pushToStartTokenUpdates`.
   - `GtmuxWidget` renders static elapsed text (never `.relative`) when `isStale(context)` is true, applies `isStale` to all Dynamic Island regions, avoids showing `"0"` on idle compact trailing, renders `errored` (amber `!`) and `bg` (amber hourglass), displays bundled agent icons, and links both the card (`.widgetURL`) and individual rows (`Link`) to `gtmux://pane?...`.
2. **Root-level Push & Deep-Link Bridge**:
   - `PushBridge` is mounted inside `Root` above the `!mac` early return so notification taps, `gtmux://pane?...` deep links, and background quick-replies/free-text replies work even on `ServersScreen` or headless launch.
   - `sourceForPush(servers, serverName, serverId)` matches by stable `serverId` first (learned from `/api/enroll` and backfilled from `/api/host`), falling back to unique `macName ?? name`.
   - Quick replies iterate `[target.url, ...(target.alts ?? [])]` and attach `prompt_id` so stale notifications return `409 Conflict` safely without mistyping.
3. **Foreground Suppression & Native Dismiss**:
   - JS pushes the currently focused `(serverId, serverName, pane)` to native (`GtmuxNotificationResponses.setActiveTarget` on iOS, `PushNotifications.setActiveTarget` on Android).
   - iOS `willPresent` suppresses `.banner`/`.list`/`.sound` ONLY when the notification matches the exact active `(server, pane)`; all other notifications show `[.banner, .list, .sound, .badge]` so cross-host and off-radar alerts never vanish.
   - iOS `didReceiveRemoteNotification` handles `dismissPane` natively via `UNUserNotificationCenter.removeDeliveredNotifications` even when the app is backgrounded/headless.
4. **Android Parity**:
   - Two channels (`gtmux-waiting` HIGH for `waiting`/`error`, `gtmux-done` LOW for `done`), `setGroup(server)`, status accent colors, `RemoteInput` inline reply via BroadcastReceiver/Activity trampoline, ongoing fleet status notification synced from `LiveActivity` JS bridge, `silent badge=0` scoped strictly to waiting-channel notifications, and timestamp-ordered tap nonce eviction.
