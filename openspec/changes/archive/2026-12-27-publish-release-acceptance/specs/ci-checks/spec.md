## ADDED Requirements

### Requirement: Release acceptance evidence
Each tagged release SHALL attach a human-readable report and machine-readable evidence for its exact main push before signed promotion.

#### Scenario: Selected suites only
- **WHEN** the release source has successful scoped main CI
- **THEN** report jobs, steps, skips, available test cases and evidence references without treating skipped suites as passing

#### Scenario: Invalid evidence
- **WHEN** a required result is missing or belongs to another source
- **THEN** stop promotion and do not publish a successful acceptance claim
