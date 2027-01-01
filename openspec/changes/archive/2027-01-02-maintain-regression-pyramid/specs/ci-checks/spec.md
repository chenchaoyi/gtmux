## ADDED Requirements

### Requirement: Regression and test maintenance review
Each iteration SHALL choose the lowest reliable layer for a regression and explicitly review existing checks for retention, consolidation, replacement or removal. Native UI automation SHALL focus on behavior that depends on the real UI. Manual observations SHALL remain separate from automated success.

#### Scenario: A pull request declares a fix
- **WHEN** a fix is reviewed
- **THEN** a new reviewed case maps to the changed regression test, and the reviewer identifies the defect, lower-layer coverage and any device-only check.

#### Scenario: Independent smoke and full iOS acceptance
- **WHEN** CI selects iPhone smoke for a pull request
- **THEN** the smoke checks require no photo seeding, and a smoke result cannot satisfy full main acceptance including the native photo journey.
