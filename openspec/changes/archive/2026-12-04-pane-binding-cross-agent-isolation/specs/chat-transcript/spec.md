## ADDED Requirements

### Requirement: Clear client chat caches when a pane switches agent
Web Focus/Workbench Tile chat views and Mobile `DetailScreen` SHALL scope cached turns, ETag, and optimistic pending-prompt state to the pane's active agent identity so switching agents on the same pane ID immediately clears the previous agent's conversation state while preserving same-agent transient `409` recovery.

#### Scenario: Web Focus Chat clears Claude turns when pane switches to Antigravity
- **WHEN** Web Focus Chat is open on `%42` with loaded Claude Code turns and the roster updates `%42` to `agent: "Antigravity"`
- **THEN** Web invalidates `chatScope`, clears cached Claude turns and ETag, and does not render Claude turns under the Antigravity header
