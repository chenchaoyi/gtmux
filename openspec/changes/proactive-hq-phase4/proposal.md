# Proactive HQ Phase 4: Implicit Taste & Self-Calibration

## Why
Phases 1–3 established explicit preference storage, first-class Proposals, presence/breakpoint gating, HQ dynamic pushes, offline git hygiene, opt-in PR/CI probing, and conditional `GoalHold`. Two gaps remain before HQ truly operates as a self-calibrating personal chief of staff:

1. **Implicit taste & focus mining**: `internal/mine` currently captures only negative reactions (corrections) and recurring shell errors. Standing positive preferences stated in passing ("keep doing X", "以后都用这种方式") and which repositories the commander actively focuses on are discarded.
2. **Self-calibration & temporal preference hygiene**: `advice.StatsByAbout` computes a `<30%` throttle flag, but neither `gtmux advice --tally` nor `distillSensor` surfaces category throttling or L2→L3 autonomy graduation readiness (`>=85%` over `>=5` decided outcomes). Meanwhile, `knowledge dream` does not flag overlapping or stale (>90d unreinforced) `KindPreference` entries for temporal supersession.

## What Changes
- **Positive-approval & repo-focus mining (`internal/mine`, `internal/hq/mine.go`)**:
  - Add `mine.KindApproval = "approval"` and a bilingual standing-preference lexicon (`isApprovalShaped`) that strictly excludes low-signal acknowledgments ("ok", "好的", "thanks", "可以") while preserving correction precedence when both cues appear.
  - Track per-project human activity (`ProjectFocus`) in the miner ledger (`projects.json`), pruned on the same 90-day TTL as `errors.json`, and expose `TopProjects` in `mine.Status` and `gtmux knowledge mine --status`.
  - Route `KindApproval` leads in `spoolFromMined` into the existing `"best-practices"` topic (`Key: "best-practices/pref-mined-" + c.ID`) without breaking `internal/mine`'s leaf isolation or `internal/knowledge`'s golden 6-topic index.
- **Category throttling & L2→L3 graduation prompts (`internal/advice`, `internal/app/advicecmd.go`, `internal/hq/distill.go`)**:
  - Add `EligibleForL3` (`Decided >= 5 && TakenRate >= 0.85`, mutually exclusive with `ShouldThrottle`) and `CalibrationSummary` to `internal/advice`.
  - Surface per-category `ByAbout` stats (with throttle / L3-ready indicators) in `gtmux advice --tally` (both human and backward-compatible `--json` output).
  - Append a bounded calibration hint (`throttle:...` / `l3-prompt:...`) to `distillSensor` wakes strictly after the zero-change gate fires (never waking on calibration alone, and never silently auto-promoting to L3).
- **Preference-drift review in `knowledge dream` (`internal/knowledge/dream.go`)**:
  - Flag live non-sensitive `KindPreference` entries that overlap within the same scope (shared `AudienceRepo` + overlapping tags or title tokens) or are stale and unreinforced (`>90d` with `Hits == 0`) with concrete `preference drift` reasons and priority boost, plus an additive temporal-supersession instruction only when preference-drift items appear in the packet.
- **Playbook v83 & Bilingual Docs**:
  - Bump `hqPlaybookVersion` to `83` (en + zh + fingerprint) covering mined preference leads, category throttle discipline, explicit L2→L3 graduation proposals (never silent promotion), and preference-drift reconciliation in `knowledge dream`.
  - Mark Phase 4 as **Implemented** in `docs/design/PROACTIVE-HQ.{md,zh.md}` and document `PBT-027` in `docs/test/PBT.{md,zh.md}`.

## Surfaces
- **Terminal / CLI**: `gtmux knowledge mine --status` renders top human-focus projects (`TopProjects`); `gtmux advice --tally [--json]` renders per-category acceptance stats with `[throttle]` and `[L3-ready]` calibration indicators; `gtmux knowledge dream plan` includes preference-drift review reasons.
- **macOS Menu-Bar App**: No new UI chrome required; automatically receives calibrated Proposals (including `autonomy_upgrade` proposals prompted by L2→L3 eligibility) through the Phase 2 Proposal Tray.
- **iOS / Android Phone**: No new mobile code required; receives calibrated Proposals and respects category throttling and L2→L3 graduation proposals through the Phase 2 Proposal Tray.
- **iPad**: Same shared mobile client behavior as Phone; displays calibrated Proposals and `autonomy_upgrade` cards via the Phase 2 Proposal Tray.
- **Web**: No new frontend code required; displays calibrated Proposals and `autonomy_upgrade` cards via the Phase 2 HQ Overview Proposal Tray.

## Impact
- Pure Go core + playbook + bilingual documentation change (zero CGO, zero external dependencies, strict leaf architecture preserved: `internal/mine` never imports `internal/knowledge`).
- All JSON additions are strictly additive and backward-compatible.
