# Tasks: Host-side Push Notification Snooze

- [x] Record and seal test design (`docs/test/designs/server-push-snooze-and-send-id.json`) before writing test code.
- [x] Update `api/contract.md` with `POST /api/push/snooze` and active `snooze_until` on `GET /api/push/tokens`.
- [x] Implement `DeviceToken.SnoozeUntil`, `PushManager.Snooze`, alert gating (`dispatch`, `PushHQHighlight`), `handlePushSnooze`, route registration, access audit mapping, and `GET /api/push/tokens` `snooze_until` output.
- [x] Add Go `-race` unit and HTTP tests in `internal/server/push_snooze_test.go`.
- [x] Implement `GtmuxClient.snoozePush`, `demoClient.ts` exclusion, and `RootPushListener` `SNOOZE_30M` host-side snooze with alt failover and `404`/`405` legacy fallback in `mobileapp/`.
- [x] Update/add mobile Jest tests in `mobileapp/src/api/client.test.ts` and `mobileapp/src/reliability/MobileReliabilityP1.test.tsx`.
- [x] Validate and archive the OpenSpec change (`server-push-snooze`) in this PR.
