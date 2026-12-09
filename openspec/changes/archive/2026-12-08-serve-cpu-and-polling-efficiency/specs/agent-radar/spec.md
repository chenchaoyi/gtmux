# Agent Radar Delta Specification

## ADDED Requirements

### Requirement: Radar and transcript metadata lookups reuse stat-validated caches
Repeated radar polling against unchanged icon, profile, git HEAD, annotation, and transcript files SHALL reuse stat-validated process-local caches so unchanged files trigger zero redundant full-file reads or JSON parses, while any size or modification-time change invalidates the cache immediately.

#### Scenario: Steady-state radar and transcript probes avoid redundant file reads
- **WHEN** `BuiltinIconPath`, `LoadProfiles`, `gitInfo`, `AgySessionTitle`, `agyLastMessageError`, `LastMessageTime`, or `codexLastTurnEventIn` are called repeatedly while their backing files are unchanged
- **THEN** each unchanged lookup reuses its stat-validated cache with zero redundant full reads or parses
- **AND** modifying a backing file immediately returns the updated value on the next call

### Requirement: Frame and CPU accelerators avoid redundant disk truncates on static panes
`PaneFrameWorking` and `PaneCPUWorking` SHALL cache recent pane baselines per state directory in memory and throttle unchanged heartbeat disk writes while flushing immediately on state or content changes and staying within the cross-process staleness window.

#### Scenario: Static idle pane skips redundant disk writes within throttle window
- **WHEN** `PaneFrameWorking` or `PaneCPUWorking` is polled repeatedly for an unchanged pane within the throttle interval
- **THEN** unchanged polls avoid redundant `ReadFile` and `WriteFile` operations
- **AND** any content hash or active-CPU change flushes to disk immediately
