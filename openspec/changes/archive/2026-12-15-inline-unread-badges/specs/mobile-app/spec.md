## MODIFIED Requirements

### Requirement: Cross-device Needs review section, toggles, and Detail auto-clear

On iPhone, iPad, and Android, `RadarPanel` SHALL keep flagged sessions inside `Waiting`, `Errored`, `Working`, and `Idle` without a separate **Needs review** section. In owner mode, flagged **Idle** rows SHALL sort first by `review_at` descending with auto-dot vs `>= 14px` SVG bookmark badges, a **Clear all** button on the **Idle** header when unread items exist, `RowSheet` toggle, and `DetailScreen` toggle plus `auto_clear`. Guests SHALL see none.

#### Scenario: Mobile radar Needs review grouping, toggles, and auto-clear

- **WHEN** an owner opens the mobile app with flagged idle panes
- **THEN** flagged panes appear at the top of **Idle** (with no separate `needs_review` section) with inline unread/bookmark badges and a **Clear all** control on the **Idle** header
- **AND** guest connections never display unread badges or review-flag controls
