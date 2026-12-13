# mobile-app (delta)

## ADDED Requirements

### Requirement: Cross-device Needs review section, toggles, and Detail auto-clear

On iPhone, iPad (`SplitShell`), and Android, the shared `RadarPanel` SHALL render an owner-only collapsible **Needs review / 待回看** section between **Waiting** and **Working** only when non-empty, lifting flagged non-waiting/non-working panes out of **Idle** (sorted by `review_at` descending) with a **Clear all** button, auto-dot vs `>= 14px` SVG bookmark badges, `RowSheet` toggle, and `DetailScreen` header toggle plus `auto_clear` on open (with `404`/`405` fallback).

#### Scenario: Mobile radar Needs review grouping, toggles, and auto-clear

- **WHEN** an owner opens Radar on iPhone, iPad, or Android with an `"auto"` unread idle pane
- **THEN** the pane appears once under **Needs review** between **Waiting** and **Working** with a **Clear all** header control
- **AND** opening the pane in `DetailScreen` fires `auto_clear` (returning cleanly on `404`/`405` legacy servers), while toggling manual bookmark in `RowSheet` or `DetailScreen` persists across opening until explicitly cleared
- **AND** guest connections never display **Needs review** or review-flag controls
