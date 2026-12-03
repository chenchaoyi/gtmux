## MODIFIED Requirements

### Requirement: Explicit immutable conversation documents

The system SHALL privately snapshot explicitly published documents and, on an owner/full-scope click, verified local Markdown links in the exact conversation/home without a separate publication step. Code, tool arguments, raw HTML and unlinked paths SHALL NOT grant access. Files SHALL be owned regular files (30 MiB per file, 512 MiB total, 512 files). Explicit `artifact add` copies stay immutable and pinned; automatic link snapshots evict oldest recreatable or superseded automatic copies at capacity without recording revocations, while `artifact remove` revokes resurrection.

#### Scenario: Replace a report at the same source path

- **WHEN** a different revision is explicitly published for the same conversation
- **THEN** its fixed reference identifies the new bytes and the original reference stays immutable
- **AND** a registered absolute-path reference resolves the newest published revision

#### Scenario: Guest attempts to read a document

- **WHEN** a guest or unauthenticated caller requests metadata or content
- **THEN** authorization fails before any document lookup or source access

#### Scenario: Open an existing local conversation link without a publication command

- **WHEN** an authorized paired device selects a supported local file link in the conversation
- **THEN** the server verifies the public Markdown destination and exact conversation/home before reading the source and creates a private snapshot automatically
- **AND** a changed source path opens its latest bytes while an existing fixed file reference stays unchanged

#### Scenario: Automatic link snapshots self-evict before hitting the pool ceiling

- **WHEN** automatic conversation-link snapshots reach the file-count or byte-budget limit while their source files remain readable (or were superseded at the same source path)
- **THEN** older automatic cache copies are evicted without recording revocations so the new preview succeeds, explicit `artifact add` snapshots remain intact, and clicking an evicted live-source link again recreates its snapshot

#### Scenario: A forged source or removed snapshot is requested

- **WHEN** the requested path is absent from the verified public links, exists only in code/tool details, belongs to another identity or identifies a removed version
- **THEN** the source is not newly published and a removed version is not resurrected

#### Scenario: A Markdown report references a local image or another document

- **WHEN** a paired viewer resolves a reference through a verified Markdown parent
- **THEN** the server verifies the destination in the parent snapshot and requires the same session/home and a file within the parent directory tree
- **AND** symlink escapes, undeclared files, foreign parents and removed parents fail before a source snapshot is provided

## ADDED Requirements

### Requirement: Distinct server preview storage exhaustion feedback

When conversation document resolution fails with `artifact.ErrLimit` because non-evictable snapshots exhaust the 512 MiB or 512-file store, `POST /api/artifacts/resolve` SHALL return HTTP `507` with `code: "document_storage_full"` instead of `404 document_unpublished`, and Web, phone, and iPad viewers SHALL display localized server-storage-full guidance (`gtmux doctor --fix` / `gtmux artifact prune`) with Retry.

#### Scenario: Server preview storage is exhausted by pinned snapshots

- **WHEN** `POST /api/artifacts/resolve` fails with `artifact.ErrLimit`
- **THEN** the server returns `507` with `code: "document_storage_full"` while unlinked paths remain `404 document_unpublished`
- **AND** Web and mobile viewers explain that preview storage is full on the server and offer Retry
