## MODIFIED Requirements

### Requirement: Mark idle sessions with background work still running

The system SHALL surface in-flight background work via additive `bg`, `bg_count`, and `bg_text` fields without altering primary status or using `waiting` red. On `idle` panes, radar reads `Stop` hook markers (`background_tasks` or Antigravity `fullyIdle`) and reconciles live Antigravity TUI footers. On `working` or `waiting` panes, radar SHALL also attach live background-work signals (such as Antigravity's `N task(s) · /tasks` footer and running banner) without clearing markers during an active turn.

#### Scenario: Turn ends with a background shell still running

- **WHEN** a Claude Code agent is `idle` and its `Stop` hook payload's `background_tasks` array holds at least one running/pending item (e.g. `npm run dev`)
- **THEN** the agent's row carries `bg: true`, `bg_count` equal to the number of in-flight items, and a `bg_text` summary of the work
- **AND** its status remains `idle`

#### Scenario: Turn ends with no background work

- **WHEN** a Claude Code agent is `idle` and its `Stop` payload's `background_tasks` array is empty (or absent)
- **THEN** the agent's row does NOT carry `bg` (the session is truly done)
- **AND** any previously recorded background-work marker for that pane is cleared

#### Scenario: Background work finishes on a later turn

- **WHEN** a pane previously marked `bg: true` produces a subsequent `Stop` payload whose `background_tasks` is empty
- **THEN** the pane's background-work marker is cleared and its row no longer carries `bg`

#### Scenario: Active turn with live background work

- **WHEN** an Antigravity agent is `working` (showing `esc to cancel`) or `waiting` while its TUI displays `N task(s) · /tasks` and a running task banner
- **THEN** the agent's row carries `bg: true`, `bg_count` equal to `N`, and `bg_text` extracted from the running banner
- **AND** its primary `status` remains `working` or `waiting`

#### Scenario: Non-idle or signal-less agents

- **WHEN** an agent is `working` or `waiting` with no live background-task signal and no on-disk background marker, or it exposes no background-work signal at turn end
- **THEN** the agent's row does NOT carry `bg`

#### Scenario: Surfaces render the modifier without red

- **WHEN** any surface (CLI, menu-bar, mobile, Web) renders a row or conversation indicator carrying `bg`
- **THEN** it shows a "background running" modifier (e.g. `⧗`) in an amber/neutral tone while preserving the session's primary status
- **AND** it MUST NOT use `waiting` red for the modifier
