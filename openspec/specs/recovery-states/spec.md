# recovery-states Specification

## Purpose

Give readers a clear next step when a read fails while preserving cached data, context and access boundaries.

## Requirements

### Requirement: Read recovery
Readers SHALL distinguish unavailable results from confirmed empty results, explain an appropriate next step and preserve cached content and permission boundaries.
#### Scenario: Failed read
- **WHEN** an owner cannot load sessions
- **THEN** offer an actionable retry or connection recovery without claiming an empty fleet
#### Scenario: Restricted report
- **WHEN** a report requires different permissions
- **THEN** retain permission guidance and omit futile retry actions
#### Scenario: Cached report
- **WHEN** a refresh fails after a successful report
- **THEN** preserve the prior reading and its freshness indicator
