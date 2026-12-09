# Proposal: HQ Cold-Start and Long-Absence Avalanche Protection

## Why

When a user has used `gtmux` for weeks without ever starting HQ and runs `gtmux hq` for the first time, or reopens HQ after turning it off for days/weeks, multiple independent sensors and backlogs fire simultaneously:

1. **First-time cold-start maintenance storm**: `distillSensor` (`lastAt=0, lastSeq=0`) immediately scans the entire event log from `seq 0` and fires a historical `distill` wake; `selfCheckSensor` (`lastCheck=0`) immediately fires a `self-check` wake; and `mineSensor` immediately scans 30 days of local agent transcripts and floods `pending-distill`.
2. **Long-absence unread flood**: If `consumed-seq` was written weeks ago and thousands of obsolete events remain inside the 20 MB event log without rotating out (no sequence gap), `unreadSensor` instructs HQ to pull raw history via `gtmux events --since-seq <old> --json`, overwhelming HQ's context window with stale history.
3. **Stale offline queue replay**: Transient process wakes queued during the 2-hour `SeenWindow` after quitting HQ (up to 200 entries) replay in 8-line batches across 10–25 turns on return, even though their state is obsolete.
4. **Minute-zero sensor collision**: Standing maintenance wakes (`distill`, `self-check`, `tick`, `unread`) fire on the first 20-second slow tick right on top of the startup briefing.

## What Changes

1. **Fresh bootstrap baseline anchoring**: When `seedHQ()` initializes a brand-new HQ home, anchor unset baselines (`consumed-seq`, `last-distill`, `last-self-check`, and tick markers) to `(now, latestSeq)` so pre-HQ history is never treated as owed work.
2. **Startup cooldown window**: Record HQ launch/revive timestamps (`last-started`) and defer low-priority standing/maintenance sensors (`distill`, `self-check`, `mine`, `tick`, `unread`) for 5 minutes after startup while keeping urgent real-time wakes (`waiting`, `asks`, `crash`, `agent-relay`) active.
3. **Long-absence unread rebuild cutoff**: Extend `unreadSensor` to switch from raw `pull: gtmux events --since-seq` to snapshot `rebuild: gtmux digest --json → gtmux events --ack <seq>` whenever unconsumed debt exceeds 200 events or its oldest unconsumed event is at least 6 hours old (in addition to sequence gaps).
4. **Audited stale transient queue collapse on HQ start/revive**: Collapse ordinary transient process wakes older than 2 hours (`done`, `goal-changed`, `new-session`, `tick`, `unread`, `resolved`, `reap-suggest`, standing warnings) into one summary notice while journaling every collapsed entry with `DropExpiredOffline` (`expired-offline`) and preserving urgent/protected entries (`waiting`, `asks`, `crash`, `agent-relay`, `.hqrelay`, `.hqwaiting`, `.hqrotation-brief`).
5. **Bounded automatic first-pass transcript mining**: Limit automatic `mineSensor` cold-start lookback to 24 hours and cap appended candidates per automatic pass to 15 (keeping newest), while leaving manual `gtmux knowledge mine --since ...` unchanged.

## Surfaces

- **Terminal / CLI**: `gtmux hq` startup/revive and `gtmux serve` slow-tick sensors apply fresh bootstrap anchoring, 5-minute startup cooldown, long-absence rebuild hints, audited stale queue collapse, and bounded automatic mining.
- **macOS menu-bar app**: No UI change; inherits clean HQ startup and fewer false backlog alerts from the Go core.
- **Phone (iOS/Android)**: No UI change; inherits accurate HQ status and clean startup behavior from the Go core.
- **iPad**: No UI change; inherits accurate HQ status and clean startup behavior from the Go core.
- **Web**: No UI change; inherits accurate HQ status and clean startup behavior from the Go core.
