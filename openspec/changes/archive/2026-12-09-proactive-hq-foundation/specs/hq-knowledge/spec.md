## ADDED Requirements

### Requirement: Knowledge supports first-class user preference entries and HQ decision-time consultation
The knowledge ledger SHALL support `preference` as a first-class entry kind (`KindPreference`) alongside `facts`, `howto`, `pitfalls`, `judgment`, and `decisions`. `gtmux knowledge consult` SHALL support HQ decision-time actions (`communicate`, `prioritize`, `propose`, `escalate`) and SHALL allow `role: "hq"` to consult `preference` entries while keeping unscoped preference entries out of generic worker dispatch echo.

#### Scenario: HQ consults user communication preferences before reporting
- **WHEN** a `preference` entry is recorded for HQ and `Consult` runs with `role: "hq"` and `action: "communicate"`
- **THEN** the matching preference card is returned within the token budget
- **AND** a generic `role: "worker"` consult without explicit machine/repo scope does not receive unscoped HQ preference entries
