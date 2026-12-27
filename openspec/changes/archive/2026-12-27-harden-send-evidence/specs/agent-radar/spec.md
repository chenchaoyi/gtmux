## ADDED Requirements

### Requirement: Consistent native turn evidence

The system SHALL keep native Codex completion and interruption evidence consistent.

#### Scenario: Consistent native turn evidence under contention

- **WHEN** a later abort supersedes an old Stop or the latest rollout is contradictory
- **THEN** the old Stop cannot produce a fresh successful completion
