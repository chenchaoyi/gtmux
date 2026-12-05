# Change: Conversation Document Cache Reclaim, Honest Capacity Errors, and Doctor Repair

## Why

Conversation document previews share a single private store (`artifacts/`) for both explicit immutable deliverables (`gtmux artifact add`) and automatic click-through snapshots created when an owner opens a local link in chat (`artifact.Linked`). Under the previous 240 MiB / 256-file ceiling with zero automatic eviction, opening 15–20 screenshot-rich HTML reports or iterating on the same file filled the store permanently. Worse, `POST /api/artifacts/resolve` mapped `artifact.ErrLimit` to `404 document_unpublished` ("Ask the sender for a new attachment link"), `measureStateStorage` left `artifacts/` unclassified, and `gtmux doctor` reported all green even when 100% of preview capacity was exhausted.

## What Changes

- Raise `artifacts/` store capacity from 240 MiB / 256 files to **512 MiB / 512 files** while keeping the 30 MiB per-file limit.
- Record `"automatic": true` on automatic conversation-link snapshots (`artifact.Linked`) while keeping explicit `gtmux artifact add` snapshots pinned (`automatic: false`).
- Automatically reclaim capacity inside `add()` before returning `ErrLimit` by evicting non-pinned (`automatic: true`) copies — prioritizing superseded older copies of the same `(session_id, home_id, source)` and oldest automatic copies whose source file remains a readable owned regular file (or whose temporary `/tmp` source is already gone past the 7-day retention window) — without adding evicted cache IDs to `.revocations` so later clicks re-snapshot cleanly.
- Add `artifact.Inspect` / `artifact.Prune`, CLI `gtmux artifact prune [--json]`, `gtmux doctor` storage classification (`artifacts` counted as runtime working data, plus dedicated `conversation previews` / `会话文件预览` health row), and `gtmux doctor --fix` interactive/unattended cache cleanup (`artifact-cache`).
- Return HTTP `507 Insufficient Storage` with `{"code":"document_storage_full","error":"document preview storage is full on the server"}` when `ArtifactResolve` or `ArtifactRelated` still hits `artifact.ErrLimit` (e.g. 512 MiB of explicit pinned deliverables), and present localized actionable `storage_full` / `.storageFull` recovery messaging with Retry across Web, iPhone, iPad, and Android.

## Surfaces

- **terminal**: `gtmux artifact prune [--json]` reclaims superseded automatic copies and expired missing-source temporary copies; `gtmux doctor` reports `conversation previews` capacity/reclaimable bytes and classifies `artifacts/` under runtime working data; `gtmux doctor --fix` offers the `artifact-cache` cleanup step.
- **menubar**: No UI layout change; benefits from bounded server storage and `gtmux artifact open` continuing to work without hitting false capacity cliffs.
- **phone**: Native iOS (`DocumentTransport.swift` / `DocumentStatusView.swift`) and Android (`DocumentTransport.kt` / `DocumentActivity.kt`) map HTTP `507` (`document_storage_full`) to localized preview-storage-full guidance with Retry instead of misleading "Ask the sender for a new attachment link".
- **iPad**: Shares the native iOS sheet document viewer (`DocumentTransport.swift` / `DocumentStatusView.swift`), surfacing the same localized storage-full message and Retry action.
- **Web**: `internal/server/web/app.js` and generated `documents.js` map HTTP `507` to `storage_full` with localized `gtmux doctor --fix` / `gtmux artifact prune` guidance.
