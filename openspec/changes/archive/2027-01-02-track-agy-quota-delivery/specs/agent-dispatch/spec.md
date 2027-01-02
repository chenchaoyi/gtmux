## ADDED Requirements

### Requirement: Follow up incomplete Antigravity deliveries
The quota recovery sender SHALL persist the delivery boundary before paste and before submission. HQ SHALL be notified when a paste is stranded, submission is uncertain or receipt lacks new work. Only the original attempt may be observed, without further terminal input.

#### Scenario: Interrupted before submission
- **WHEN** the guard stops after a successful paste
- **THEN** HQ receives a distinct unsubmitted alert and the slow tick observes the original attempt for at most five minutes without sending any key

#### Scenario: Ambiguous submission
- **WHEN** submission is possible but receipt is unknown
- **THEN** a matching new explicit input can advance the alert to received, and only subsequent real model progress can confirm work
- **AND** timeout or lost scope keeps the outcome unconfirmed without replay

#### Scenario: Execution handoff
- **WHEN** a replacement joins the matter after exhaustion, receives a new assignment or becomes the next action target
- **THEN** the previous worker cannot resume that interruption, even if its execution association is still open
