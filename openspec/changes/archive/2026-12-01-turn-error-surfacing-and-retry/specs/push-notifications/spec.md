## ADDED Requirements

### Requirement: Worker StopFailure triggers burst-gated desktop attention and mobile error push alerts
When a non-supervisor worker transitions into errored idle (`StopFailure`), gtmux SHALL emit a burst-gated desktop `attention` notification when not viewed and a `kind: "error"` SSE/push alert routed to devices wanting `error`, `waiting`, or all kinds.

#### Scenario: Fresh errored-idle transition pushes alert with error summary
- **WHEN** a worker pane transitions from working to idle with `Errored: true` and `ErrorText`
- **THEN** the server hub emits `Alert{Kind: "error", ErrorText}` and `PushManager` delivers it to eligible tokens subscribed to `waiting` or all kinds with `options: 0`
