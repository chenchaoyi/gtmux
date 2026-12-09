# Design: Proactive HQ Phase 4 (Implicit Taste & Self-Calibration)

## Architecture & Invariants

### 1. Positive-Approval & Project-Focus Mining (`internal/mine` + `internal/hq/mine.go`)
- **Leaf preservation**: `internal/mine` remains a pure leaf package with zero imports of `internal/knowledge`.
- **Precision-first approval lexicon (`internal/mine/lexicon.go`)**:
  - `isApprovalShaped(line string) bool` matches explicit standing-preference phrases in Chinese and English (e.g., `"以后都"`, `"保持这样"`, `"就按这个"`, `"我偏好"`, `"always do"`, `"keep doing"`, `"from now on"`, `"i prefer"`).
  - Generic short acknowledgments (`"ok"`, `"好的"`, `"thanks"`, `"谢谢"`, `"可以"`, `"收到"`, `"行"`, `"nice"`, `"great"`, `"done"`, `"lgtm"`) MUST NOT match.
  - **Correction precedence**: `convo.human` evaluates `isCorrectionShaped(text)` BEFORE `isApprovalShaped(text)`. Mixed lines like `"不对，以后都用英文"` emit `KindCorrection`, never `KindApproval`.
  - **Same upstream guards**: `KindApproval` requires `spoke == true` (must follow an assistant reply), `at >= sinceUnix`, not in `machine` heads, and `utf8.RuneCountInString(text) <= pasteRunes`.
- **Project-focus ledger (`internal/mine/ledger.go`)**:
  - `ledger.Projects map[string]*projectTally` persisted atomically to `projects.json` alongside `sources.json`, `emitted.json`, and `errors.json`.
  - Every non-subtracted human turn with a non-empty `project` increments `Lines`, updates `LastAt`, and records `Session`.
  - `ledger.prune(now)` prunes projects with `LastAt < now - signatureTTL` (90 days).
  - `mine.Status` gains `TopProjects []ProjectFocus` sorted deterministically by `Lines` desc, `LastAt` desc, `Project` asc.
- **Spool routing (`internal/hq/mine.go`)**:
  - `spoolFromMined` maps `KindApproval` to `Topic: "best-practices"`, `Key: "best-practices/pref-mined-" + c.ID`, `Speaker: "user"`, preserving the exact 6 built-in topics pinned by `internal/knowledge/testdata/golden`.

### 2. Category Throttling & L2→L3 Graduation (`internal/advice`, `internal/app/advicecmd.go`, `internal/hq/distill.go`)
- **Graduation rule (`internal/advice/advice.go`)**:
  - `GraduateMinDecided = 5`, `GraduateRateFloor = 0.85`.
  - `AboutStats.EligibleForL3 = decided >= GraduateMinDecided && TakenRate >= GraduateRateFloor`.
  - Because `ThrottleRateFloor = 0.30 < GraduateRateFloor = 0.85`, `ShouldThrottle` and `EligibleForL3` are mathematically mutually exclusive.
  - `CalibrationSummary(stats []AboutStats) (throttled, eligible []string)` returns sorted category names for downstream consumers.
- **CLI surface (`internal/app/advicecmd.go`)**:
  - `gtmux advice --tally --json` emits `{ ...Tally, "byAbout": [...] }` (preserving all existing top-level JSON keys).
  - Human output renders per-category lines with `[throttle]` / `[L3-ready]` tags when categories exist.
- **Zero-change-preserving distill calibration (`internal/hq/distill.go`)**:
  - `distillSensor` calls `shouldDistill` FIRST. If `fire == false`, it returns without reading `advice.List()` or waking HQ.
  - Only when `shouldDistill` fires does `distillSensor` append `distillCalibrationHint(stats)` to the distill trigger reason/instruction so HQ recalibrates throttled categories and opens explicit `autonomy_upgrade` proposals for `EligibleForL3` categories. HQ NEVER silently self-promotes an action class to L3.

### 3. Preference-Drift Review in `knowledge dream` (`internal/knowledge/dream.go`)
- **Deterministic, model-free drift detection (`preferenceDriftSignals`)**:
  - Operates solely on live, non-sensitive entries with `Kind == KindPreference`.
  - **Overlap detection**: Two live preferences in the same normalized `AudienceRepo` scope (empty = global) overlap when they share at least one normalized tag OR at least two normalized significant title tokens (ASCII length >= 3 excluding common stopwords, or CJK sequences >= 2 runes). Both entries are flagged with `"preference drift: overlapping preference entries in same scope"`, with extra priority on the older entry so temporal supersession is evaluated first.
  - **Stale unreinforced detection**: A preference with `Hits == 0` and `max(At, HitLast) > 0 && now - max(At, HitLast) > 90*86400` is flagged with `"preference drift: stale unreinforced preference (>90d)"`.
- **Packet ID stability**: The temporal-supersession instruction is appended to `DreamPlan.Instructions` ONLY when at least one selected `DreamItem` carries a preference-drift reason, keeping non-preference dream packets bit-identical.
