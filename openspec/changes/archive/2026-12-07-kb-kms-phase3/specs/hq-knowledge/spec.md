## ADDED Requirements

### Requirement: Owner-only CAS revision endpoint and encrypted sensitive revisions
The knowledge engine and HTTP server MUST allow an authenticated owner to revise a live entry in place via `POST /api/hq/knowledge/revise` (and `gtmux knowledge revise` from HQ home) using `base_revision` optimistic concurrency control through `ApplyReview`. A stale `base_revision` MUST fail with `409 Conflict` without modifying the ledger, guests MUST receive `403`, and revising a sensitive entry MUST encrypt the revised body at rest before appending to the ledger.

#### Scenario: Concurrent edit returns 409 Conflict and sensitive edits stay encrypted
- **WHEN** an owner submits `POST /api/hq/knowledge/revise` with the current `base_revision`
- **THEN** the ledger appends a `supersede` record via `ApplyReview` and returns the new revision receipt
- **AND WHEN** a second edit submits the stale `base_revision`
- **THEN** the server rejects it with HTTP `409 Conflict`
- **AND WHEN** a sensitive entry is revised
- **THEN** the appended ledger line stores encrypted ciphertext (`body_enc`) and never plaintext `body`

### Requirement: Owner-only read-only revision history across surfaces
The knowledge engine and HTTP server MUST expose read-only revision history via `GET /api/hq/knowledge/history?id=<id>&reveal=0|1` (and `gtmux knowledge history <id> --json`) returning newest-first revision metadata along the entry's `add`/`supersede` chain while keeping encrypted historical bodies masked unless `reveal=1` is requested.

#### Scenario: History lists prior revisions and masks encrypted records by default
- **WHEN** an owner requests `GET /api/hq/knowledge/history?id=<id>` after revising an entry
- **THEN** the response lists both the current and prior revisions in reverse chronological order with timestamps and revision reasons
- **AND WHEN** the entry is sensitive and `reveal=1` is not set
- **THEN** historical `body` fields remain empty

### Requirement: Calm in-place Markdown editing and history across Web, macOS, and Mobile
Web (`#kb-workspace`), macOS (`HQKnowledgeView`), and Mobile (`KnowledgeEntryReader` / `KnowledgeSheet`) MUST offer an opt-in in-place Markdown editor with Write/Preview switching, CAS `base_revision` submission, conflict preservation of unsaved drafts, sensitive-entry reveal gating before edit, and a read-only Revision History section inside Entry Info.

#### Scenario: User edits an entry in place and views revision history
- **WHEN** an owner opens an unmasked entry and chooses `Edit`
- **THEN** the surface displays Title, Body (with Write/Preview), and reason fields and submits `base_revision` on Save
- **AND WHEN** a sensitive entry is still masked
- **THEN** `Edit` is unavailable until the user explicitly reveals the entry
- **AND WHEN** the user opens Revision History in Entry Info
- **THEN** prior revisions appear read-only without mutating the ledger
