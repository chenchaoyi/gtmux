# Proposal: Knowledge Base KMS Phase 3 — Safe In-Place CAS Editing & Revision History

## Why
Phases 1 and 2 established a calm, monochrome-first 3-pane Knowledge Base and a cross-surface governance loop (`+ Capture`, 1-step `Promote + Apply`, `Dismiss`, `Confirm`, `Sync`). However, users still cannot directly fix typos, refine Markdown prose, or inspect prior revisions of a knowledge entry from Web, macOS, or Mobile without dropping to the terminal or asking HQ to rewrite the entry.

Direct editing must be safe by construction: it must use optimistic concurrency control (`base_revision` CAS via `ApplyReview`), preserve append-only ledger provenance and sensitive-entry encryption at rest, report stale-revision conflicts cleanly (`409 Conflict`) without discarding user drafts, and surface read-only revision history so users can trace how an entry evolved.

## What Changes
- **Go Core & CLI (`internal/knowledge`)**:
  - Preserve `Sensitive` flag and encrypt revised bodies via `encryptSensitiveOp` inside `ApplyReview` so editing a sensitive vault entry never writes plaintext to `.ledger.jsonl`.
  - Add `KnowledgeRevise` (wrapping `ApplyReview` with CAS `base_revision` check and typed `ErrRevisionConflict`) and `KnowledgeHistory` (returning bounded newest-first lineage rows with masked bodies for encrypted records unless `reveal=true`).
  - Add CLI subcommands `gtmux knowledge revise` (with `--base-revision`, `--title`, `--body` / `--body-file`, `--why`) and `gtmux knowledge history` (with `--json`, `--reveal`).
- **Owner-Only HTTP API (`internal/server`, `internal/app`)**:
  - Add owner-only `POST /api/hq/knowledge/revise` (`403` for guests, `409 Conflict` on stale `base_revision`, audited as `knowledge_write`) returning `ReviewResult` (including `pending_carriers` when an active rule needs carrier refresh).
  - Add owner-only `GET /api/hq/knowledge/history?id=...&reveal=0|1` (`403` for guests).
- **Web, macOS, and Mobile UIs**:
  - Add a calm, monochrome in-place Markdown editor (`Edit` button in reader toolbar / `More` menu, Write/Preview toggle, Title, Body, revision reason, CAS Save with conflict handling preserving drafts) gated on explicit reveal for sensitive entries.
  - Add a read-only `Revision history` section in Entry Info showing predecessor timestamps, reasons, and titles without leaking unrevealed sensitive content.

## Surfaces
- **Terminal / CLI**: `gtmux knowledge revise` and `gtmux knowledge history` expose CAS editing and lineage inspection directly from the HQ home.
- **Menu bar (macOS)**: `HQKnowledgeView` adds an `Edit` sheet with Write/Preview Markdown editing backed by `gtmux knowledge revise` and a read-only `Revision history` disclosure in Entry Info.
- **Phone (iOS/Android)**: `KnowledgeEntryReader` and `KnowledgeSheet` add in-place Markdown editing via `More -> Edit` with CAS conflict handling and a read-only `Revision history` disclosure in Entry Info.
- **iPad**: Inherits the full in-place editor and revision history inside the `>= 680pt` split `KnowledgeSheet`.
- **Web**: Standalone `#kb-workspace` adds an in-place Write/Preview Markdown editor in the reader canvas and a read-only `Revision history` panel in the Inspector.
