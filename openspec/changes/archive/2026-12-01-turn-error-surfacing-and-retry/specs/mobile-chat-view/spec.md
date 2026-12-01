## ADDED Requirements

### Requirement: Mobile ChatView displays a trailing error banner with recovery actions
When `agent.error` is true, `ChatView` SHALL render a trailing error card displaying `agent.error_text` along with Retry and View Terminal actions when available.

#### Scenario: Errored tmux session shows error summary and recovery actions in ChatView
- **WHEN** `ChatView` renders an idle pane with `agent.error === true` and `agent.error_text`
- **THEN** `chat-error-card` displays the error summary and exposes tappable `chat-error-retry` and `chat-error-terminal` actions
