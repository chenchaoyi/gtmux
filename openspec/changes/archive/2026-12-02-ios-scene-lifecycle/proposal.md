# Proposal: Clean iOS Scene Lifecycle Foundation

## Why
Apps built with iOS 27 SDK require a `UIWindowScene`-owned window to launch on iOS 27 and to support resizable/foldable iPhone windows (including iPhone Duo). App Store Connect also requires iOS 27 SDK starting April 2027. Adopting the single-window scene lifecycle cleanly now establishes the maintainable foundation for iOS 27 and subsequent Duo adaptation without touching unrelated device code paths or adding fragile cloud simulator harnesses.

## What Changes
- **Single-window `UIScene` lifecycle (`Info.plist`, `AppDelegate.swift`)**: Configure `UIApplicationSceneManifest` with `SceneDelegate` owning `UIWindow(windowScene:)` while `AppDelegate` keeps `RCTReactNativeFactory` for bridge lifetime, including headless background notification launches.
- **Native scene notification & link buffering (`NotificationResponsePayload.swift`, `NotificationResponses.swift`, `NotificationResponses.m`)**: Buffer cold/warm notification responses and scene links until JS acknowledges them, retain UIKit completion handlers across async quick replies, and expose `currentSceneMetrics` for visual safe-area bootstrap.
- **Shared viewport & surface bootstrap (`windowMetrics.tsx`, `WorkspaceSurface.tsx`, `push/index.ts`, `UsageWidgetBridge.tsx`, `App.tsx`)**: Measure live root layout uniformly across all devices, start non-visual push handling independently of safe-area delivery, deduplicate scene/delegate notification receipts, and gate cross-server notification navigation with generation checks.

## Surfaces
- **terminal**: No change.
- **menubar**: No change.
- **phone**: Adopts single-window `UIScene` lifecycle, buffered notification/link handoff, and live root viewport metrics (shared across ordinary iPhone and future iPhone Duo).
- **iPad**: Shares the exact same `UIScene` lifecycle and viewport measurement with zero device-specific branching.
- **Web**: No change.

## Capabilities
### New Capabilities
- None.

### Modified Capabilities
- `mobile-app`: Adopt single-window iOS `UIScene` lifecycle, buffered notification/link handoff, and live scene viewport measurement shared across iPhone and iPad.

## Impact
- Clean, minimal iOS native & shared React Native lifecycle layer (`mobileapp/ios/GtmuxMobile/*`, `mobileapp/App.tsx`, `mobileapp/src/ui/windowMetrics.tsx`, `mobileapp/src/ui/WorkspaceSurface.tsx`, `mobileapp/src/push/index.ts`, `mobileapp/src/usage/UsageWidgetBridge.tsx`) plus Swift & Jest unit regressions.
- Supersedes stalled draft PR #1825 without introducing flaky cloud Appium jobs; compiles cleanly on both Xcode 26.3 CI and Xcode 27.2.
