# menu-bar-app (delta)

## ADDED Requirements

### Requirement: Dynamic Needs review section and review flag actions in macOS menu bar

The macOS menu bar app SHALL decode `needs_review`, `review_source`, and `review_at` on `Agent` rows and render a collapsible **Needs review / 待回看** section between **Waiting** and **Working** only when non-empty, lifting flagged non-waiting/non-working panes out of **Idle** (sorted by `review_at` descending) with a **Clear all / 全部已看** action, distinct auto-dot vs `bookmark.fill` badges, context-menu toggles, and `auto_clear` on click/focus.

#### Scenario: Needs review section grouping, indicators, and auto-clear on focus

- **WHEN** an idle pane has `needs_review: true`
- **THEN** it appears once in the collapsible **Needs review** section between **Waiting** and **Working** and does not duplicate in **Idle**
- **AND** clicking an `"auto"` flagged row invokes `POST /api/review-flag` with `action: "auto_clear"` while `"manual"` flags persist until explicitly cleared or cleared via **Clear all**
- **AND** when no panes are eligible for **Needs review**, the section is omitted
