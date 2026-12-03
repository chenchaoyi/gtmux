## ADDED Requirements

### Requirement: Conversation document cache capacity and repair

`gtmux doctor` SHALL classify `artifacts/` as runtime working storage and report a `conversation previews` row flagging `stRec` at ≥80% capacity (or ≥100 MiB reclaimable) and `stMiss` when full. `gtmux doctor --fix` and `gtmux artifact prune` SHALL reclaim superseded automatic copies, missing `/tmp` copies older than 7 days, and live-source automatic copies older than 30 days without touching source files or live `artifact add` copies.

#### Scenario: Doctor flags preview cache pressure and repairs reclaimable entries

- **WHEN** `artifacts/` is full or ≥80% occupied and holds superseded automatic snapshots or expired missing `/tmp` snapshots
- **THEN** `gtmux doctor` flags `conversation previews` with reclaimable byte counts and classifies `artifacts/` under runtime working data
- **AND** running `gtmux doctor --fix --yes` or `gtmux artifact prune` removes only the reclaimable private copies while preserving explicit pinned copies and original source files
