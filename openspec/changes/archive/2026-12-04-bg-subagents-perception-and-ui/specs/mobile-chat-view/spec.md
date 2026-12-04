## ADDED Requirements

### Requirement: Show structured parallel subagents and background items in session chat view
When an agent reports `bg: true` with non-empty `bg_items`, Phone, iPad, and Web chat views SHALL display a subagent-aware heading when all items are subagents and list each running item's label and live detail inside the amber background-work card while keeping tap-to-inspect live output intact.

#### Scenario: Idle conversation with parallel running subagents
- **WHEN** an `idle` agent reports `bg: true`, `bg_count: 3`, and `bg_items` containing three `kind: "subagent"` entries with labels and live details
- **THEN** the amber card below the conversation turns displays a subagent-aware heading (`3 subagents running` / `3 个子代理并行运行中`) and lists all three subagents with their details
- **AND** tapping it opens the Live View overlay
