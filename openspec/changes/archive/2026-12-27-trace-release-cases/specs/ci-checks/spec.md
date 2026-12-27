## ADDED Requirements
### Requirement: Trace release case outcomes
Release checks SHALL distinguish supporting selectors from executable cases and require attributable passes for designated core tests and new automated declarations in instrumented suites.
#### Scenario: Evidence is missing
- **WHEN** a required test has no attributable passing result
- **THEN** release verification fails and identifies the affected source entry
