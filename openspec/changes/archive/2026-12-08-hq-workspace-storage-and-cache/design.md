# Design: HQ workspace structured storage, compaction, and zero-churn caching

## Context

`hqworkspace.Store` persists the entire HQ workspace state in a single atomic JSON file (`<hq-home>/workspace/records.json`, schema 3, hard limit 64 MiB). Over months of continuous operation, `records.json` grew to 56.21 MiB because:
1. Every 30s `ScanGoals` updated `GoalScanAfter` and appended a `goal-scan` change.
2. Every 30s `ingestWorkspaceObservations` updated `ObservationCursors["events"]` and appended an `observation-checkpoint` change even with zero observations.
3. Settled `reconciliations`, `assessments`, and `changes` were never archived out of the hot snapshot.
4. Every 3s `scheduleWorkspaceWork()` called `s.Read()` synchronously on the SSE hub loop without caching.

## Goals / Non-Goals

**Goals:**
- Define a clean, self-contained, human-inspectable directory layout under `<hq-home>/workspace/`.
- Eliminate idle disk reads, idle JSON decodes, and idle full-snapshot rewrites.
- Compact historical `changes` and settled `reconciliations`/`assessments` into structured monthly JSONL archives without losing auditability or active goal/reconciliation state.
- Keep automatic 15-minute HQ snapshots (`internal/hq/archivepolicy.go`) small by excluding `workspace/runtime/` and `workspace/archives/` while continuing to protect `workspace/records.json`.
- Add deterministic, zero-flake, CI-safe performance regression guards (counting decodes, writes, and bounded size rather than wall-clock timings).

**Non-Goals:**
- Replacing JSON with SQLite (must stay cgo-free and preserve schema-3 atomic snapshots and existing restore validation).
- Modifying wire schemas for CLI/HTTP/Web/macOS/Mobile clients.
- Radar / `tmux` / `servermode` CPU optimizations (handled in Phase 2).

## Decisions

### 1. Structured directory layout under `<hq-home>/workspace/`

```text
<hq-home>/workspace/
├── records.json                        # Hot schema-3 atomic snapshot (protected by HQ automatic backups)
├── runtime/                            # Ephemeral runtime poll state (excluded from HQ automatic backups)
│   └── scan-cursor.json                # {"goal_scan_after": "<matter-id>", "updated_at": <unix>}
├── archives/                           # Cold append-only audit archives (excluded from 15-min HQ automatic backups)
│   ├── manifest.json                   # Compaction metadata + shard inventory
│   ├── changes/
│   │   └── YYYY-MM.jsonl               # Archived Change rows partitioned by UTC month
│   ├── reconciliations/
│   │   └── YYYY-MM.jsonl               # Archived settled Reconciliation rows partitioned by UTC month
│   └── assessments/
│       └── YYYY-MM.jsonl               # Archived settled AssessmentReceipt rows partitioned by UTC month
└── .lock / .delivery-lock / .goal-drive-lock / .goal-check
```

- Keeping `runtime/` and `archives/` inside `<hq-home>/workspace/` preserves `hqworkspace.New(home)` isolation across production, custom `GTMUX_HQ_HOME`, and `t.TempDir()` tests.
- In `internal/hq/archivepolicy.go`, `automaticFile()` returns `false` for `workspace/runtime/` and `workspace/archives/`, keeping automatic backups small and safe from the 128 MiB restore cap.

### 2. Stat-validated process-local read cache

- `Store` maintains a process-local cache keyed by canonical `s.dir` storing file identity `(dev, ino, size, mtimeNs)`, `hasPendingMessages bool`, `revision uint64`, and an optional decoded snapshot for read-only inspection (`readCached()`).
- `HasPendingMessages()` checks `os.Stat(records.json)` first. On stat hit, it returns the cached bool with **0 reads, 0 JSON decodes, 0 allocations**.
- `Read()` retains full mutation safety: callers that may mutate the returned `Database` get an independent value (or fresh decode on miss); internal read-only helpers (`HasPendingMessages`, `ScanGoals` pre-check) use the cached immutable view without copying 50 MB maps.
- `Store.write()` updates/invalidates the cache entry immediately after atomic rename.

### 3. Zero-rewrite idle `ScanGoals` and throttled empty `Ingest`

