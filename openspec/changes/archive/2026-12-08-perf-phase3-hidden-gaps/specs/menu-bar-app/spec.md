## ADDED Requirements

### Requirement: Low-churn menu-bar polling, sleep pausing, and local serve reuse
`GtmuxBar` SHALL pause resource and server-mode timers on sleep, reuse one ephemeral `URLSession` for local serve reads, decode polled `[Agent]` payloads once, suppress unchanged `@Published` updates, read `/api/resource` and `/api/awake` via local serve with CLI fallback, and pace `awakeTimer` to 2 FPS.

#### Scenario: Unchanged polls and sleep avoid background churn
- **WHEN** consecutive `AgentStore` or `ServerModeStore` polls decode identical snapshots or macOS enters sleep
- **THEN** no redundant `@Published` update fires and background resource/awake polling timers stop until wake

#### Scenario: Shared local HTTP client serves agents, resource, and awake with fallback
- **WHEN** local `gtmux serve` is running and `GtmuxBar` polls agents, resource, or server mode
- **THEN** requests reuse one ephemeral `URLSession` without spawning CLI processes and fall back to CLI commands if serve is unavailable
