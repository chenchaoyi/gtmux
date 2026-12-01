## ADDED Requirements

### Requirement: Web Chat displays a trailing error banner with Retry and Terminal actions
When `agent.error` is true in Focused Chat or a Workbench Tile in Chat mode, the browser UI SHALL render a `.chat-error` banner with `agent.error_text`, a Retry button, and a Terminal switch button.

#### Scenario: Errored session renders inline error banner in Web Chat
- **WHEN** Focused Chat or a Workbench Tile renders an agent with `error: true` and `error_text`
- **THEN** `.chat-error` displays the error text and provides working Retry and Terminal buttons
