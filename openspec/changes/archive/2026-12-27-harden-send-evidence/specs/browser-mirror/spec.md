## ADDED Requirements

### Requirement: Scoped browser send recovery

The system SHALL keep uncertain input recoverable until its own evidence arrives.

#### Scenario: Scoped browser send recovery under contention

- **WHEN** a status reply names a different send or terminal output merely quotes a prefix
- **THEN** the pending draft remains recoverable
