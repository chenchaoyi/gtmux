# hq-wake-protocol Specification

## ADDED Requirements

### Requirement: Exhausted legacy-uncertain wakes do not suppress unread or spin HQ input
Parked `.legacy-uncertain` wake files whose rescue attempts are exhausted or whose attempt record targets a different session MUST NOT suppress the `unread` completeness sensor or force busy-turn recovery spinning every fast tick.

#### Scenario: Exhausted legacy-uncertain file leaves unread active
- **WHEN** a `.legacy-uncertain` file remains parked after reaching `legacyRescueMaxAttempts`
- **THEN** `hqnudge.Pending()` returns `false` and the `unread` sensor continues delivering unread notifications

### Requirement: Cross-agent HQ rotation reserves and authorizes target-agent startup briefing
When HQ rotates across agents (for example `claude` to `codex` or `dsh`), `RotationWindow`, `MatchesRotationBrief`, and `ProcessPendingHQRotation` MUST key handoff reservation, startup briefing authorization, and post-relaunch pane IO on `effectiveTargetAgent()`.

#### Scenario: Claude-to-Codex rotation matches rotation brief
- **WHEN** HQ queues a relaunch rotation from `claude` to `codex` and Codex starts a successor session
- **THEN** `ReserveBrief` is set, `RotationWindow` reports `RotationHandoff`, and `MatchesRotationBrief` authorizes the Codex startup briefing

### Requirement: Symlinked HQ home tree refreshes pull freshness
`insideHQHome()` MUST normalize symlinks on both the working directory and `state.HQHome()`, and `stampHQPull()` MUST authorize via `isHQRead()` so HQ reads from subdirectories or symlinked HQ homes refresh pull freshness.

#### Scenario: Symlinked HQ subdirectory counts as HQ read and stamps pull
- **WHEN** HQ runs `gtmux events` from a subdirectory inside a symlinked `GTMUX_HQ_HOME`
- **THEN** `insideHQHome()` returns `true` and `stampHQPull()` records HQ pull freshness
