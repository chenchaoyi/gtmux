## ADDED Requirements

### Requirement: Off-Pane Git Hygiene and Opt-In PR/CI Wake Classes
The HQ wake protocol MUST define `git·hygiene` (default-on local read-only Git hygiene and dual-pane same-branch conflict detection) and `pr·watch` (explicitly opt-in `gh` PR/CI probe) with 24h per-finding deduplication and zero-change silence.

#### Scenario: Dual-pane same-branch editing emits git·hygiene wake
- **WHEN** two distinct live panes share the same canonical repository and branch
- **THEN** `AnalyzeGitHygiene` emits a `branch-collision` finding naming both panes without running any remote network git command.

#### Scenario: PR/CI probe remains inert unless explicitly opted in
- **WHEN** `hqProactive.prWatch` is unset or `false`
- **THEN** `prWatchSweep` performs zero subprocess or network calls.
