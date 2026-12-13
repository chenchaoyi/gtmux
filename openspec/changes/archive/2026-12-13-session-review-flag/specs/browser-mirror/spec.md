# browser-mirror (delta)

## ADDED Requirements

### Requirement: Owner-only Needs review section and toggles in Web mirror

In owner mode, the Web mirror SHALL render a collapsible **Needs review / 待回看** section between **Waiting** and **Working** only when non-empty, lifting flagged non-waiting/non-working panes out of **Idle** (sorted by `review_at` descending) with a **Clear all / 全部已看** action, distinct auto-dot vs `>= 14px` SVG bookmark icons, mark/clear toggles, and `auto_clear` on viewing an `"auto"` pane. Guest views SHALL hide the section and controls.

#### Scenario: Owner Web review section and guest isolation

- **WHEN** an owner views the Web radar with flagged idle sessions
- **THEN** the **Needs review** section appears between **Waiting** and **Working** with a **Clear all** action and no duplicate rows in **Idle**, and opening an `"auto"` session sends `auto_clear`
- **AND** when a guest views a shared Web link, no **Needs review** section, badges, or review-flag mutation controls are rendered
