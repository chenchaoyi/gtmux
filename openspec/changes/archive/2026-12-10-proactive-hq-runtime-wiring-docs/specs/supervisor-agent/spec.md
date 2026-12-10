## ADDED Requirements

### Requirement: Live HQ highlight notifications enforce VoI suppression and self-check surfaces passive omission hints
`POST /api/hq/notify` SHALL evaluate non-critical highlights through `EvaluateVoI` so targets actively focused by the commander (`<60s` idle) or below VoI skip bounds are suppressed (`voi-*`) without consuming the hourly push slot, and due `selfCheckSensor` passes SHALL surface passive omission hints derived from suppressed audit records followed by manual human intervention.

#### Scenario: Actively focused target pane suppresses non-critical HQ highlight via VoI without consuming hourly quota
- **WHEN** `POST /api/hq/notify` receives a non-critical highlight for a pane where `HQNotifyVoI` reports `voi-user-actively-focused`
- **THEN** the server returns `200 OK` with `suppressed: true`, `reason: "voi-user-actively-focused"`, invokes zero relay pushes, audits `gtmux:audit:hq-notify`, and leaves the hourly rate-limit ledger unchanged

#### Scenario: Due self-check surfaces passive omission hint when human rescues a pane after a suppressed alert
- **WHEN** `gtmux:audit:hq-notify` recorded a suppressed alert on pane `%7` and a human rescue instruction lands on `%7` within 30 minutes
- **THEN** `ExtractSuppressedAlerts` + `DetectPassiveOmissions` identifies the omission and formats a `passive-omission:` hint on the next due `selfCheckSensor` pass without triggering an unscheduled wake

### Requirement: HQ proposals and notify CLI subcommands expose discoverable help with exit code 0
`gtmux hq --help`, `gtmux hq proposals --help`, and `gtmux hq notify --help` SHALL document `proposals` and `notify` subcommands and flags cleanly and exit with status 0.

#### Scenario: Running help on HQ proposals and notify subcommands exits cleanly
- **WHEN** a user runs `gtmux hq --help`, `gtmux hq proposals --help`, or `gtmux hq notify --help`
- **THEN** each command prints structured usage covering `list | create | act` or `notify` flags and exits with code 0
