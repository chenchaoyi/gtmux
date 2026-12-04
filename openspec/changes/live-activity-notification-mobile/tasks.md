# Tasks: Mobile Live Activity & Notification Overhaul

- [ ] Seal and commit `docs/test/designs/live-activity-notification-mobile.json` before modifying tests
- [ ] Upgrade iOS `GtmuxWidget`, `GtmuxActivityAttributes`, `LiveActivityModule`, and bundle all 9 agent icons
- [ ] Upgrade iOS `GtmuxNotificationService`, `AppDelegate`, `NotificationResponses`, and `NotificationResponsePayload`
- [ ] Upgrade Android `PushNotificationsModule.kt`, `index.android.ts`, and add JVM policy unit tests
- [ ] Upgrade RN `liveActivity.ts`, `activityItems.ts`, `AgentsContext.tsx`, `AppContext.tsx`, `App.tsx`, `push/index.ts`, `RadarPanel.tsx`, `types.ts`, `pairing/store.ts`, `api/client.ts`
- [ ] Add JS & Kotlin unit tests, run `npm run check`, `check-design.sh`, and archive OpenSpec change