- `ScanGoals(now, limit)`:
  1. Reads the current cursor from `runtime/scan-cursor.json` (falling back to `d.GoalScanAfter` if absent).
  2. Performs a read-only check on the next `limit` matters using a pre-built `map[string][]string` index of non-superseded `goal-followup` reconciliations by `MatterID` (O(R) once instead of O(limit × R)).
  3. If no matter in the batch needs a mutation, writes ONLY `runtime/scan-cursor.json` (atomic temp+rename, ~80 bytes) when the cursor changes. Zero `records.json` rewrites and zero `goal-scan` entries appended to `changes`.
  4. If any matter needs a mutation, runs `s.transaction(...)` with the indexed `syncGoal`, updates `d.GoalScanAfter = cursor` without appending a noisy `goal-scan` change, and updates `runtime/scan-cursor.json`.
- `ingestWorkspaceObservations` (`internal/app/hqworkspace_reconcile.go`):
  - Tracks an in-memory skip watermark `(storeDir, cursor, skippedThrough, lastCheckpointAt)`.
  - When `len(observations) == 0 && !gap`, skips `s.Ingest(...)` unless `last - cursor >= 400` or `now - lastCheckpointAt >= 900` (15 minutes). Any real observation or gap commits immediately.
  - `Store.Ingest(...)` itself keeps its exact transactional contract so direct callers and capacity tests behave identically.

### 4. Archive-before-prune compaction (`Store.Compact`)

Default `CompactionPolicy`:
- `HotChangesMax = 2000`, `HotChangesMaxAge = 7 * 24 * time.Hour` (keep at least the newest `HotChangesMin = 500` changes regardless of age; archive anything older than `HotChangesMaxAge` or exceeding `HotChangesMax`).
- `HotReconciliationsMax = 1000`, `HotReconciliationsMaxAge = 7 * 24 * time.Hour`, `MinProtectedAge = 24 * time.Hour`.
- Eligibility rules for archiving a `Reconciliation`:
  1. `State` MUST be terminal (`"assessed"`, `"superseded"`, `"recorded"`). Non-terminal states (`"pending"`, `"leased"`, `"deferred"`, `"conflict"`) are NEVER archived.
  2. MUST NOT be the current `goalKey(m)` of any open/needs-input matter, NOR referenced by any open/needs-input matter's `Responsibility`.
  3. Eligible if older than `HotReconciliationsMaxAge`, OR (older than `MinProtectedAge` and total settled count exceeds `HotReconciliationsMax`).
- Eligibility rules for archiving an `AssessmentReceipt`:
  - Eligible if not referenced by any remaining hot `Reconciliation.ReceiptID` and its `ObservationID` is no longer in hot `Reconciliations`.
- Crash safety:
  1. Acquire `.lock` and load `records.json`.
  2. Partition archived items by UTC `YYYY-MM` (using `At` / `ReceivedAt` / `OccurredAt`, `"unknown"` if `<= 0`).
  3. Append JSONL lines to `workspace/archives/{changes,reconciliations,assessments}/YYYY-MM.jsonl`, call `Sync()` on every written shard, and atomically write `workspace/archives/manifest.json` (with `Sync()` + rename + dir sync).
  4. Remove archived entries from `Database`, record a single `compact` audit entry in `d.Changes`, and atomically publish `records.json`.
- Automatic trigger:
  - In `serve` slow tick (`internal/app/serve.go`), `maybeCompactWorkspace()` checks `os.Stat(records.json)` (cheap, no read): runs compaction at most once every 6 hours, OR immediately (cooldown 10 min) whenever `records.json` exceeds `8 MiB`.

### 5. Fast-path restore size validation

- In `Store.write()`, count pending/submitting messages in `d.Messages`. If zero, `markRestored` is a no-op (existing fast exit). If non-zero and `len(b) + pendingCount*1024 < MaxSnapshotBytes - (1<<20)`, the serialized size is guaranteed well under `MaxSnapshotBytes`, skipping the redundant second full JSON encode. Near the boundary, the exact `validateRestoredSize(&d)` dry-run runs as before.

### 6. CI-safe performance regression guards

Rather than timing-sensitive benchmarks on noisy GitHub Actions VMs, add deterministic invariant tests in `go test`:
- Instrumented counters (`readDecodeCount`, `writeCount`) verify 0 decodes on repeated unchanged `HasPendingMessages()` calls and 0 rewrites on idle `ScanGoals()` / empty-observation `ingestWorkspaceObservations()` loops.
- Synthetic growth test seeds thousands of changes/reconciliations/assessments, runs `Compact()`, and asserts strict post-compaction size bounds, active-record preservation, structured monthly JSONL shard integrity, and automatic backup exclusion.
