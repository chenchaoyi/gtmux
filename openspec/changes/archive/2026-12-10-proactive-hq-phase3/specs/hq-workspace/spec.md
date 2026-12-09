## ADDED Requirements

### Requirement: Event-Driven Conditional GoalHold
External `GoalHold` records MUST support optional deterministic condition triggers (`on_pane_done`, `on_pr_ci`, `on_user_return`, `on_resource_ok`) that wake a held goal immediately when satisfied while keeping `NextCheck` as a fallback deadline and writing zero bytes when no trigger fires.

#### Scenario: Satisfied condition trigger wakes held matter immediately
- **WHEN** an external `GoalHold` carries `trigger_kind: "on_pane_done"` and the target pane finishes
- **THEN** `EvaluateHoldTriggers` marks `triggered_at`, `GoalResponsibility` transitions immediately from `held` to `owes-hq`, and `GoalCheckStamp` advances.

#### Scenario: Unsatisfied condition triggers perform zero disk writes
- **WHEN** `EvaluateHoldTriggers` runs while no external hold trigger is satisfied
- **THEN** the workspace store performs zero snapshot writes.
