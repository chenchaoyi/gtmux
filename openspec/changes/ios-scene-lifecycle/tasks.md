# Tasks: Clean iOS Scene Lifecycle Foundation

- [ ] 1. Add `UIApplicationSceneManifest` to `mobileapp/ios/GtmuxMobile/Info.plist`, add `NotificationResponsePayload.swift`, `NotificationResponses.swift`, `NotificationResponses.m` (and register in `project.pbxproj`), and adopt `SceneDelegate` in `AppDelegate.swift`.
- [ ] 2. Add `mobileapp/src/ui/windowMetrics.tsx` and `mobileapp/src/ui/WorkspaceSurface.tsx`, and wire `layout.ts` / `AnchoredMenu.tsx` to `windowMetrics`.
- [ ] 3. Update `mobileapp/src/push/index.ts`, `mobileapp/src/usage/UsageWidgetBridge.tsx`, and `mobileapp/App.tsx` with scene-safe response draining/dedup/acknowledgement, scene link draining, `WorkspaceSurface` + `WindowMetricsProvider`, and generation-checked `usePaneIntent`.
- [ ] 4. Add Swift native checks (`NotificationResponsePayloadChecks.swift`) and Jest unit tests (`windowMetrics.test.tsx`, `WorkspaceSurface.test.tsx`, `App.sceneLifecycle.test.tsx`, `push/launchNotification.test.ts`, `UsageWidgetBridge.test.tsx`), map selectors in `docs/test/implementations.json`, and refresh test design.
- [ ] 5. Archive OpenSpec change `ios-scene-lifecycle`, run `cd mobileapp && npm run check`, Swift checks, and `./scripts/check-design.sh`.
