## ADDED Requirements

### Requirement: Server mode heartbeat is decoupled from slow-tick evaluations

While `gtmux serve` is running and gtmux owns an active Server Mode record, the server SHALL refresh the Server Mode heartbeat on its fast tick cadence without waiting for slow-tick usage, resource, workspace, or snapshot evaluations to finish.

#### Scenario: Slow-tick evaluation exceeds the sleepguard stale window

- **WHEN** `hq.SlowTickEval` blocks for longer than 120 seconds while `gtmux serve` remains alive with Server Mode enabled
- **THEN** fast-tick heartbeat refreshes keep `state.json` within `StaleAfter` and `sleepguard` does not exit with `stale-heartbeat`
