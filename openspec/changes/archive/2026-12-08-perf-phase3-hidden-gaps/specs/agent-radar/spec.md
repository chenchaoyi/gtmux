## ADDED Requirements

### Requirement: Per-gather resume memoization and batched native process checks
During a single radar gather, live-resume and Codex frontend lookups SHALL be memoized per pane, `CodexFrontendForPaneReadiness` SHALL inspect `BridgePID` once, and `native.Live` SHALL batch exact-snapshot PID checks into a single `ps` call (zero when empty).

#### Scenario: Single gather memoizes per-pane resume and frontend lookups
- **WHEN** `gatherAgentsScoped` evaluates a pane across status, idle-since, completion, and HQ thread title resolution
- **THEN** `LoadLive` and `CodexFrontendForPane` execute at most once per pane in that gather pass

#### Scenario: Native live liveness batches process reads
- **WHEN** `native.Live` inspects multiple exact-snapshot native sessions
- **THEN** it performs one batched process query and zero queries when the store is empty

### Requirement: Throttled serve polling persistence and owner-only resource endpoint
Idle `dshfeed` ticks SHALL skip unchanged progress rewrites, `hqpane` SHALL throttle `last-seen-hq` writes and reuse one lookup per slow tick, `hub.tick()` SHALL throttle unchanged remote-client heartbeats, `serve` SHALL pace verified `session-closed` hook checks, and `GET /api/resource` SHALL serve owner-only snapshots.

#### Scenario: Idle dshfeed and remote-client heartbeats avoid steady-state disk churn
- **WHEN** an attached `dsh` session has no new bytes or SSE clients remain unchanged across ticks
- **THEN** `dshfeed` performs zero `saveProgress` rewrites and `hub.tick()` throttles `onClients` heartbeats while emitting immediately on connect/disconnect

#### Scenario: Owner-only resource API serves snapshots and blocks guests
- **WHEN** an authenticated client requests `GET /api/resource`
- **THEN** an owner token receives the machine resource JSON snapshot and a guest token receives HTTP 403
