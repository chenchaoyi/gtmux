## ADDED Requirements

### Requirement: Proactive neglect and horizon sensors wake HQ with zero-change discipline
The wake protocol SHALL include `stuck·working` (outcome priority, attention grade), `matter·neglect` (standing priority, attention grade), and `horizon·brief` (standing priority, ledger grade), documented in CLI docs and taught in every shipped playbook language. Each sensor SHALL enforce per-episode or 24-hour deduplication, quiet-hour suppression for scheduled briefs, and strict zero-change silence when nothing needs attention.

#### Scenario: Continuously spinning worker alerts HQ once per episode
- **WHEN** a non-HQ pane remains continuously in `working` status past the 25-minute stall threshold
- **THEN** the sensor emits one `stuck·working` wake naming the pane and duration
- **AND** does not re-emit until the pane leaves `working` and starts a new episode

#### Scenario: Horizon brief stays completely silent when nothing needs attention
- **WHEN** a configured `morningBrief` time arrives during non-quiet hours and there are no stale matters, no waiting or spinning panes, no overdue open advice, and no unconsumed events
- **THEN** no `horizon·brief` wake is emitted
