## ADDED Requirements

### Requirement: Preserve Antigravity parallel subagent background state
The system SHALL track in-flight parallel subagents and background commands via additive `bg_items` (`kind`, `label`, `detail`) alongside `bg`, `bg_count`, and `bg_text`. Antigravity screen reconciliation SHALL recognize both `N task(s) · /tasks` and `N subagent(s)` (including narrow soft wraps) plus live `● Agent(...)` banners, and SHALL NOT clear background markers while subagents remain active.

#### Scenario: Antigravity idle pane has running subagents on screen
- **WHEN** an Antigravity pane is `idle` showing `? for shortcuts` alongside `3 subagent(s)` (including narrow-viewport soft wraps such as `3 subage\nnt(s)`) and `● Agent(...)` status lines
- **THEN** radar preserves `bg: true`, reports `bg_count: 3`, populates `bg_items` with each subagent's role and detail, and does not clear the background marker

#### Scenario: Idle session with background work uses an amber background badge
- **WHEN** Mobile, macOS menubar, or Web renders a `StatusBadge` for a session with `status: "idle"`, `bg: true`, and `error: false`
- **THEN** the badge renders an amber background-running hourglass mark rather than a green finished checkmark

#### Scenario: Stop with in-flight background work suppresses premature done alert
- **WHEN** a session settles into `idle` with `bg: true` (`bg_count > 0`)
- **THEN** hook desktop notifications and server push completion alerts withhold the `"done"` notification until background work finishes
