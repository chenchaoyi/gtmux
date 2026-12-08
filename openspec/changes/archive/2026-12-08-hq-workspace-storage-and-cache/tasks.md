# Tasks

## 1. Test design & OpenSpec validation
- [x] 1.1 Validate OpenSpec change `hq-workspace-storage-and-cache` with `--strict`
- [x] 1.2 Create, review, seal, and commit `docs/test/designs/hq-workspace-storage-and-cache.json` before editing test files

## 2. Stat-validated read cache & zero-churn fast path
- [x] 2.1 Add stat-validated process-local cache to `internal/hqworkspace/store.go` (`HasPendingMessages`, read-only snapshot view, cache invalidation on `write`, deterministic decode/write counters for tests)
- [x] 2.2 Optimize `Store.write()` restore-size preflight fast path when well below `MaxSnapshotBytes` while keeping exact validation near the limit
- [x] 2.3 Update `scheduleWorkspaceWork()` in `internal/app/hqworkspace_runtime.go` to use `HasPendingMessages()` and avoid blocking the SSE hub goroutine

## 3. Zero-rewrite idle scans & throttled empty checkpoints
- [x] 3.1 Move idle `ScanGoals` pagination cursor to `workspace/runtime/scan-cursor.json`, add O(1) matter reconciliation index in `internal/hqworkspace/followup.go`, and stop writing `goal-scan` noise on idle sweeps
- [x] 3.2 Throttle empty routine-only `events` checkpoints in `internal/app/hqworkspace_reconcile.go` while keeping immediate commits on real observations and gaps

## 4. Structured compaction, backup policy & CLI
- [x] 4.1 Implement `internal/hqworkspace/compact.go` (archive-before-prune to `workspace/archives/{changes,reconciliations,assessments}/YYYY-MM.jsonl` + `manifest.json`)
- [x] 4.2 Update `internal/hq/archivepolicy.go` to exclude `workspace/runtime/` and `workspace/archives/` from automatic HQ backups
- [x] 4.3 Wire periodic/threshold-triggered compaction in `internal/app/serve.go` (`OnSlowTick`) and add `gtmux hq workspace compact [--json]` CLI command in `internal/app/hqworkspace.go`

## 5. Documentation, deterministic performance guards & verification
- [x] 5.1 Add bilingual storage architecture & maintenance docs (`docs/design/workspace-storage.md` and `docs/design/workspace-storage.zh.md`)
- [x] 5.2 Implement deterministic CI-safe performance guard tests and update `docs/test/implementations.json` + refresh
- [x] 5.3 Run `make check`, `./scripts/check-design.sh`, `openspec archive hq-workspace-storage-and-cache --yes`, and verify PR history ordering
