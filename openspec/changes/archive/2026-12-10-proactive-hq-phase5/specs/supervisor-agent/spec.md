## ADDED Requirements

### Requirement: Advice calibration enforces harm weights, dual-window hold gate, and silent omission recovery
The advice ledger SHALL record optional preventable harm tiers (`low`, `medium`, `high`) and verified `omission` outcomes, hold category throttle or L2-to-L3 transitions when short- and long-window acceptance rates disagree, and automatically recover a throttled category upon verified recent omissions.

#### Scenario: Dual-window disagreement holds category throttling and L3 graduation
- **WHEN** a category's long-window acceptance rate crosses a throttle (`< 0.30`) or graduation (`>= 0.85`) threshold while its recent 7-day short window (`>= 3` decided) disagrees in direction
- **THEN** `advice.StatsByAboutAt` sets `HoldState == "hold"`, `HoldReason == "short-long-disagree"`, `ShouldThrottle == false`, and `EligibleForL3 == false`

#### Scenario: Verified omission recovers a throttled category and blocks L3 graduation
- **WHEN** an otherwise throttled category receives a verified `high`-harm omission (or recent omission via `advice.RecordOmission` / `gtmux advice --omission`)
- **THEN** `advice.StatsByAboutAt` clears `ShouldThrottle`, sets `ThrottleRecovered == true` and `HoldState == "recover_omission"`, and prevents `EligibleForL3` from becoming true
- **AND** `gtmux advice --tally` surfaces omission counts and `[recovered]` / `[hold]` indicators in human and JSON output

#### Scenario: High-harm categories require stricter evidence before throttling
- **WHEN** a predominantly `high`-harm category has fewer than 8 decided outcomes or a `TakenRate >= 0.20`
- **THEN** `advice.StatsByAboutAt` holds throttling (`ShouldThrottle == false`, `HoldReason == "high-harm-conservative-floor"`)

### Requirement: Deterministic VoI ranking, bounded silent spot-checks, and passive omission detection
HQ sensors SHALL provide pure deterministic Value-of-Information (`EvaluateVoI`) scoring, daily bounded silent spot-checks (`SelectSilentSpotChecks`), and passive omission detection (`DetectPassiveOmissions`) without calling an LLM or breaking the zero-change gate.

#### Scenario: Actively focused or already-mitigating target certifies zero preventable harm
- **WHEN** `EvaluateVoI` evaluates a target where `AlreadyMitigating == true` or the user is actively focused on the target pane (`FocusedIdleSec < 60`)
- **THEN** `PreventableHarm == 0` and `Band == "certify_skip"`

#### Scenario: Silent spot-check samples throttled categories and idle panes within daily budget
- **WHEN** `SelectSilentSpotChecks` runs for a UTC day with a bounded budget (e.g., 2)
- **THEN** it deterministically selects throttled advice categories before silently idle active worker panes (`>= 24h`), marks every target `Silent == true`, and attaches hints only on due `selfCheckSensor` passes

#### Scenario: Passive omission detection flags manual takeover after suppressed alert
- **WHEN** a human instruction arrives on a pane within the detection window after HQ suppressed or skipped an alert for that pane
- **THEN** `DetectPassiveOmissions` returns a deduplicated `PassiveOmission` identifying the pane, category, and harm tier

### Requirement: Hourly HQ highlight push gate reserves the final slot against low-harm chatter
`server.EvaluateHQNotifyGate` SHALL accept an optional `harm_tier` (`low`, `medium`, `high`) and reserve the final hourly notification slot when `MaxPerHour >= 2` so `low`-harm pushes cannot starve higher-impact alerts.

#### Scenario: Low-harm highlight is suppressed on the final hourly slot while high-harm passes
- **WHEN** `MaxPerHour == 3` and 2 highlights have already been sent in the rolling hour
- **THEN** a `low`-harm non-critical highlight is suppressed with `Reason == "harm-budget-reserved"`
- **AND** a subsequent `high`-harm highlight is still allowed in the reserved final slot
