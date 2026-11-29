# Change: Decouple Server-Mode Heartbeat and Harden HQ Wake Reconciliation & Localized Notices

## Why

Live diagnostics on macOS uncovered three interrelated reliability and UX defects:
1. `serverModeTick()` ran behind `hq.SlowTickEval()` and `maybeBackstopSave()` inside the synchronous `OnSlowTick` loop, allowing a >120s slow-tick load spike to starve `servermode.Heartbeat()` and falsely trigger `sleepguard` (`stale-heartbeat` -> `服务器模式已结束`) while `gtmux serve` remained healthy.
2. Native HQ wake `submission-unknown` (`.native-uncertain`) records never reconciled against event receipts or subsequent confirmed wakes, and `st_dev` renumbering across macOS reboots stranded unparked `.sending` claims and blocked retirement, leaving permanent `Uncertain` debt (`First observed 2026-11-22...`). Meanwhile, an actively running >10m HQ turn triggered false `stalled` alarms every 15 minutes.
3. `internal/hq/wake_notice.go` lacked `i18n.Tr` localization (rendering English banners on `lang: "zh"` machines), emitted desktop popups for non-actionable `submission-unknown` records, and omitted a channel `AttentionID` / `hq-channel.attention` snapshot so macOS stacked duplicate banners and never withdrew resolved ones.

## What Changes

- Refresh the Server Mode heartbeat on `OnFastTick` (throttled to 15s using the local ownership stamp without spawning `pmset`/`ioreg`) and move `serverModeTick()` ahead of `hq.SlowTickEval()` in `OnSlowTick`.
- Tolerate mount device (`st_dev`) renumbering across OS reboots for hardlinked `.sending` and `.native-uncertain` claims sharing identical inode, ctime, and SHA-256 with their `.pin` anchor.
- Reconcile `.native-uncertain` wakes in `pruneTerminalWakeEvidence` when attested in `events.jsonl` or superseded by a later confirmed wake after a 5-minute settle window, advancing `wake-health-unknown-settled` so `submission-unknown` clears once zero uncertain wakes remain.
- Extend the queue stall threshold (`45m` vs `10m`) while HQ is actively mid-turn (`active/<pane>` fresh), suppress desktop banners for standalone `submission-unknown` bookkeeping, coalesce and auto-withdraw channel banners via `channel/wake-delivery` (`hq-channel.attention`), sweep legacy `HQ wake delivery needs attention` banners in `Gtmux.app`, and localize all HQ attention/wake notices via `i18n.Tr`.

## Surfaces

- **Terminal (`gtmux doctor` / `gtmux awake` / `gtmux serve`)**: Keeps Server Mode alive across heavy slow ticks and clears settled `HQ 唤醒投递` warnings in `gtmux doctor`.
- **Menu-Bar App (`macapp/`)**: Displays single coalesced, Chinese-localized HQ attention notifications when `lang: "zh"`, sweeps legacy unkeyed channel banners, and auto-withdraws resolved channel notices via `hq-channel.attention`.
- **Phone (`mobileapp/`)**: Receives stable `/api/awake` state without spurious `stale-heartbeat` drops during server load spikes.
- **iPad (`mobileapp/`)**: Receives stable `/api/awake` state without spurious `stale-heartbeat` drops.
- **Web (`/api/awake` & `/api/hq/workspace`)**: Preserves uninterrupted Server Mode status across slow-tick evaluations.
