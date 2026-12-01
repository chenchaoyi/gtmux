## ADDED Requirements

### Requirement: Radar propagates StopFailure outcome and error summary on tmux panes
When a tmux pane settles to idle with `turn-outcome == "error"`, the radar SHALL mark the pane `Errored: true`, populate `ErrorText` from `turn-error/<pane>` when the transcript omits the error, and clear `Latest`.

#### Scenario: Antigravity StopFailure without transcript error surfaces as errored idle
- **WHEN** `gtmux hook --agent agy Stop` receives `terminationReason: "ERROR"` with a transport 404 summary not written to `transcript.jsonl`
- **THEN** `turn-outcome/<pane>` records `"error"`, `turn-error/<pane>` stores the clamped error summary, and `GatherAgents` reports `status: "idle"`, `error: true`, `error_text` populated, and `latest: false`
