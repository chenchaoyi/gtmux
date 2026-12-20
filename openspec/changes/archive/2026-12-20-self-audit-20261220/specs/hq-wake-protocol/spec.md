## ADDED Requirements

### Requirement: Locked HQ wake paste avoids redundant multi-frame composer sleeps
Once `hqnudge` has confirmed composer reachability under the `hqinput` lock in `drain`, `attemptLegacyWake` and `deliverPayload` SHALL NOT repeat additional two-frame `BoxEmpty` sleeps before pasting the wake batch, keeping hook-triggered wake delivery within short harness hook timeouts.

#### Scenario: Hook-triggered wake drains after a single locked reachability check
- **WHEN** `hqnudge.drain` acquires `hqinput` lock and confirms `ReachEmpty` on the HQ pane
- **THEN** the legacy paste+Enter path delivers the batch without repeating redundant 300ms two-frame sleeps prior to `paste`
