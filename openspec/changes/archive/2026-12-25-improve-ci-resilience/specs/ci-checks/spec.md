## ADDED Requirements

### Requirement: Bounded recovery of unassigned CI jobs
CI SHALL retry only confirmed hosted macOS allocation failures for the current source and latest attempt, with at most two automatic retries. It SHALL preserve all selected checks and avoid executing candidate code in the recovery job.

#### Scenario: Capacity unavailable
- **WHEN** an eligible job never starts and the provider explicitly reports it could not acquire a runner
- **THEN** only failed jobs and their dependents are requested again after freshness checks

#### Scenario: Ambiguous or outdated failure
- **WHEN** work started, another job independently failed, the head changed or the retry budget ran out
- **THEN** the listener does not request another run

### Requirement: Compatible native builds and input-aware reuse
CI SHALL retain ARM64 unsigned simulator outputs on qualified standard hosts and ARM-only Mac UI checks. Recognized platform-local edits SHALL retain their downstream checks. Caches SHALL be optional and shall not replace verification.

#### Scenario: Platform-local change
- **WHEN** a change is confined to Android app sources or Android automation
- **THEN** mobile and all Android checks run without requiring Apple runners
