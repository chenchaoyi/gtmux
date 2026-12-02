# Design: Clean iOS Scene Lifecycle Foundation

## Architectural Principles
- **One shared path for all iOS devices**: Ordinary iPhone, iPad, and foldable iPhone Duo share the exact same `SceneDelegate`, `WindowMetricsProvider`, `WorkspaceSurface`, notification buffer, and `UsageWidgetBridge` link draining — zero device-model forks.
- **Production-only native code**: Omit simulator-only file-tracing hacks; keep native Swift files focused, concise, and testable directly with Swift unit checks.

## 1. Native Scene Ownership (`Info.plist`, `AppDelegate.swift`)
- Declare single-window `UIApplicationSceneManifest` (`UIApplicationSupportsMultipleScenes: false`) bound to `$(PRODUCT_MODULE_NAME).SceneDelegate`.
- `AppDelegate` creates and retains `ReactNativeDelegate` and `RCTReactNativeFactory`, handles APNs registration and `UNUserNotificationCenterDelegate` callbacks, and can start a headless React root view if a background notification arrives before any scene connects.
- `SceneDelegate` creates `UIWindow(windowScene:)`, makes it key before starting/attaching React Native (so `RCTDeviceInfo` observes the scene window's frame), forwards cold/warm URLs and `NSUserActivity` links, and queues warm `gtmux://usage` links or headless-attached scene links via `SceneLinkBuffer`.

## 2. Native Response & Link Buffers (`NotificationResponsePayload.swift`, `NotificationResponses.swift`, `NotificationResponses.m`)
- `NotificationResponseBuffer`: thread-safe bounded queue (128) deduplicated by `(gtmuxResponseId, actionIdentifier)`; entries stay queued until JS explicitly calls `acknowledge(id, action)`.
- `NotificationResponseCompletions`: retains UIKit's `completionHandler` across async background quick replies with a 20s bounded timeout and safe race between expiry and JS acknowledgement.
- `SceneLinkBuffer`: bounded queue (32) emitting `gtmuxSceneLinksAvailable` via `RCTEventEmitter` until JS calls `acknowledgeSceneLink(id)`.
- `currentSceneMetrics`: returns live key scene window `frame` and `safeAreaInsets` so `WorkspaceSurface` can mount visual `SafeAreaProvider` immediately once a scene window is live while non-visual background push handling runs without waiting for safe-area insets.

## 3. Shared JS Layer (`windowMetrics.tsx`, `WorkspaceSurface.tsx`, `push/index.ts`, `UsageWidgetBridge.tsx`, `App.tsx`)
- `WindowMetricsProvider` wraps the root view with an `onLayout` observer and exposes `useWindowDimensions()` merging live root dimensions with native scale/fontScale; `src/ui/layout.ts` and `src/ui/AnchoredMenu.tsx` read from it directly.
- `WorkspaceSurface` mounts non-visual background services alongside safe-area-gated visual UI.
- `setupPush` accepts an optional `AbortSignal`, drains `GtmuxNotificationResponses.drain()`, deduplicates receipts across native drain / event / initial-notification paths, and acknowledges only after async quick-reply completion.
- `App.tsx` uses generation-checked `usePaneIntent()` so cross-server notification taps wait for `selectServer` to settle and stale completions never hijack a newer server selection.
- `UsageWidgetBridge` drains pending scene links on mount, event, and foreground transitions while keeping all existing usage retry/failure/unsupported handling intact.
