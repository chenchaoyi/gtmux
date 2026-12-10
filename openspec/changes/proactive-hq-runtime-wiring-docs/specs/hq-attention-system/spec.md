## MODIFIED Requirements

### Requirement: Advice ledger tracks per-category acceptance and throttling
`internal/advice` SHALL compute per-category (`About`) acceptance statistics over a time window, flagging standard categories with at least 5 decided outcomes and acceptance rate below 30% as `ShouldThrottle: true`, subject to the Phase 5 high-harm conservative floor, Dual-Window Hold Gate, and omission recovery rules in `supervisor-agent`. It SHALL also list open advice older than a cutoff timestamp for horizon reviews.

#### Scenario: Repeatedly declined advice category triggers throttle flag
- **WHEN** a standard advice category has 1 `taken` and 4 `declined` outcomes with agreeing short/long windows and zero recent omissions
- **THEN** `StatsByAbout` reports `TakenRate == 0.20` and `ShouldThrottle == true`
- **AND** a category with fewer than 5 decided outcomes, acceptance rate `>= 30%`, short-vs-long window disagreement, high-harm conservative floor (`< 8` decided or `>= 20%`), or a verified recent high-harm omission reports `ShouldThrottle == false`

### Requirement: L2 autonomous actions yield immediately to live commander activity
Before executing an L2 reversible autonomous action, `CheckCommanderYield` / `EnforceCommanderYield` SHALL verify freshness TTL, absence of newer user instructions after `ObservedSeq`, non-busy pane status, clean composer, absence of active human focus, and absence of a contending action lease. Any violation SHALL abort cleanly and append a `gtmux:audit:yielded` (`yielded-to-user`) record.

#### Scenario: User issues a new instruction after HQ planned an L2 action
- **WHEN** HQ invokes an L2 autonomous `gtmux send --l2` or `gtmux reap --l2` planned at `ObservedSeq: 100` and a user instruction lands on the target pane at sequence `101`
- **THEN** `EnforceCommanderYield` returns `Yield: true` with reason `user-instruction-after-plan`, appends a `gtmux:audit:yielded` audit record, and aborts without sending input or reclaiming resources
