## ADDED Requirements

### Requirement: External hold extension tracking, closure-audit signal, and active vs on-hold grouping

The workspace store and UI surfaces MUST track silent extensions of `hold=external` matters, emit deterministic `closure_audit` signals once an external hold reaches 2 extensions or 7 days of age, and separate held `open` matters from active `Following` matters across backend overview projections, macOS, Mobile, and Web.

#### Scenario: Repeated external hold extension raises closure_audit and separates overview.on_hold
- **WHEN** an open matter's `hold=external` is extended across responsibility assessments to at least 2 extensions or 7 days of age
- **THEN** `GoalHold` preserves `since`, increments `extensions`, `GoalResponsibility` and `MatterBriefing` mark `closure_audit: true` on expiry/audit, and `BuildOverview` routes held open matters to `on_hold` instead of `following`

#### Scenario: macOS, Mobile, and Web separate active Following from default-collapsed On hold
- **WHEN** a workspace snapshot contains both unheld `open` matters and `open` matters carrying `responsibility.hold`
- **THEN** macOS, Mobile, and Web render only unheld open matters under `Following` (`正在跟进`), place held open matters under a default-collapsed `On hold` (`等待与暂缓`) section with count, and label held matters distinctly (`Waiting externally` / `等待外部`, `Paused` / `已暂缓`)
