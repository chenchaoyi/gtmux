# HQ workspace Delta Specification

## ADDED Requirements

### Requirement: Workspace storage separates hot state, runtime cursors, and cold archives
The workspace store under `<hq-home>/workspace/` SHALL separate `records.json` (hot schema-3 snapshot), `runtime/` (disposable polling cursors such as `runtime/scan-cursor.json`), and `archives/` (monthly JSONL cold history under `changes/`, `reconciliations/`, and `assessments/` with `archives/manifest.json`). Automatic HQ core backups SHALL include `workspace/records.json` and exclude `workspace/runtime/` and `workspace/archives/`.

#### Scenario: Automatic HQ backup stays bounded after workspace archiving
- **WHEN** `workspace/runtime/scan-cursor.json` and `workspace/archives/...` shards exist alongside `workspace/records.json`
- **THEN** an automatic HQ snapshot includes `workspace/records.json`
- **AND** excludes `workspace/runtime/` and `workspace/archives/`

### Requirement: Workspace compaction archives cold history before pruning records
The workspace SHALL provide explicit and periodic compaction (`Store.Compact` and `gtmux hq workspace compact`) that durably writes aged or excess `changes` and settled (`assessed`, `superseded`, `recorded`) `reconciliations` and unreferenced `assessments` to monthly JSONL shards and `archives/manifest.json` before pruning them from `records.json`. Non-terminal reconciliations and active matter goals or responsibilities SHALL remain in `records.json`.

#### Scenario: Compaction shrinks an overgrown snapshot while preserving active state and full audit history
- **WHEN** `records.json` holds thousands of aged `changes` and settled `reconciliations`/`assessments` alongside active `pending`/`leased`/`goal-followup` items
- **THEN** `Compact` writes all pruned entries to `workspace/archives/{changes,reconciliations,assessments}/YYYY-MM.jsonl` and updates `workspace/archives/manifest.json`
- **AND** retains all active reconciliations, active goal follow-ups, and recent hot history in `records.json`
- **AND** reduces the hot `records.json` size substantially below its pre-compaction size

### Requirement: Idle workspace polling avoids redundant snapshot reads and rewrites
Workspace polling SHALL validate file identity via `stat` before re-decoding `records.json` and SHALL avoid full-snapshot rewrites on idle sweeps. `Store.HasPendingMessages()` SHALL serve unchanged files from cache; `Store.ScanGoals()` SHALL advance `runtime/scan-cursor.json` without rewriting `records.json` when no matter changes; periodic event ingestion SHALL defer empty routine-only checkpoint writes until a real observation, gap, count threshold, or checkpoint interval occurs.

#### Scenario: Repeated idle fast ticks and goal scans produce zero snapshot rewrites
- **WHEN** `records.json` has no pending messages and all scanned matters are steady
- **THEN** repeated `HasPendingMessages()` calls trigger zero additional JSON decodes after cache warm-up
- **AND** repeated `ScanGoals()` passes across all matters perform zero writes to `records.json` and append zero `changes` entries
- **AND** `runtime/scan-cursor.json` advances cleanly across batches
