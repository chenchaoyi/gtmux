## ADDED Requirements

### Requirement: Scoped mobile send recovery

The system SHALL reconcile an uncertain send only with matching evidence.

#### Scenario: Scoped mobile send recovery under contention

- **WHEN** a status reply names another send, the pre-send screen is missing, or a different prompt shares a prefix
- **THEN** the recovery action remains available without automatic resend

### Requirement: Workspace input and refresh ordering

The system SHALL honor current user actions over stale asynchronous results.

#### Scenario: Workspace input and refresh ordering under contention

- **WHEN** a knowledge poll finishes after an explicit refresh or sidebar hydration finishes after a toggle
- **THEN** the latest explicit choice or refresh wins

### Requirement: Tabletop input serialization

The system SHALL route tabletop shortcuts through the terminal key controller.

#### Scenario: Tabletop input serialization under contention

- **WHEN** another key is pending or uncertain
- **THEN** the shortcut cannot send a second key
