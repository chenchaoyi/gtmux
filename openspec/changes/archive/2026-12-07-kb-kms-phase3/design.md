# Design: Knowledge Base KMS Phase 3 — Safe In-Place CAS Editing & Revision History

## Architecture
1. **Single CAS Write Transaction (`ApplyReview`)**:
   - All direct edits route through `internal/knowledge.ApplyReview` (lock-serialized via `withKnowledgeLock`), enforcing `base_revision == entryRevision(liveEntry)`.
   - `prepareReview` preserves `op.Sensitive = e.Sensitive`, and before appending to `.ledger.jsonl`, `ApplyReview` encrypts `op.Body` and `op.Alt.Body` via `encryptSensitiveOp` whenever `op.Sensitive` is true.
   - A mismatch against `entryRevision(e)` returns a wrapped `ErrRevisionConflict` so `POST /api/hq/knowledge/revise` responds with HTTP `409 Conflict`.
   - When revising a promoted standing rule, `ApplyReview` preserves its audience/promotion metadata and returns its ID in `pending_carriers` so clients prompt the user to re-apply/sync without auto-mutating external agent files unexpectedly.
2. **Read-Only Revision Lineage (`KnowledgeHistory`)**:
   - Walks `.ledger.jsonl` across `add` and `supersede` records linked to `id` (following predecessor `Supersedes` links when an entry was renamed), returning newest-first rows capped at 30 revisions.
   - Sensitive/encrypted historical revisions omit `Body` unless `reveal=true` is explicitly requested and the vault key is available.
3. **Cross-Surface Calm Editing UX**:
   - Editing is intentionally opt-in (`Edit` button in reader toolbar on Web/macOS; `More -> Edit` on Mobile), keeping reading as the serene default.
   - For sensitive entries, `Edit` is disabled while masked so the user never accidentally overwrites encrypted prose with an empty buffer.
   - On `409 Conflict`, all surfaces keep the user's edited draft intact and explain that the entry changed concurrently so they can refresh and compare.
   - `Ask HQ to revise` remains side-by-side for AI-assisted rewrites.
