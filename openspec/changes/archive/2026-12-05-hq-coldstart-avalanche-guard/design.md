# Design: HQ Cold-Start and Long-Absence Avalanche Protection

## Architecture

Keep recovery semantics split cleanly into **incremental online supervision** versus **cold-start / long-absence snapshot rebuild**:

1. **Bootstrap anchoring (`internal/hq/bootstrap.go`, `internal/hqwake/tally.go`)**:
   - `seedHQ()` distinguishes a freshly created HQ home (`FreshHome == true` when `AGENTS.md` did not exist) from an existing home upgrade.
   - `bootstrapHQBaselines(now, latestSeq)` anchors only unset markers:
     - `hqwake.Consumed() == WatermarkUnset` → `hqwake.Consume(latestSeq)`
     - `readDistillMark() == (0, 0)` → `writeDistillMark(now, latestSeq)`
     - `readSelfCheckAt() == 0` → `writeSelfCheckAt(now)`
     - `hqwake.AnchorTick(now, latestSeq)` clears any pre-HQ tally and initializes `tick-seq`/`tick-time` if unset.
   - Existing installations with populated markers are never rewound or overwritten.

2. **Startup cooldown (`internal/hq/bootstrap.go`, `internal/hq/slowtick.go`)**:
   - `recordHQStarted(now)` writes `now` to `state.WorkflowPath("hqwake", "last-started")` on fresh spawn, revive, and chosen-pane (`--here`/`--pane`/`--split`) launches.
   - `inStartupCooldown(now)` returns true for 5 minutes (`hqStartupCooldown = 5 * time.Minute`).
   - `distillSensor`, `selfCheckSensor`, `mineSensor`, `hqSummaryTick`, and `unreadSensor` return early during cooldown. Urgent hook wakes bypass this gate completely.

3. **Unread catch-up rebuild cutoff (`internal/hq/unread.go`)**:
   - `unreadScan` tracks `OldestTs` (minimum non-zero `r.Ts` among counted debt records).
   - `unreadNeedsRebuild(t, now)` returns true when `t.Gap || t.N > 200 || (t.OldestTs > 0 && now-t.OldestTs >= 6*3600)`.
   - When true, `unreadSensorFor` emits a rebuild hint (`rebuild: gtmux digest --json → gtmux events --ack <MaxSeq>`) so HQ reconciles from live state in one turn instead of pulling thousands of obsolete events.

4. **Audited stale queue collapse (`internal/hqnudge/stale_collapse.go`, `internal/events/audit.go`)**:
   - Adds `events.DropExpiredOffline = "expired-offline"`.
   - `hqnudge.CollapseStaleOnStart(nowNano, 2*time.Hour)` acquires `lockQueue()`, inspects only ordinary pending `.txt` entries (never touching `.hqrelay`, `.hqwaiting`, `.hqrotation-brief`, `.sending`, `.stuck`, `.legacy-uncertain`, or `.refused`), checks age > `maxAge` and `isCollapsibleOfflineWake(line)` (transient process classes only; never `waiting`, `asks`, `crash`, `agent-relay`, `stuck·waiting`, `wake-degraded`, `self-rotate`), journals each dropped line via `events.AuditWakeDropped(events.DropExpiredOffline, ...)`, removes the file, and enqueues one compact summary line when `collapsed > 0`.

5. **Bounded automatic cold-start mining (`internal/hq/mine.go`)**:
   - On `mineSensor`'s automatic first pass (`mine.LastPassAt(mineDir()) == 0`), look back at most `mineAutoColdWindow = 24 * time.Hour` instead of 30 days, and cap appended candidates per automatic pass at `mineAutoCandidateCap = 15` (newest first by `At`). Manual `gtmux knowledge mine` CLI invocations retain their full 30d/`--since` behavior.
