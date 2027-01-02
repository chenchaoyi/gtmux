## ADDED Requirements

### Requirement: Signed local Android comparisons remain advisory
The project SHALL allow an operator to run one assigned Android shard on a local emulator and independently compare signed evidence with hosted coverage for the same trusted main push. Only the existing hosted results SHALL satisfy required checks.

#### Scenario: The local run finishes first
- **WHEN** the controller verifies the source, attempt, shared package and emulator and assigns a fresh challenge before execution
- **THEN** the controller signs complete local coverage and keeps it pending until the same hosted shard succeeds
- **AND** comparison records both architectures and exact case agreement without uploading device details

#### Scenario: Invalid or repeated evidence
- **WHEN** a source, run, assignment, artifact, signature, device or case differs, the challenge expired or was consumed, or an assertion failed
- **THEN** no match is issued and no hosted failure is replaced

#### Scenario: Unsupported source
- **WHEN** the requested run comes from a pull request, another repository, a different workflow or a mismatched checkout
- **THEN** the controller refuses to execute the journey
