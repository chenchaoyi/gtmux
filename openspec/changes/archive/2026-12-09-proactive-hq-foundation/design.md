# Design: Proactive HQ Phase 1 Foundation

See [docs/design/PROACTIVE-HQ.md](../../../../docs/design/PROACTIVE-HQ.md) (Chinese twin: [PROACTIVE-HQ.zh.md](../../../../docs/design/PROACTIVE-HQ.zh.md)) for the full 4-pillar architecture and Phase 1–4 roadmap.

## Phase 1 Component Decisions

1. **KB `KindPreference` without breaking the 6 canonical built-in topics**:
   - Add `KindPreference = "preference"` to `internal/knowledge/axes.go` (`Kinds`) and `legacyKind["preferences"] = KindPreference`.
   - Keep the 6 built-in topics untouched so existing golden index files and 6-topic navigation icons stay intact; users/HQ can file preference entries under `preferences` (custom topic) or any topic with `--kind preference`.
   - In `consult.go`, add `actionAliases` for `communicate`, `prioritize`, `propose`, and `escalate`. For `consultEligible`, `KindPreference` entries without explicit `Memory` scope are eligible for `role == "hq"` and excluded from generic `role == "worker"` dispatch echo so user taste stays HQ-focused unless explicitly marked `machine`/`repo`.

2. **`internal/advice` Category Stats & Auto-Throttle**:
   - `StatsByAbout(live []Advice, since int64) []AboutStats` groups advice by normalized `About` (falling back to `"general"` when blank), returning `Given`, `Taken`, `Declined`, `Moot`, `Open`, `TakenRate`, and `ShouldThrottle` (`Taken+Declined >= 5 && TakenRate < 0.30`).
   - `OpenOlderThan(live []Advice, cutoff int64) []Advice` surfaces unclosed advice older than a threshold for horizon reviews.

3. **Machine-Enforced `hqSchedule` (`internal/hqsurface/config.go`)**:
   - Config struct under `"hqSchedule"`: `QuietStart`, `QuietEnd`, `MorningBrief`, `EodBrief` (`HH:MM` 24h local time), `WeekendQuiet` (bool).
   - `InQuietHours(cfg, now)` supports both same-day windows (`13:00`–`14:00`) and overnight windows (`23:00`–`08:30`), plus weekend quiet (`Sat`/`Sun`).
   - `ResolveThresholdAt(now)` preserves precedence: env `GTMUX_SURFACE_TIER` / `GTMUX_QUIET` > manual `quiet: true` > active `hqSchedule` quiet hours (`SurfaceCritical`) > `surfaceTier` > `DefaultThreshold`.

4. **Zero-Token Neglect & Horizon Sensors (`internal/hq/`)**:
   - `spinwatch.go`: tracks continuous `working` start timestamp per non-HQ pane in memory (single-goroutine slow tick) + per-episode fired marker; fires `ClassStuckWorking` (`stuck·working`, `PriorityOutcome`, `GradeAttention`) once after `spinWatchThreshold = 25 * 60` seconds and clears when the pane leaves `working`.
   - `matterwatch.go`: reads `hqworkspace` briefings (best-effort, skips if no workspace store exists); selects open matters with `Health == "stale"` or `ClosureAudit == true` not notified in the last 24h; emits one coalesced `ClassMatterNeglect` (`matter·neglect`, `PriorityStanding`, `GradeAttention`) listing affected matter IDs/titles.
   - `horizon.go`: checks configured `morningBrief` and `eodBrief` slots (`HH:MM`, triggers within a 30m window once per local date+slot); skips completely during quiet hours or when there are zero open stale matters, zero waiting/spinning panes, zero overdue open advice (>24h), and zero unconsumed fleet events (`horizon·brief`, `PriorityStanding`, `GradeLedger`).

5. **Yield-to-Commander Guard (`internal/hq/yieldguard.go`)**:
   - Pure deterministic evaluator `CheckCommanderYield(req YieldRequest, snap YieldSnapshot) YieldVerdict` + live snapshot builder `GatherYieldSnapshot`:
     - Freshness TTL (`Now - PlannedAt > MaxAgeSec`, default 30s) → `plan-stale`
     - Newer user instruction in event journal (`LatestUserInstructionSeq > ObservedSeq`) → `user-instruction-after-plan`
     - Live pane status `working` or `waiting` → `pane-busy`
     - Unsubmitted draft or unreadable composer (`DraftPresent || !ComposerClear`) → `draft-or-unclear-composer`
     - Active human focus (`UserFocused && FocusIdleSec < ActiveFocusWindowSec`) → `active-user-focus`
   - Any yield returns `Yield: true` with a machine-readable `Reason` so L2 autonomous actions abort cleanly without fighting the user.
