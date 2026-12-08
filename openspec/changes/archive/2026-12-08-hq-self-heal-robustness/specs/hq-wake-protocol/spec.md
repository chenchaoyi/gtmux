## ADDED Requirements

### Requirement: HQ wake channel auto-dismisses optional CLI feedback surveys safely

When an optional CLI feedback survey with a verified `Skip` or `Dismiss` option blocks the HQ composer across two agreeing frames (not in copy-mode, active, or waiting), gtmux SHALL auto-dismiss it under a bounded cooldown (1/30s, max 3/5m), re-verify an empty composer, journal `gtmux:audit:hq-survey-dismissed`, and report feedback-survey blocks accurately if dismissal cannot proceed.

#### Scenario: Survey blocking queued HQ wakes is dismissed and wakes drain

- **WHEN** HQ has queued wakes or a pending rotation and its pane shows a two-frame confirmed optional feedback survey with `[0] Skip`
- **THEN** gtmux sends the verified dismiss key, re-verifies an empty composer, appends `gtmux:audit:hq-survey-dismissed` (excluded from unread debt), and drains the queued wake or rotation

#### Scenario: Real approval or trust menus are never auto-dismissed

- **WHEN** the HQ pane shows a permission, approval, question, or folder trust menu
- **THEN** gtmux sends no dismiss keys and holds automatic input until the user responds

### Requirement: HQ wake vocabulary includes bounded transient recovery class

`hqwake.ClassHQRecover` (`hq-recover`) SHALL be a registered outcome-priority, attention-grade wake class documented in EN/ZH CLI docs and taught in the seeded EN/ZH HQ playbooks so HQ reconciles board, events, and workspace after an aborted turn.

#### Scenario: Recovery wake class is graded and prioritized consistently

- **WHEN** gtmux builds a `hq-recover` wake line
- **THEN** `PriorityOf` returns `PriorityOutcome`, `GradeOf` returns `GradeAttention`, and both EN and ZH playbooks and CLI docs document `hq-recover`
