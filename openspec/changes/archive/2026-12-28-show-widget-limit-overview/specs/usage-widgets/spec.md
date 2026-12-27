## ADDED Requirements

### Requirement: Scoped usage and omissions
The Apple Home Screen and Mac widgets SHALL associate quota readings with their provider and applicable model and period. The overview SHALL disclose omitted providers and quota windows and separately count hidden current exhausted limits. Stale or expired values SHALL NOT rank as current exhausted limits.

#### Scenario: Multiple providers
- **WHEN** at least three providers have readings
- **THEN** the automatic medium view prioritizes three distinct providers, and the large view groups up to six

#### Scenario: Explicit comparison
- **WHEN** two distinct agents are pinned
- **THEN** the medium widget compares their windows without silently substituting another agent
- **AND** tapping continues to open the full Usage page
