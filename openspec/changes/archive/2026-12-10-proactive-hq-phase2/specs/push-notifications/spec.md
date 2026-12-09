## ADDED Requirements

### Requirement: Gated Dynamic HQ Summary Push (`hq-highlight`)
The local server MUST provide a master-only `POST /api/hq/notify` endpoint (invoked by `gtmux hq notify`) that delivers HQ-authored summary pushes (`kind: "hq-highlight"`) under quiet-hours, presence, hourly rate-limit, and dedup cooldown gates, and mobile apps MUST route notification taps to the target pane/session or HQ view.

#### Scenario: Quiet hours and DeepFocus suppress non-critical HQ highlight pushes
- **WHEN** `gtmux hq notify` sends a non-critical highlight during configured quiet hours or while presence is `deep_focus`
- **THEN** the server suppresses delivery, records the suppression reason in the audit journal, and sends zero push requests to the relay.

#### Scenario: Hourly cap and dedup cooldown bound HQ highlight notifications
- **WHEN** repeated highlights target the same dedup key within the cooldown window or exceed the hourly rate ceiling
- **THEN** the server suppresses excess notifications and returns a structured suppressed verdict without calling the relay.
