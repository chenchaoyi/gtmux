## ADDED Requirements

### Requirement: Verified local Mac release recovery
Maintainers SHALL be able to recover an unallocated hosted release on a capable Mac without replacing published assets or skipping source, CI, signing, notarization or public readback checks.

#### Scenario: Hosted capacity exhausted
- **WHEN** an operator watches an exact tag and the unassigned Mac job ends with provider capacity evidence and a successful CLI
- **THEN** run local recovery only after host readiness and release ownership checks and record the outcome

#### Scenario: Unsafe recovery
- **WHEN** a runner executed failing steps, the source changed, another publisher is active or verification fails
- **THEN** stop before local promotion

#### Scenario: Delivery evidence
- **WHEN** a release is verified after publication
- **THEN** expose source, allocation delay, notarization, mirror status and separately observed installation without disclosing private data
