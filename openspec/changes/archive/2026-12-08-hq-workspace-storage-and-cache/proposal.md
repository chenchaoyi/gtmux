# Proposal: HQ workspace structured storage, compaction, and zero-churn caching

## Why

Live profiling of `gtmux serve` (v1.0.247) revealed that `hq/workspace/records.json` had grown to **56.21 MiB** (88% of the `64 MiB` hard write cap), driving ~28.5% continuous single-core CPU, ~580 MiB RSS, and hundreds of GB/day of SSD rewrites:

1. **Unbounded inline history**: `changes` (211k entries, 31.2 MiB), settled `reconciliations` (14.3k entries, 15.5 MiB), and settled `assessments` (13.9k entries, 9.0 MiB) accumulate in `records.json` forever while active `matters` + `messages` occupy only ~3.4 MiB.
2. **Noise full-snapshot rewrites**: `ScanGoals` rewrites the entire `records.json` every 30s just to advance `GoalScanAfter` and emit a `goal-scan` change even when zero matters changed; `ingestWorkspaceObservations` rewrites `records.json` every 30s with `observation-checkpoint` even when zero workspace observations arrived.
3. **Uncached 3-second synchronous reads**: `scheduleWorkspaceWork()` reads and JSON-unmarshals the entire 56 MiB `records.json` every 3 seconds synchronously on the SSE hub goroutine just to check whether any message is `pending`/`submitting`.
4. **Heavy O(M × R) scan and backup bloat**: `syncGoal` scans all `reconciliations` for every scanned matter, and every 15-minute automatic HQ snapshot compresses the 56 MiB file into a 17.6 MiB tarball.

## What Changes

- **Structured workspace storage layout** under `<hq-home>/workspace/`:
  - `records.json` — bounded, hot schema-3 working snapshot (protected by automatic HQ backups).
  - `runtime/scan-cursor.json` — ephemeral round-robin goal-scan cursor (excluded from HQ automatic backups), preventing no-op `records.json` rewrites.
  - `archives/{changes,reconciliations,assessments}/YYYY-MM.jsonl` + `archives/manifest.json` — append-only, UTC-month-partitioned cold audit archives (excluded from 15-minute automatic HQ core snapshots so backups stay small and within the 128 MiB restore limit).
- **Stat-validated read cache & zero-churn fast path**:
  - `hqworkspace.Store` maintains a process-local stat-validated `(dev, ino, size, mtime)` summary/snapshot cache so `HasPendingMessages()` and read-only checks perform 0 disk reads and 0 JSON decodes when `records.json` has not changed.
  - `scheduleWorkspaceWork()` uses `HasPendingMessages()` and keeps work off the SSE hub's hot path.
- **Zero-rewrite idle scans & throttled empty checkpoints**:
  - `ScanGoals()` pre-checks batches read-only using an O(1) matter-indexed map and updates only `runtime/scan-cursor.json` when no matter changes, without appending `goal-scan` noise to `changes`.
  - `ingestWorkspaceObservations()` throttles empty routine-only `events` cursor checkpoints in `records.json` (committing immediately on any real observation, gap, >=400 skipped events, or >=15 min elapsed) while retaining an in-memory skip cursor.
  - `Store.write()` skips the redundant second JSON encode in `validateRestoredSize()` when the serialized size plus worst-case pending-message expansion is strictly below `MaxSnapshotBytes`.
- **Safe archive-before-prune compaction + CLI**:
  - `Store.Compact(now, policy)` durably appends aged/excess `changes` and settled `reconciliations`/`assessments` to `workspace/archives/` (syncing shards and `manifest.json` first) before pruning them from `records.json`, while preserving all active/pending/leased/deferred/goal-followup records and recent history.
  - Wired into `serve` slow tick (time-gated to every 6 hours, or immediately when `records.json` exceeds the soft 8 MiB threshold) and exposed via `gtmux hq workspace compact [--json]`.
- **Deterministic CI-safe performance guards**:
  - Operation-count, rewrite-count, and bounded-size unit tests (no wall-clock benchmark flakiness) run inside normal `go test -race` to prevent regressions.

## Surfaces

- **terminal / CLI**: Adds `gtmux hq workspace compact [--json]` to manually compact and report archived counts/size delta; existing workspace commands (`list`, `show`, `act`, `drain`, `reconcile`) remain fully compatible with schema 3 and faster on large workspaces.
- **macOS menubar (`GtmuxBar`)**: Benefits transparently from lower `gtmux serve` CPU/memory usage and faster `/api/workspace` responses; no UI contract change.
- **phone / iPad (mobileapp)**: Benefits transparently from non-blocking SSE hub ticks and faster workspace API responses; no wire protocol change.
- **Web**: Benefits transparently from faster workspace reads and non-blocking SSE ticks; no wire protocol change.

## Impact

- Affected packages: `internal/hqworkspace`, `internal/hq`, `internal/app`.
- Documentation: bilingual storage architecture & maintenance guide (`docs/design/workspace-storage.md` + `docs/design/workspace-storage.zh.md`).
- Schema compatibility: `records.json` remains `schema: 3`, preserving full forward/backward compatibility with existing restore validation and 64 MiB capacity guards.
