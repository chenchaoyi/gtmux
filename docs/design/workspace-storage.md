# HQ Workspace Storage, Compaction, and Performance Guards

[中文](workspace-storage.zh.md)

## Directory Layout

Every HQ workspace is self-contained under `<hq-home>/workspace/` (default `~/.config/gtmux/hq/workspace/`):

```text
<hq-home>/workspace/
├── records.json                        # Hot schema-3 atomic working snapshot (backed up automatically)
├── runtime/                            # Ephemeral runtime poll state (excluded from automatic backups)
│   └── scan-cursor.json                # Round-robin goal-scan cursor (avoids idle records.json rewrites)
├── archives/                           # Append-only cold history (excluded from 15-min automatic backups)
│   ├── manifest.json                   # Compaction summary & shard inventory
│   ├── changes/
│   │   └── YYYY-MM.jsonl               # Archived Change audit entries partitioned by UTC month
│   ├── reconciliations/
│   │   └── YYYY-MM.jsonl               # Archived settled Reconciliation entries partitioned by UTC month
│   └── assessments/
│       └── YYYY-MM.jsonl               # Archived settled AssessmentReceipt entries partitioned by UTC month
└── .lock / .delivery-lock / .goal-drive-lock / .goal-check
```

### Role Boundaries

| Path | Role | Mutability | Automatic HQ Backup (`automatic-v1`) |
|---|---|---|---|
| `workspace/records.json` | Hot working state (`matters`, `messages`, `intent_attempts`, `observation_cursors`, active/recent `reconciliations`, `assessments`, and recent `changes`) | Atomic temp+sync+rename | **Included** (64 MiB limit, restore-preflight validated) |
| `workspace/runtime/` | Disposable polling cursors (`scan-cursor.json`) | Atomic temp+rename | **Excluded** |
| `workspace/archives/` | Structured cold audit history partitioned by UTC `YYYY-MM` | Append-only JSONL + atomic `manifest.json` | **Excluded** (keeps 15-minute backups small and under the 128 MiB restore limit) |

## Mechanisms

### 1. Stat-Validated Read Cache

`hqworkspace.Store` maintains a process-local cache keyed by canonical workspace directory and validated against `(os.SameFile, size, mtime_ns)` of `records.json`:

- `HasPendingMessages()` checks `os.Stat(records.json)` first. On an unchanged file, it returns the cached result with **zero disk reads, zero JSON decodes, and zero heap allocations**.
- `Store.write()` invalidates the cache immediately upon atomic rename and uses a fast-path size check for `validateRestoredSize` when the serialized snapshot plus worst-case pending-message expansion is well below `MaxSnapshotBytes` (64 MiB).

### 2. Zero-Rewrite Idle Sweeps

- **`ScanGoals`**: Reads the round-robin cursor from `runtime/scan-cursor.json` (falling back to `d.GoalScanAfter`), pre-checks the next batch read-only using an O(1) matter-to-reconciliation index, and updates only `runtime/scan-cursor.json` when no matter requires a state change. No `goal-scan` noise entries are appended to `changes`.
- **Routine Event Ingestion**: When `events.jsonl` advances with zero workspace-relevant observations and no sequence gap, `ingestWorkspaceObservations` defers writing empty `observation-checkpoint` transactions until a real observation, gap, 400 skipped events, or 15 minutes have elapsed.

### 3. Archive-Before-Prune Compaction

`Store.Compact(now, policy)` (CLI: `gtmux hq workspace compact [--json]`, automatic trigger: `serve` slow tick every 6 hours or promptly when `records.json >= 8 MiB` with a 10-minute cooldown):

1. **Protected records (never pruned)**:
   - All `matters`, `messages`, `intent_attempts`, and `observation_cursors`.
   - All non-terminal `reconciliations` (`pending`, `leased`, `deferred`, `conflict`).
   - Current `goal-followup`, `responsibility`/`drive`, and `intent_attempts` relay observations (`relay-*`, `inbox:*`, `fetched:*`, `attribution:*`).
   - Any reconciliation touched in the last 24 hours, plus any assessment referenced by a surviving hot reconciliation.
   - The newest hot tail of `changes` (at least 500 entries, up to 2,000 entries within 7 days).
2. **Non-reingestion tombstones (`archived_observations`)**:
   - Whenever `Compact` prunes a settled reconciliation whose ID is not strictly cursor-bounded (`event-<seq>` with `seq <= observation_cursors["events"]`), it records a lightweight tombstone (`id -> archived_at`) in `records.json`'s `archived_observations` map.
   - Both `recordObservation` and `ingestWorkspaceObservations` consult `IsArchivedObservation(id)` so historical relay/fetched files remaining on disk are never re-ingested as `pending`.
3. **Crash-safe order**:
   - Under `.lock`, partition eligible cold records by UTC `YYYY-MM`, append and `fsync` each JSONL shard under `workspace/archives/{changes,reconciliations,assessments}/`, and atomically update `workspace/archives/manifest.json`.
   - Only after archive durability succeeds, prune those entries from `Database`, append one `compact` summary entry to `changes`, and atomically replace `records.json`.

## Lightweight CI Performance Guards

Rather than running flaky wall-clock benchmarks on shared GitHub Actions runners, performance invariants are enforced inside regular `go test -race` using deterministic counters and size bounds:

- **Decode budget**: Repeated `HasPendingMessages()` calls on an unchanged snapshot must trigger 0 additional JSON decodes.
- **Write budget**: Idle `ScanGoals()` sweeps and routine-only event ingestion loops must trigger 0 `records.json` rewrites and 0 noise `changes` entries.
- **Growth & backup budget**: Compaction over thousands of aged records must reduce hot snapshot size, preserve active state and monthly JSONL shards, and keep automatic HQ snapshots free of `workspace/runtime/` and `workspace/archives/`.
