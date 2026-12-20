## ADDED Requirements

### Requirement: Clock-skew-safe command receipt retirement and direct Chat slash routing
Mobile and Web Chat SHALL retire settled `done` transient command receipts by comparing the trailing conversational turn identity (`priorTailTurnKey`) rather than cross-clock timestamps or total turn counts, and SHALL route direct single-line `/command` submissions in Chat mode as slash-command executions with compact command receipts (requiring user confirmation first when `requires_confirm` is set).

#### Scenario: Server clock skew and Load earlier messages keep active receipt visible
- **WHEN** a user runs `/status` in Chat while the existing tail turn carries a server timestamp ahead of the client clock and then prepends older history pages via `Load earlier messages`
- **THEN** the `/status` command receipt remains visible until its 8-second TTL expires, a new tail conversational turn arrives, or the user dismisses it

#### Scenario: Direct typed slash command in Chat mode renders a command receipt
- **WHEN** a user types `/status` or `/rename demo` directly into the Chat composer and submits without opening the command picker
- **THEN** Chat executes it as a slash command and displays a compact command receipt instead of leaving an ordinary user prompt bubble
