# release-journeys Specification

## Purpose

Tie release decisions to executed device scenarios, revision-bound receipts and reviewable screenshots.

## Requirements

### Requirement: Auditable release journeys
The release gate SHALL verify same-revision core mobile interactions and reject new unmapped executable selectors. Manual and environment-bound checks must remain distinguishable from automated passes.
#### Scenario: Unbound helper in a test map
- **WHEN** a helper selector in a file outside test runners has no reviewed support binding
- **THEN** planning rejects it before scheduling device jobs and the executable test retains its own evidence requirement

#### Scenario: Partial device evidence
- **WHEN** a required simulator scenario is missing, skipped or fails
- **THEN** publication is blocked even if compilation succeeded

#### Scenario: Review and compensation
- **WHEN** a maintainer inspects a run
- **THEN** the report shows baseline, gaps, devices, outcomes and available captures, with local results separate from hosted requirements

### Requirement: Device-specific iOS checks
The iOS release gate SHALL run the full regular iPhone and iPad journeys on compatible simulator runtimes. A manual iPhone Duo workflow SHALL use an exact Duo simulator and separate evidence. It SHALL NOT block regular CI or count toward required evidence.

#### Scenario: Multiple runtime images
- **WHEN** a newer or earlier-listed runtime supports only Duo
- **THEN** standard checks select an available regular iPhone and iPad independently and manual checks request Duo explicitly

#### Scenario: Missing requested model
- **WHEN** the requested device family is unavailable
- **THEN** that run reports the missing target before building and never substitutes another family

#### Scenario: Screenshot command times out
- **WHEN** an iPad capture times out
- **THEN** retry only the capture once and fail if a fresh screenshot cannot be produced

#### Scenario: Pull request feedback
- **WHEN** pull request CI selects native iOS
- **THEN** retain the unsigned app and extension checks and run a bounded phone smoke set with separately named evidence
- **AND** main push and ordinary manual CI run every required iPhone and iPad scenario

### Requirement: Local Apple disk checks
The local simulator and Mac release fallback SHALL require at least 4 GiB free on each relevant volume. Hosted iOS execution SHALL retain its 8 GiB output check.

#### Scenario: Local disk is just large enough
- **WHEN** the home and result volumes each have 4 GiB free
- **THEN** local iOS preparation and execution pass the disk check
- **AND** the check runs again before creating each device

#### Scenario: Local Mac release
- **WHEN** the checkout and temporary volumes each have 4 GiB free
- **THEN** the disk check passes and all memory, tooling, signing and publication checks still apply
