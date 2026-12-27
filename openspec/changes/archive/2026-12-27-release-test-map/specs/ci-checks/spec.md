## ADDED Requirements
### Requirement: Release test inventory and module coverage
Release evidence SHALL separate test inventory from executed cases, show new and retained designs, identify property tests and report measured Go package statement coverage without treating missing evidence as a pass.
#### Scenario: Version review
- **WHEN** a release has a prior stable tag and a verified profile
- **THEN** the report distinguishes changed designs and regression candidates, shows missing matches, and lists covered and total statements by package
#### Scenario: Incomplete history
- **WHEN** history or coverage is unavailable
- **THEN** the affected comparison or metric is unavailable without weakening case validation
