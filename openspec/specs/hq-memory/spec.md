# HQ records restore and migration

## Purpose
Provide distinct, verifiable backup restore and reviewed selective migration of durable
HQ content, preserving local data and source evidence without carrying stale machine state.

## Requirements

### Requirement: HQ records expose restore and selective migration
The menu bar SHALL expose full backup restore and migration from another Mac separately.
Migration SHALL preview and stage only selected long-term knowledge and personal requirements,
with tools as non-executable attachments. Board, session/control state and credentials SHALL
NOT migrate. Selection SHALL start empty, and sensitive families require a separate choice.

#### Scenario: Moving to a new Mac
- **WHEN** an owner stages selected knowledge from an HQ archive
- **THEN** the current HQ is unchanged, old board and control state are excluded, and
  knowledge is available for review before becoming active

### Requirement: Archive writes and migration applications preserve current data
Archives SHALL be fully validated with bounded decompression before live writes. Unsafe paths,
links, special files, duplicate names and bad encryption/checksums SHALL fail without changing
the destination. Selective migration SHALL refuse unsupported ledger records. Restores SHALL retain the displaced home.
Knowledge applications SHALL retain source lineage, skip identical history, refuse conflicting
IDs, atomically publish the complete ledger and keep a private backup. Old audience/promotion
decisions SHALL be reset. Personal requirements SHALL be reviewed and applied separately with
an explicit replacement choice and retained backup. Live apply/restore SHALL refuse a running HQ.

#### Scenario: A damaged archive fails late
- **WHEN** a valid HQ entry is followed by an unsafe or damaged entry
- **THEN** validation fails before the old HQ directory is moved

#### Scenario: Knowledge applies twice
- **WHEN** the same selected source history is applied again
- **THEN** identical history is skipped and no duplicate entry or promotion is created

### Requirement: Migration applications have explicit decisions and receipts
Knowledge and personal requirements SHALL apply separately. Knowledge SHALL require selected
IDs and explicit review; LOCAL.md replacement SHALL require a fresh destination digest.
Preview SHALL be read-only, staging SHALL be resumable and private, and application receipts
SHALL distinguish pre-commit failure from committed view/sync failure. Startup, restore and
application SHALL share a lock outside the replaceable home. Plain/encrypted exports SHALL
use private unique temporary files.

#### Scenario: The destination changes after personal requirements review
- **WHEN** LOCAL.md no longer matches the reviewed digest
- **THEN** replacement fails and retains the current text

#### Scenario: An import overlaps HQ startup
- **WHEN** another startup, restore or application holds the publication lock
- **THEN** the operation reports contention and does not write live records

#### Scenario: The current ledger is damaged during backup recovery
- **WHEN** an owner previews a valid full backup while the destination ledger is unreadable
- **THEN** restore preview validates the source without depending on the damaged destination

### Requirement: Import sheets follow the current task
Archive selection and preview SHALL use compact layouts. Detailed migration review SHALL
use a larger bounded workspace. The current step and primary action SHALL be clear;
actions SHALL be grouped in a footer. Password input SHALL appear only after selection
of an encrypted archive, identified from its header rather than file extension. UI header
inspection SHALL be bounded and SHALL NOT replace backend archive validation.

#### Scenario: Selecting an unencrypted backup
- **WHEN** an owner selects a plain archive, even with an age filename suffix
- **THEN** no password field appears and preview still validates the entire archive

#### Scenario: Reviewing knowledge
- **WHEN** selected content is ready for review
- **THEN** the sheet provides a bounded list/detail workspace with review gates and apply actions visible

### Requirement: Bounded validated automatic recovery
Automatic backup SHALL default to three changed-content core points, a configurable total byte budget and a minimum interval. It SHALL support disabling without deletion and content deduplication across dates. Instructions, knowledge, workspace and ordinary notes SHALL be protected; process report payloads/attachments SHALL have a documented scope with explicit inclusion overrides. Unknown unique notes SHALL fail the backup rather than be silently truncated. Automatic snapshots SHALL pin each selected regular file's open inode at read time so atomic-rename workspace updates do not fail export, and SHALL retry boundedly on transient source changes while still failing closed on symlink swaps or in-place mutations.

