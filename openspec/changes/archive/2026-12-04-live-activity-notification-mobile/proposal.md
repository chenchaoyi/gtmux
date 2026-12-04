# Proposal: Mobile Live Activity & Notification Overhaul

## Why

With PR #2051 and the updated Cloudflare push relay live, the server now emits aligned waiter headlines, `errored`/`bg`/`running` counts, per-item `paneId`/`agent`, `serverId`, `agentKey`, `promptId`, targeted silent `dismissPane` pushes, and iOS 17.2+ Push-to-Start intents. The mobile apps (iOS Widget/ActivityKit/NotificationService/AppDelegate, Android FCM/notifications, and React Native JS) must be upgraded to consume these fields and eliminate the remaining client-side P0/P1/P2 gaps: waiter sorting drift, unsubscribed `LiveActivity.onPushToken`, cold-start `stop()`/`getPushToken()` amnesia, unserialized ActivityKit calls, stale Dynamic Island / clock bugs, missing `error`/`bg` rendering, `PushBridge` unmounted on `ServersScreen`, Android `done` wiped by `badge=0`, missing iOS/Android brand icons, inline free-text reply, and deep-link navigation from Live Activities.

## What Changes

- **iOS Widget & ActivityKit (`GtmuxWidget`, `LiveActivityModule`)**: extend `GtmuxActivityAttributes` leniently (`errored`, `bg`, `running`, `waitingPane`, `waitingAgent`, `serverId`, `Item.paneId`, `Item.agent`); fix stale clock & Dynamic Island `isStale`/idle-0 bugs; bundle all 9 agent icons into `Assets.xcassets`; add `.widgetURL`/`Link` (`gtmux://pane?...`) deep links; serialize `start`/`update`/`end` via an actor queue; observe `activityStateUpdates` & `pushToStartTokenUpdates`; fall back to `Activity.activities` in `getPushToken()`; support per-server multi-host Live Activities.
- **iOS Notifications (`GtmuxNotificationService`, `AppDelegate`, `NotificationResponses`)**: render amber `!` for `kind == "error"` and composite bundled agent icons; add `UNTextInputNotificationAction` ("Reply…") + "Snooze 30m" action; handle silent `dismissPane` natively in `didReceiveRemoteNotification`; implement `didFailToRegisterForRemoteNotificationsWithError`; suppress foreground system banners only for the exact active `(server, pane)` while displaying `.banner`/`.list`/`.sound` for other panes/hosts.
- **Android Notifications & Status (`PushNotificationsModule.kt`, `index.android.ts`)**: accept `kind == "error"` and native sessions; cancel only waiting-channel notifications on `silent badge=0`; split into `gtmux-waiting` (`IMPORTANCE_HIGH`) & `gtmux-done` (`IMPORTANCE_LOW`) channels; remove `setOnlyAlertOnce(true)` on waiting/error; add `RemoteInput` inline reply, `setGroup(server)`, status accent color, cached FCM token, and ongoing fleet status notification parity; run `initial()` independently of `token()`, honor `AbortSignal`, respect per-server mute in allowlist, and evict tap nonces by timestamp.
- **React Native State & UI (`liveActivity.ts`, `activityItems.ts`, `AgentsContext.tsx`, `AppContext.tsx`, `App.tsx`, `push/`, `RadarPanel.tsx`, `types.ts`, `pairing/store.ts`)**: subscribe to `onPushToken`/`onPushToStartToken`/`onActivityStateChange`; remove brittle `if (started)` guards; sort waiters by `since` desc and exclude `statusOnlyDesktop`; lift `PushBridge` above `AgentsProvider` (works on `ServersScreen`); support `gtmux://pane?...` deep links, `serverId` routing, `target.alts` fallback + `prompt_id` on quick-reply, native session taps, ignoring `gtmux-test` taps, and a root tappable `<Banner>` with `'error'` styling.

## Surfaces

- **Terminal / CLI**: Unchanged (server contract already landed in PR #2051).
- **Menubar**: Unchanged.
- **Phone (iOS & Android)**: Full Live Activity, Dynamic Island, Lock Screen deep links, Notification Service Extension, foreground banner, inline reply, and Android channel/ongoing-status overhaul.
- **iPad**: Inherits shared RN `PushBridge`, root tappable `<Banner>`, `serverId` routing, and Live Activity / notification fixes.
- **Web**: Unchanged.
