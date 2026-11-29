# Design: Server-Mode Heartbeat Decoupling & HQ Wake Reconciliation / Notice Hardening

## 1. Independent Server-Mode Liveness (`internal/servermode` + `internal/app`)

- Add `servermode.RefreshHeartbeatIfOwned(now time.Time) bool`: reads `StatePath()` (`state.json`); if `Record.Since > 0` and `now.Unix() - Record.HeartbeatAt >= 15`, updates `HeartbeatAt` atomically without invoking `pmset` or `ioreg`.
- Call `serverModeFastHeartbeat()` from `serve`'s 3-second `OnFastTick` (throttled via atomic timestamp to every 15s) AND place `serverModeTick()` first in `OnSlowTick` so subprocess stalls in `hq.SlowTickEval()` cannot starve the 120-second `sleepguard` window.

## 2. Reboot-Safe Hardlink Validation & Uncertain Wake Settlement (`internal/hqnudge`)

- **Mount device renumbering (`st_dev`)**: On macOS reboots, APFS can assign a new `st_dev` while preserving `st_ino`, `ctime`, and file bytes. Extend `nativeAnchor`, `validateNativeClaim`, and `retireMatchingUncertainIntents` with `sameInodeAcrossDeviceChange(savedID, liveID)` ONLY when the `.pin` hardlink and the queue leaf (`.sending` or `.native-uncertain`) share the exact same live `FileID`, `ChangedAt`, and `SHA256`.
- **Active uncertain reconciliation**: Inside `pruneTerminalWakeEvidence(now)`:
  1. Scan recent `events.jsonl` records for `#<batch-id>` (`UserPromptSubmit` or `gtmux:audit:wake-delivered`); positively attested `uncertain` intents archive immediately (`reason: "confirmed-by-event-receipt"`).
  2. For replaceable/watermark-backed wakes (`tick`, `unread`, `resource·warn`, `goal-changed`, `done`, `self-check`, `self-rotate`, or `.k-*` keyed entries) aged `>= 5m` whose `submittedSec < wake-health-confirmed`, archive the intent and `.native-uncertain` file into `terminal-archive.jsonl` (`reason: "superseded-after-confirmed-wake"`).
  3. When zero `.native-uncertain` files and zero `outcome == "uncertain"` intents remain on disk, write `wake-health-unknown-settled` so `ReadHealth` clears `submission-unknown` once `confirmed > LastAt`.
- **Busy HQ turn stall grace**: While HQ's `active/<pane>` marker is fresh (`< 45m`), `ReadHealth` and `Degraded` use `busyStaleQueueSecs = 45 * 60` instead of `10 * 60` so normal long HQ turns do not raise false `stalled` alarms.

## 3. Coalesced, Auto-Withdrawn, Bilingual HQ Notices (`internal/hq`, `internal/notify`, `macapp`)

- Omit standalone `submission-unknown` / `terminal-submission-unknown` from `watchWakeHealth` alerts (historical uncertainty stays in `ReadHealth` / `gtmux doctor` and `act.wake.outcome.unknown` logs without paging the user unless an active channel block occurs).
- Register `"channel"` in `notify.SyncAttention` (`hq-channel.attention`) and `NotificationManager.swift` (`attentionScopes` + `obsoleteLegacyAttention`), using `AttentionID: "channel/wake-delivery"` so channel notices update in place and auto-withdraw upon recovery.
- Wrap all titles, summaries, held-cause descriptions, and `wakeIssueAdvice` / workspace / relay messages in `i18n.Tr(en, zh)`.
