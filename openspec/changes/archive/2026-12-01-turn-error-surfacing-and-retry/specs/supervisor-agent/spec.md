## ADDED Requirements

### Requirement: HQ playbook permits one bounded auto-retry on transient network crashes
Version 72 of the bilingual HQ playbook SHALL instruct HQ to automatically send at most one resume nudge (`继续` / `continue`) via `gtmux send --message-file` when a worker `crash` is a clear transient network/API transport error with an empty composer, and to escalate without looping otherwise.

#### Scenario: Playbook v72 teaches transient network single-retry and hold boundaries
- **WHEN** HQ loads the v72 English or Chinese dispatch runbook
- **THEN** it specifies single auto-retry for transient network/404/429/5xx/EOF crashes with an empty composer and forbids retry loops or overwriting user drafts
