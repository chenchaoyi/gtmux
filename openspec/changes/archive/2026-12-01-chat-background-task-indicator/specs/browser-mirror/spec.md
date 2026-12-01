## ADDED Requirements

### Requirement: Show in-flight background tasks in Web conversation live strip

When an agent reports `bg: true`, the Web conversation view's bottom live strip (`.chat-live`) SHALL remain visible in both `idle` and `working` states, rendering an amber `⧗` background-task indicator and truncated `bg_text` summary. Clicking the strip SHALL toggle live terminal output without dismissing the strip on collapse while `bg` remains true; once `status` is not `working`, `bg` is false, and the strip is collapsed, it SHALL be removed.

#### Scenario: Idle Web conversation with background work

- **WHEN** `syncChatLive` receives an `idle` agent with `bg: true`, `bg_count: 2`, and `bg_text`
- **THEN** `.chat-live` is mounted with `data-bg="1"`, amber `⧗` status/summary text, and a live-output toggle
- **AND** opening and closing the strip keeps it visible until `bg` becomes false

#### Scenario: Working Web conversation with background work

- **WHEN** `syncChatLive` receives a `working` agent with `bg: true` and `bg_text`
- **THEN** `.chat-live` preserves the working status and clock while displaying the amber `⧗` background summary inline
