## ADDED Requirements

### Requirement: Cold-start baseline anchoring prevents pre-HQ history avalanches

When `gtmux hq` initializes a brand-new HQ home for the first time, it SHALL anchor unset perception and maintenance baselines (consumption watermark, distillation watermark, self-check timestamp, and summary tick cursor) to the current time and latest event sequence so pre-HQ history is never treated as owed work. Existing markers SHALL NOT be overwritten.

#### Scenario: First-time HQ launch anchors unset baselines cleanly

- **WHEN** a user who has accumulated historical events runs `gtmux hq` for the very first time (seeding a fresh HQ home)
- **THEN** unset consumption, distill, self-check, and tick baselines are anchored to `(now, latestSeq)` and any pre-HQ tally is cleared
- **AND** slow-tick maintenance sensors do not immediately fire historical `distill`, `self-check`, `tick`, or `unread` wakes

### Requirement: Startup cooldown defers standing sensors without blocking urgent wakes

On every fresh HQ launch or revive, gtmux SHALL record a startup timestamp and defer low-priority standing and maintenance sensors (`distill`, `self-check`, `mine`, `tick`, `unread`) for 5 minutes, while keeping urgent real-time decision wakes (`waiting`, `asks`, `crash`, `agent-relay`) immediate.

#### Scenario: Standing sensors defer during the startup cooldown window

- **WHEN** HQ has launched or revived within the last 5 minutes
- **THEN** `distill`, `self-check`, `mine`, `tick`, and `unread` sensors defer without firing
- **AND** normal sensor evaluation resumes once the 5-minute cooldown expires

### Requirement: Automatic first-pass transcript mining is bounded

Automatic first-pass transcript mining triggered by the resident slow tick SHALL bound its cold-start lookback to 24 hours and cap appended candidates per automatic pass to the 15 newest leads, while explicit manual `gtmux knowledge mine` CLI runs SHALL retain their configured `--since` window.

#### Scenario: Cold-start automatic mining caps lookback and spool volume

- **WHEN** the resident `mineSensor` runs its first automatic pass on a machine with weeks of historical session logs
- **THEN** it looks back at most 24 hours and appends at most 15 newest candidates to the pending-distill spool

### Requirement: Long-absence recovery switches to snapshot rebuild and audited stale-queue collapse

When unconsumed event debt exceeds 200 events or its oldest unconsumed event is at least 6 hours old (even without a sequence gap), `unreadSensor` SHALL direct HQ to rebuild from `gtmux digest --json` and acknowledge through the scanned max sequence. On HQ start or revive, gtmux SHALL collapse ordinary pending transient wakes older than 2 hours into one summary wake while auditing each collapsed entry as `expired-offline`, leaving urgent, fresh, and protected queue files intact.

#### Scenario: Large or aged unread backlog emits snapshot rebuild guidance

- **WHEN** HQ has more than 200 unconsumed events or an unconsumed event at least 6 hours old with no sequence gap
- **THEN** `unreadSensor` emits an `unread` knock directing HQ to run `gtmux digest --json` and `gtmux events --ack <maxSeq>`

#### Scenario: Stale transient offline wakes collapse with audit while preserving urgent and protected wakes

- **WHEN** `CollapseStaleOnStart` runs with ordinary transient wakes (`done`, `goal-changed`, `new-session`, `tick`, `unread`, `resolved`, `reap-suggest`, standing warnings) older than 2 hours alongside urgent (`waiting`, `asks`, `crash`, `agent-relay`), fresh (<2h), and protected (`.hqrelay`, `.hqwaiting`, `.sending`) entries
- **THEN** only the expired ordinary transient wakes are removed and audited as `expired-offline`, one compact summary wake is queued, and all urgent, fresh, and protected entries remain intact
