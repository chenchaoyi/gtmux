## ADDED Requirements

### Requirement: Locked vault entries cannot be overwritten and secret HTTP reads are non-cacheable
When a sensitive encrypted entry cannot be decrypted on the host, `GET /api/hq/knowledge/entry?reveal=1` MUST set `vault_locked: true` with an empty `body` rather than returning editable placeholder text, clients MUST disable in-place editing while `vault_locked` is true, `ApplyReview` MUST refuse revising an encrypted entry when the vault identity is unavailable, and both `/api/hq/knowledge/entry` and `/api/hq/knowledge/history` MUST send `Cache-Control: no-store`.

#### Scenario: Locked vault prevents editing and encrypted carry is refused
- **WHEN** an owner requests an encrypted entry with `reveal=1` while the vault private key is unavailable
- **THEN** the response sets `vault_locked: true` with `body: ""` and `Cache-Control: no-store`
- **AND** Web and Mobile display a locked-vault notice and disable `Edit`
- **AND WHEN** a caller attempts to `carry` an encrypted entry into `LOCAL.md` or promote a `hypothesis` entry
- **THEN** the engine refuses with a clear error without writing an empty or unverified rule

### Requirement: Folded revision history, lineage privacy, and coherent caches
`KnowledgeHistory` MUST compute each revision's `revision` token from the folded entry state so the current row matches `entry.revision`, MUST mask historical bodies for any entry ever marked sensitive along its lineage (even after retirement), and `loadIndexCache` MUST guard against read-write races and invalidate on every ledger or candidate mutation.

#### Scenario: History revision matches entry.revision and retired sensitive history stays masked
- **WHEN** an entry is revised and queried via `KnowledgeHistory(id, false)`
- **THEN** the `current: true` row's `revision` equals `KnowledgeEntry(id).Revision`
- **AND WHEN** a plaintext entry is later marked sensitive and retired
- **THEN** `KnowledgeHistory(id, false)` returns `sensitive: true`, `current: false`, and empty `body`

### Requirement: Bilingual-safe editing and cross-surface governance parity
Web, macOS, and Mobile MUST toggle between the primary and alternate language halves accurately, edit whichever half the user selected without silently clobbering the other half, use the canonical `BuiltinTopics` vocabulary for Quick Capture, and preserve CAS `base_revision` snapshots and sensitive-entry masking across retries and post-action refreshes.

#### Scenario: Editing alternate language half preserves primary half and Web Sync / Mobile CAS work cleanly
- **WHEN** a user viewing the `alt` language half of a bilingual entry clicks `Edit` and saves
- **THEN** the client preserves the primary `title`/`body` and submits updated `alt_lang`/`alt_title`/`alt_body`
- **AND WHEN** the user clicks `Sync local agents` on Web
- **THEN** `POST /api/hq/knowledge/act` is invoked with `{op: "sync"}` and displays a confirmation notice
