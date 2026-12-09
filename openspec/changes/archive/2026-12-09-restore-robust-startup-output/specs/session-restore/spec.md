## MODIFIED Requirements

### Requirement: Restore receipts distinguish submission and startup
Normal terminal output SHALL use aligned, display-width-bounded rows and clear section headers, preserving complete IDs at narrow widths. Key send SHALL record submission, not conversation recovery. Fresh target binding or hooks establish `confirmed`; live-process checks on the exact pane and locator MAY establish `process-running` only for accepted (`pending`) sends running the expected agent, never claiming conversation confirmation. Missing history and send failures SHALL remain explicit.

#### Scenario: A client rejects the command after tmux accepted it
- **WHEN** the command is sent and after bounded observation the pane remains at a shell with no fresh target confirmation or expected agent process
- **THEN** the output and diagnostics retain `startup-timeout` (counted as pending confirmation) rather than confirmed recovery or `process-running`

#### Scenario: An accepted submission outlasts startup observation
- **WHEN** the restore command was cleanly sent (`pending`) and the short per-pane serial pacing window elapses while a post-launch settle pass is configured
- **THEN** the serial progress row reports calm in-flight launch (`launching`) rather than a premature timeout warning
- **AND** after the serial launch batch finishes, a bounded post-launch settle pass rechecks only accepted (`pending`) submissions: hook/bridge-reporting agents (`claude`, `codex`) wait up to the settle budget for exact `confirmed` (falling back to `process-running` at budget expiry only if their expected agent process is alive in the exact pane), while non-hook agents (such as `agy`) transition to `process-running` as soon as their expected agent process is verified alive in the exact pane and exit waiting early
- **AND** uncertain (`unknown` or `send-failed`) deliveries are never polled or promoted to `confirmed` or `process-running`
- **AND** when an accepted submission still has neither exact confirmation nor a live expected agent process after settle finishes, it finalizes as `startup-timeout` counted as pending confirmation
- **AND** the final terminal summary presents structured, priority-ordered groups (exceptions first, then confirmed and running) with accurate post-settle totals and a single consistent restore-log hint

#### Scenario: Many windows restored into a narrow terminal
- **WHEN** the pane receipt or startup summary contains long names or IDs
- **THEN** rows align and wrap within available columns without dropping identities or interpreting control characters

### Requirement: Startup outcomes remain visible and preserve delivery uncertainty

Local automatic restore SHALL write a pane-identified terminal result before the
next eligible pane begins preparation. Remote job receipts SHALL persist the first
issue fact separately from later launching, process-running, startup timeout, or
cancellation states. Clients SHALL show both timeout and unknown/failed delivery
when both apply, without automatic replay. Older receipts without the optional
issue-state field SHALL remain readable.

#### Scenario: A startup timeout precedes another local preparation
- **WHEN** the first attempt exhausts its startup observation allowance and either delivery was uncertain or no post-launch settle pass is configured
- **THEN** the local output identifies that pane and timeout before preparation of the next attempt
- **AND** when delivery was accepted (`pending`) and a post-launch settle pass is configured, the local output identifies that pane and its in-flight launch status (`launching`, `confirmed`, or `process-running`) before preparation of the next attempt

#### Scenario: An uncertain send times out in a remote restore job
- **WHEN** the first send result is unknown and startup later times out
- **THEN** intermediate and final persisted receipts retain both facts (`state: "startup-timeout"` and `issue_state: "unknown"`)
- **AND** the client displays uncertainty and timeout in either supported language
- **AND** an accepted (`pending`) send whose target never starts finalizes to `state: "startup-timeout"` with `issue_state: "pending"` after the settle pass completes
