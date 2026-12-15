## MODIFIED Requirements

### Requirement: Owner-only Needs review section and toggles in Web mirror

In owner mode, the Web mirror SHALL keep flagged sessions inside existing execution-state sections (`Waiting`, `Errored`, `Working`, `Idle`) without a separate **Needs review** section. Flagged **Idle** rows SHALL sort first by `review_at` descending with auto-dot vs `>= 14px` SVG bookmark icons, a **Clear all / 全部已看** control on the **Idle** header when unread items exist, mark/clear toggles, and `auto_clear` on viewing `"auto"` panes. Guest views SHALL hide badges and controls.

#### Scenario: Owner Web review section and guest isolation

- **WHEN** an owner views the Web radar with flagged idle sessions
- **THEN** flagged idle panes appear at the top of **Idle** (with no separate `needs_review` section) alongside a **Clear all** action on the **Idle** header, and opening an `"auto"` session sends `auto_clear`
- **AND** when a guest views a shared Web link, no unread badges or review-flag mutation controls are rendered