#### Scenario: New automatic point succeeds
- **WHEN** a complete core package passes the same size, structure, workspace and integrity checks as import
- **THEN** the archive and receipt are durably published and rechecked before unchanged verified managed points are eligible for retention
- **AND** legacy archives remain protected outside this version's managed store

#### Scenario: Size, corruption or publication fails
- **WHEN** the source, package, budget, checksum, metadata or publication cannot be validated
- **THEN** existing recovery points remain and the failure is reported
- **AND** unverified files cannot be adopted as valid replacements or silently pruned

#### Scenario: Content is unchanged on another day
- **WHEN** only dates or file modification times change
- **THEN** no duplicate recovery package is stored and old history is not evicted

### Requirement: Full exports and imports share one capacity contract
Plain, encrypted and HTTP full exports SHALL retain the explicit full scope or fail before destination publication/HTTP payload. They SHALL satisfy the current import limits without increasing the owner endpoint's memory budget. Restores SHALL retain the displaced home, including data excluded from a core point.

#### Scenario: A full export exceeds import capacity
- **WHEN** compressed/decompressed bytes, per-file bytes or entry count exceed the supported import limit
- **THEN** the export fails without replacing an existing destination or emitting a misleading downloadable package

### Requirement: Storage and delivery retention are explicit
Storage reporting SHALL distinguish runtime data, automatic backups, release recovery, verification archives and unclassified sources. Legacy counts SHALL NOT be presented as validated automatic recovery points. Cross-task delivery archives SHALL register purpose, source/channel, byte budget, retention/review dates and reviewer; a review date SHALL NOT authorize deletion.

#### Scenario: Existing legacy material on first startup
- **WHEN** a machine already has older full archives or retained delivery material
- **THEN** new defaults neither move nor retire them, and the read model names their separate sources and review boundary

### Requirement: Many small records remain recoverable within package limits
The shared archive reader and writer SHALL allow up to 10,000 entries and 128 MiB each for compressed input and decompressed tar. `workspace/records.json` SHALL use the 64 MiB workspace limit, including restore growth; other files SHALL be limited to 32 MiB each. Record buffers SHALL match validated declared lengths. Older-reader limitations SHALL be documented.

Core selection SHALL recognize generated relay observation phase variants, preserve ordinary structured conclusions and honor exact include overrides. No original note SHALL be deleted to satisfy the core policy.

#### Scenario: More than five thousand small unique notes
- **WHEN** an owner creates a core point containing 6,750 small unique structured notes within byte limits
- **THEN** the point is fully validated and every unique note round trips through restore
- **AND** generated relay observations are omitted unless explicitly included

#### Scenario: An entry or byte bound is exceeded
- **WHEN** an archive exceeds the shared entry or byte limits
- **THEN** export/import fails before publication and preserves the original destination and recovery points

### Requirement: Legacy observation recognition preserves unknown records
Automatic core selection SHALL recognize a legacy relay-like JSON export only from
a complete nonempty bounded request-array contract with the actual Put source rule,
all mandatory serialized keys and known typed nested structures. Unknown extensions,
duplicate keys, nulls and partial structures SHALL remain protected. Custom relay IDs SHALL retain
the owning relay ID rules. Existing generated-name scope, explicit include precedence
and full-export scope SHALL remain. Unknown, empty, partial and malformed notes SHALL
remain protected; recognition SHALL NOT delete them or raise existing recovery limits.

#### Scenario: Legacy complete observation and unknown note
- **WHEN** automatic recovery encounters both a legacy complete observation export and an ordinary or malformed structured note
- **THEN** it omits only the recognized observation and retains the unknown note
- **AND** an explicit include or full export still preserves the observation
