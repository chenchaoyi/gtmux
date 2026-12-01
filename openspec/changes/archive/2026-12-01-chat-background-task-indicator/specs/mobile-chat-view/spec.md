## ADDED Requirements

### Requirement: Show in-flight background tasks inside mobile conversation view

When an agent reports `bg: true`, Phone and iPad `ChatView` SHALL render a compact amber background-task bar below the latest turn (and above the composer) showing the task count and `bg_text` summary in both `idle` and `working` states. When live pane inspection is available, tapping the bar SHALL open Live View so the user can inspect real-time task output; when `bg` is false, the bar SHALL be absent.

#### Scenario: Idle conversation with running background task

- **WHEN** `ChatView` renders an `idle` agent with `bg: true`, `bg_count: 1`, and `bg_text` naming a running command
- **THEN** an amber background-task bar (`⧗`) appears below the conversation turns showing the count/label and `bg_text`
- **AND** tapping it opens the Live View overlay labeled with the background-running state

#### Scenario: Working conversation with concurrent background task

- **WHEN** `ChatView` renders a `working` agent with `bg: true` and `bg_text`
- **THEN** both the amber background-task bar and the `LiveProgress` row are visible below the turns without colliding

#### Scenario: Conversation without background tasks

- **WHEN** `ChatView` renders an agent whose `bg` is absent or false
- **THEN** no background-task bar is rendered
