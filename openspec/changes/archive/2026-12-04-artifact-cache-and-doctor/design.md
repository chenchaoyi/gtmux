# Design: Conversation Document Cache Reclaim, Honest Capacity Errors, and Doctor Repair

## Context

`internal/artifact` stores content-verified snapshots in `state.RootStorePath("artifacts")` so paired devices never read arbitrary server paths directly. Two distinct workflows write into this store:
1. **Explicit immutable publications** (`gtmux artifact add FILE --session-id ID`): returns a canonical `gtmux-file:<id>` link expected to stay immutable even if the source changes or disappears.
2. **Automatic conversation link reads** (`artifact.Linked`): created on demand when an owner taps a verified local Markdown link in a conversation. Every edit to an `.html` or `.md` file followed by another tap creates a new `.data` snapshot.

Previously both paths shared a hard 240 MiB / 256-file ceiling with no distinction and no eviction, turning transient preview clicks into permanent quota exhaustion.

## Decisions

### 1. Pool Sizing and Pinned vs Automatic Metadata

- Increase `MaxStoredBytes` to `512 << 20` (512 MiB) and `MaxFiles` to `512`, keeping `MaxBytes` at `30 << 20` (30 MiB per single file).
- Add `Automatic bool` (`json:"automatic,omitempty"`) to `artifact.File`. `Add` writes `Automatic: false`; `Linked` writes `Automatic: true`. Legacy `.json` records without the field deserialize as `Automatic: false` so pre-existing snapshots are never silently evicted during `add()`, though stale missing `/tmp` snapshots remain eligible for explicit `Prune` / `doctor --fix`.

### 2. Bounded On-Write Cache Eviction Without False Revocation

When `add()` holds `.lock` and sees `count >= MaxFiles || total+out.Bytes > MaxStoredBytes`, it collects eviction candidates among existing `Automatic == true` snapshots (excluding `out.ID` itself) ordered by:
1. Superseded automatic snapshots for the exact same `(SessionID, HomeID, Source)` (oldest `Sequence` first);
2. Automatic snapshots whose temporary source path (`/tmp/`, `/private/tmp/`, or `os.TempDir()`) no longer exists and whose `CreatedAt` is older than 7 days (`StaleTempMaxAge`), oldest `Sequence` first;
3. Automatic snapshots whose `Source` is still an owned regular file on disk (`recreatableSource`), oldest `Sequence` first.

Eviction removes `<id>.json` and `<id>.data` inside `os.OpenRoot(directory())` and **does not** record `<id>` in `.revocations`: cache eviction is capacity management, not user revocation, so clicking that conversation link again re-snapshots the live source transparently. Explicit `Remove(id)` continues to record `.revocations` so deliberately revoked snapshots are never resurrected. If pinned (`Automatic == false`) and non-evictable entries still leave insufficient room, `add()` returns `ErrLimit`.

### 3. Explicit Prune API, CLI Verb, and Doctor Check/Fix

- `artifact.Inspect(now time.Time)` scans `artifacts/` and returns total count, total bytes, and reclaimable count/bytes across:
  - Superseded `Automatic == true` copies where a higher-`Sequence` copy exists for the same `(SessionID, HomeID, Source)`;
  - Snapshots (including legacy pre-`Automatic` snapshots) whose source lies under `/tmp/`, `/private/tmp/`, or `os.TempDir()` and no longer exists on disk (`!os.ErrNotExist` checked safely via `Lstat`);
  - `Automatic == true` copies older than 30 days whose source file still exists as an owned regular file on disk.
- `artifact.Prune(now time.Time)` acquires `.lock` and removes those reclaimable copies without touching `.revocations` or source files.
- `gtmux artifact prune [--json]` exposes manual cleanup.
- `measureStateStorage` classifies `"artifacts"` under `f.working` instead of `f.unclassified`.
- `rowArtifacts()` in `gtmux doctor` reports `conversation previews` / `会话文件预览`:
  - `stMiss` when `Files >= MaxFiles || Bytes >= MaxStoredBytes` (new pinned publications blocked);
  - `stRec` when `Files >= MaxFiles*4/5 || Bytes >= MaxStoredBytes*4/5 || ReclaimableBytes >= 100<<20`;
  - `stInfo` otherwise.
- `doctor --fix` runs `stepArtifactPrune` (`"artifact-cache"`) whenever `rowArtifacts()` is `stRec` or `stMiss` and `ReclaimableFiles > 0`.

### 4. Distinct HTTP 507 `document_storage_full` Across All Clients

- In `internal/server/artifacts.go`, if `errors.Is(err, artifact.ErrLimit)`, respond with `507 Insufficient Storage` and `{"error":"document preview storage is full on the server","code":"document_storage_full"}` instead of `404 document_unpublished`.
- Web (`references.ts` -> `documents.js`, `app.js`), iOS (`DocumentTransport.swift`, `DocumentStatusView.swift`), and Android (`DocumentTransport.kt`, `DocumentActivity.kt`) map HTTP `507` to localized storage-full copy with a Retry action.
