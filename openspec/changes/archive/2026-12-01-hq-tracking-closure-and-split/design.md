# Design: HQ Tracking Closure Discipline and On-Hold Grouping

## Backend (`internal/hqworkspace`)

1. **Hold persistence metadata (`GoalHold`)**:
   - Add optional `Since int64` (`json:"since,omitempty"`) and `Extensions int` (`json:"extensions,omitempty"`) on `GoalHold`.
   - In `assess()` when `decision == "responsibility"` saves a `Hold`:
     - If the previous `m.Responsibility.Hold` has the same `Kind`, preserve `Since` (falling back to `m.AssessmentAt`, `m.UpdatedAt`, `m.CreatedAt`, or `at` for legacy records) and increment `Extensions` when `Kind == "external"` and `NextCheck > old.NextCheck`.
     - Otherwise initialize `Since = at`, `Extensions = 0`.
2. **Closure-audit verdict**:
   - Constants: `HoldAuditMaxExtensions = 2`, `HoldAuditMaxAgeSeconds = 7 * 24 * 3600`.
   - Add `ClosureAudit bool` (`json:"closure_audit,omitempty"`) to `GoalStatus` and `MatterBriefing`, plus `HoldKind string` (`json:"hold_kind,omitempty"`) and `HoldExtensions int` (`json:"hold_extensions,omitempty"`) to `MatterBriefing`.
   - When an external hold expires (`h.NextCheck <= now`) and `h.Extensions >= HoldAuditMaxExtensions || (holdSince > 0 && now-holdSince >= HoldAuditMaxAgeSeconds)`, `GoalResponsibility` returns `State: "owes-hq"` with `ClosureAudit: true` and an explicit audit reason.
   - `buildMatterBriefing` also sets `ClosureAudit: true` when an open external hold already exceeds those bounds so humans see the staleness immediately.
3. **Overview split (`overview.go`)**:
   - Add `OnHold []OverviewItem` (`json:"on_hold,omitempty"`) to `Overview`.
   - Helper `IsHeld(m Matter) bool`: `m.State == "open" && m.Responsibility != nil && m.Responsibility.Hold != nil`.
   - `BuildOverview` routes unheld `open` matters into `Following` (up to 3) and held `open` matters into `OnHold` (up to 3), preserving full backward compatibility for unheld open matters.

## HQ Playbook v73 (`internal/hq/playbook/{en,zh}/workspace.md`)

- Bump `hqPlaybookVersion = 73` and record its fingerprint in `internal/hq/hq.go`.
- Clarify closure rules in both languages:
  - Standard engineering goals reach `completed` once code is merged, CI passes, and the requested release/local install/mobile build link is delivered — unless the user explicitly requested holding open for personal device acceptance.
  - Historical version tasks already covered by a newer shipped release with no remaining defect close as `completed` citing the superseding release.
  - Unchanged `hold=external` matters MUST NOT be silently extended past 2 rechecks or 7 days (`closure_audit: true`); HQ must either close with evidence or consolidate stale holds into one `request-input` asking the user to confirm batch archiving.

## Three UI Surfaces (macOS, Mobile, Web)

- Consistent classification rule on all three surfaces:
  - `Following` (`正在跟进`): `state == "open"` and no active `responsibility.hold`.
  - `On hold` (`等待与暂缓`): `state == "open"` and `responsibility.hold != nil`, **collapsed by default** with count badge, expandable on demand.
  - Status labels distinguish `external` (`Waiting externally` / `等待外部`), `paused` (`Paused` / `已暂缓`), and `refused` (`On hold` / `已暂停`).
- macOS uses `expandedSections` alongside existing `collapsedSections` so `.matters(.onHold)` defaults to collapsed without altering `collapsedSections` semantics for existing sections.
