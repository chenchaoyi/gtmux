## ADDED Requirements
### Requirement: Preserve runner and device boundaries
Release reports SHALL distinguish exact instance results from contextual evidence and keep Android emulator outcomes separate from device-only tests.
#### Scenario: Partial evidence
- **WHEN** a generated instance is ambiguous or a device receipt does not match its job
- **THEN** the report withholds the corresponding pass and shows the missing evidence
