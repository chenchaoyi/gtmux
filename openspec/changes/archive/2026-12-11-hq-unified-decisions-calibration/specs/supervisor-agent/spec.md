## ADDED Requirements

### Requirement: Stale standalone advices expire automatically and user calibration overrides govern throttling
The advice ledger (`internal/advice`) SHALL support automatic staleness expiration (`ExpireStale`, default TTL 7 days) marking expired open advices as `moot`, and SHALL apply user-configured per-category calibration overrides (`<HQHome>/calibration-overrides.json`, modes `normal` and `quiet`) consistently across `StatsByAboutAt`, `CalibrationSummaryExtended`, `gtmux advice --tally`, `distill`, and `selfcheck`.

#### Scenario: Stale open advices older than TTL expire to moot
- **WHEN** `advice.ExpireStale(now, 7*86400)` or `gtmux advice --expire-stale` runs against an advice ledger containing open advices older than 7 days and a recent open advice younger than 7 days
- **THEN** advices older than 7 days are marked `moot` with an auto-expiry note, the recent open advice remains open, and re-running expiration is idempotent

#### Scenario: User calibration overrides supersede automatic throttling decisions
- **WHEN** a category would be automatically throttled by low acceptance rate and the user sets its override to `normal` (or sets a healthy category to `quiet`)
- **THEN** `ApplyOverrides` sets `ShouldThrottle=false, EffectiveMode="normal"` for `normal` and `ShouldThrottle=true, EffectiveMode="quiet"` for `quiet`, and `CalibrationSummaryExtended` reflects those effective states
