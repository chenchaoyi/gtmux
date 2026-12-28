# release-journeys Specification

## Purpose

Tie release decisions to executed device scenarios, revision-bound receipts and reviewable screenshots.

## Requirements

### Requirement: Auditable release journeys
The release gate SHALL verify same-revision core mobile interactions and reject new unmapped executable selectors. Manual and environment-bound checks must remain distinguishable from automated passes.
#### Scenario: Partial device evidence
- **WHEN** a required simulator scenario is missing, skipped or fails
- **THEN** publication is blocked even if compilation succeeded

#### Scenario: Review and compensation
- **WHEN** a maintainer inspects a run
- **THEN** the report shows baseline, gaps, devices, outcomes and available captures, with local results separate from hosted requirements
