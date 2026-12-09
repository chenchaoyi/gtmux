## ADDED Requirements

### Requirement: Machine-enforced quiet hours govern surfacing schedules
`hqsurface` SHALL support an optional `hqSchedule` configuration (`quietStart`, `quietEnd`, `morningBrief`, `eodBrief`, `weekendQuiet`). Inside configured quiet hours (including overnight windows) or enabled weekend quiet, `ResolveThresholdAt` SHALL resolve to `SurfaceCritical` unless overridden by env vars. Critical degradations SHALL never be silenced, and `gtmux quiet status` SHALL show active schedule settings.

#### Scenario: Overnight quiet window enforces critical-only surfacing
- **WHEN** `hqSchedule` configures `quietStart: "23:00"` and `quietEnd: "08:30"` and `ResolveThresholdAt` is evaluated at `02:15` local time
- **THEN** the resolved threshold is `critical`
- **AND** at `10:00` local time with manual `quiet` off, the resolved threshold returns to `normal`

### Requirement: Advice ledger tracks per-category acceptance and throttling
`internal/advice` SHALL compute per-category (`About`) acceptance statistics over a time window and flag categories whose decided count is at least 5 with an acceptance rate strictly below 30% as `ShouldThrottle: true`. It SHALL also list open advice older than a cutoff timestamp for horizon reviews.

#### Scenario: Repeatedly declined advice category triggers throttle flag
- **WHEN** an advice category has 1 `taken` and 4 `declined` outcomes
- **THEN** `StatsByAbout` reports `TakenRate == 0.20` and `ShouldThrottle == true`
- **AND** a category with fewer than 5 decided outcomes or acceptance rate `>= 30%` reports `ShouldThrottle == false`

### Requirement: L2 autonomous actions yield immediately to live commander activity
Before executing any L2 reversible autonomous action, a deterministic pre-flight guard (`CheckCommanderYield`) SHALL verify freshness TTL, absence of newer user instructions after `ObservedSeq`, non-busy target pane status, clean composer without an unsubmitted draft, and absence of active human focus in the target pane. Any violation SHALL return `Yield: true` with a specific reason so HQ aborts cleanly without competing with the commander.

#### Scenario: User issues a new instruction after HQ planned an L2 action
- **WHEN** HQ planned an L2 action at `ObservedSeq: 100` and a user instruction lands on the target pane at sequence `101`
- **THEN** `CheckCommanderYield` returns `Yield: true` with reason `user-instruction-after-plan`
- **AND** the L2 action is aborted without sending input or mutating the target
