## ADDED Requirements

### Requirement: Actionable friction evidence
Mobile Insights SHALL expose tool counts, loop meaning and indexed error excerpts on demand. High-friction sessions SHALL show full identity, supporting signals and available session-local tool evidence. A user MAY copy a follow-up or prepare an HQ draft with a suggested action and verification step. Opening details SHALL NOT send or persist a task.

#### Scenario: Inspect a high score
- **WHEN** a session with tool failures is expanded
- **THEN** the leading failing tools come only from that session and no more than three samples are included
- **AND** older reports still expose counters without inferred attribution

#### Scenario: Prepare a follow-up
- **WHEN** a user selects a follow-up action
- **THEN** the draft includes evidence, a next step and acceptance criteria without raw errors or filesystem paths
