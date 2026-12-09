## ADDED Requirements

### Requirement: Advice calibration surfaces category throttling and explicit L2-to-L3 graduation readiness
The advice ledger SHALL compute per-category L2-to-L3 graduation eligibility (`EligibleForL3`) alongside category throttling (`ShouldThrottle`), expose both in `gtmux advice --tally`, and surface calibration hints on due distillation wakes without breaking the zero-change gate or silently promoting autonomy.

#### Scenario: High-acceptance category becomes eligible for L2-to-L3 graduation proposal
- **WHEN** an advice category has at least 5 decided outcomes (`taken + declined >= 5`) and a `TakenRate >= 0.85`
- **THEN** `advice.StatsByAbout` marks `EligibleForL3 == true` and `ShouldThrottle == false`
- **AND** `gtmux advice --tally` displays the category's `[L3-ready]` status in both human and JSON output

#### Scenario: Low-acceptance category is flagged for throttling and mutually exclusive with graduation
- **WHEN** an advice category has at least 5 decided outcomes and a `TakenRate < 0.30`
- **THEN** `advice.StatsByAbout` marks `ShouldThrottle == true` and `EligibleForL3 == false`
- **AND** `gtmux advice --tally` displays the category's `[throttle]` status

#### Scenario: Distill sensor surfaces calibration hints only when a distill wake is already due
- **WHEN** `distillSensor` evaluates a fleet with zero notable events and zero pending candidates
- **THEN** it remains silent even if throttled or graduation-eligible advice categories exist
- **AND** when a distill wake is due, the wake prompt includes concise throttle and L3-prompt category hints while instructing HQ to propose (never silently grant) L3 upgrades
