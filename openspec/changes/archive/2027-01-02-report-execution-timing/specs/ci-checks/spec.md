## ADDED Requirements

### Requirement: Release test execution timing
Release acceptance SHALL summarize main CI elapsed time, cumulative measured execution, scheduling intervals, retries and slow measured work separately from delivery. Offline HTML, Markdown and JSON SHALL distinguish missing evidence from zero and preserve access to original attempts without publishing runner identity or logs.

#### Scenario: Parallel jobs and a partial rerun
- **WHEN** a successful main run contains overlapping jobs, a failed attempt and a carried success
- **THEN** elapsed time spans the run once, aggregate job time counts each execution once and reviewers can inspect the longest measured steps and their source attempts.

#### Scenario: Partial or missing measurements
- **WHEN** a job never received a runner, was skipped or has invalid timestamps
- **THEN** the report does not attribute unobserved time to execution or infer why an allocation failed, marks partial measurements and keeps the test verdict unchanged.

#### Scenario: Parallel test groups and local handoff
- **WHEN** reviewers open a report with concurrent jobs, retries or a measured handoff
- **THEN** the common UTC axis shows each job's wait, start, finish and execution time, and exposes steps and measured simulator phases. Local execution is recorded separately only with matching source and explicit timing. Supplementary runs never change CI status or turn a wait into a local handoff.
