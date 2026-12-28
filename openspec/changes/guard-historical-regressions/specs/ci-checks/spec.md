## ADDED Requirements

### Requirement: Auditable regression checks
CI SHALL check proposed changes for known regressions using trusted history and deterministic checks. Evaluation SHALL distinguish repeated historical edits from independently verified behavioral coverage and retain missed cases in its denominator.

#### Scenario: A known unsafe change returns
- **WHEN** a proposed edit restores a previously repaired code pattern
- **THEN** report the affected location and the prior fix, with an actionable diagnostic

#### Scenario: Invalid history
- **WHEN** required history cannot be read
- **THEN** fail the guard rather than reporting an empty successful scan
