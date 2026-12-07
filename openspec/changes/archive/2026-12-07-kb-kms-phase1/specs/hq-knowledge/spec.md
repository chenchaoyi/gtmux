## ADDED Requirements

### Requirement: Bare unique-slug wikilinks resolve cleanly and expose live backlinks
The knowledge engine SHALL resolve bare `[[slug]]` references when exactly one live entry carries that slug, while preserving exact `[[topic/slug]]` and superseded-chain resolution and flagging duplicate slugs as `ambiguous-link`. Index rows SHALL include `backlink_count` and a non-sensitive plaintext `snippet`; entry details SHALL include live `backlinks`.

#### Scenario: Unique bare-slug wikilink resolves and generates a backlink
- **WHEN** live entry `workflows/cleanup` contains `[[alias-guard]]` and exactly one live entry `pitfalls/alias-guard` has slug `alias-guard`
- **THEN** `lint` does not report `[[alias-guard]]` as `broken-link`
- **AND** `GET /api/hq/knowledge` reports `backlink_count: 1` on `pitfalls/alias-guard`
- **AND** `GET /api/hq/knowledge/entry?id=pitfalls/alias-guard` returns `workflows/cleanup` in `backlinks`

#### Scenario: Ambiguous bare-slug wikilink is not guessed
- **WHEN** two live entries `pitfalls/retry` and `workflows/retry` share slug `retry` and another entry references `[[retry]]`
- **THEN** `lint` reports `ambiguous-link` and does not attach a guessed backlink

#### Scenario: Sensitive entry never leaks plaintext in index snippet
- **WHEN** a sensitive or encrypted entry is returned by `GET /api/hq/knowledge`
- **THEN** its `snippet` field is empty and the private key is not touched

### Requirement: Sensitive knowledge entries support masked-by-default reads via explicit reveal
`GET /api/hq/knowledge/entry` SHALL accept an optional `reveal` parameter (`0` or `1`). Passing `reveal=0` for a sensitive or encrypted entry SHALL skip private-key decryption and return empty `body`/`alt_body` while preserving `sensitive`/`encrypted` markers. Omitting `reveal` or passing `reveal=1` SHALL decrypt on demand. GUI readers SHALL mask sensitive entries until explicitly revealed.

#### Scenario: Masked sensitive read with reveal=0 skips decryption
- **WHEN** an owner requests `GET /api/hq/knowledge/entry?id=accounts/prod-key&reveal=0` for an encrypted entry
- **THEN** the server responds `200` with `sensitive: true`, `encrypted: true`, and empty `body` without reading the vault private key

#### Scenario: Explicit reveal=1 decrypts sensitive entry for the owner
- **WHEN** an owner requests `GET /api/hq/knowledge/entry?id=accounts/prod-key&reveal=1` with a reachable vault key
- **THEN** the server responds `200` with the decrypted `body`

### Requirement: Owner health endpoint exposes carrier sync, rule budgets, lint suggestions, and vault custody
`gtmux serve` SHALL expose an owner-only `GET /api/hq/knowledge/health` endpoint (`403` for guests) returning local agent carrier sync states, `LOCAL.md` and `machine.md` byte sizes against the 24 KiB budget, `lint` finding counts with top `escalation_due` recurring entries, and sensitive vault custody status.

#### Scenario: Owner reads knowledge health summary
- **WHEN** an owner requests `GET /api/hq/knowledge/health`
- **THEN** the response is `200` JSON containing `carriers`, `budgets`, `lint`, and `vault` summaries without leaking any sensitive entry bodies or private keys

#### Scenario: Guest is refused knowledge health
- **WHEN** a guest token requests `GET /api/hq/knowledge/health`
- **THEN** the server responds `403`

### Requirement: Web provides a standalone calm main-workspace Knowledge Base view with remote governance
The Web client SHALL provide a standalone main-workspace Knowledge Base view reachable from top-level navigation and `⌘K` even with no running HQ pane. It SHALL use localized plain labels, a calm 3-pane desktop layout with focus-preserving live search, clickable `[[wikilinks]]`, backlinks, masked Vault reveal, an `ⓘ` info inspector, and wired remote owner actions.

#### Scenario: Standalone Web Knowledge view opens without a running HQ pane and preserves search focus
- **WHEN** an owner opens the standalone Knowledge view with zero running HQ panes and types into the live search box
- **THEN** the view loads from `/api/hq/knowledge`, keeps keyboard focus inside the search input across result updates, and renders localized topic/status labels

#### Scenario: Web owner completes a pending promotion action from the reader
- **WHEN** an owner clicks `Write instructions` (`carry`) or `Archive` (`retire`) on a knowledge entry in Web
- **THEN** the client posts the matching action to `POST /api/hq/knowledge/act` with revision/reason validation and refreshes the entry and index

### Requirement: macOS Knowledge reader supports selectable prose, clickable wikilinks, masked vault reveal, and grouped HQ background checks
The macOS Knowledge workspace SHALL present a calm 3-pane layout (`All`, `Inbox`, `Active Rules`, `Vault`, `Topics`) with search/filter/sort, a `Manage` popover for backup and health, a prominent entry title, selectable `MarkdownBody` prose, clickable `[[wikilinks]]`, standard link/italic rendering, and masked-by-default sensitive entries. `HQWorkspaceConversation` SHALL group consecutive `turn.signal == true` turns into one disclosure row.

#### Scenario: Consecutive HQ background wake turns group into one disclosure row
- **WHEN** HQ conversation history contains 4 consecutive turns with `signal == true`
- **THEN** `HQWorkspaceConversation` renders one grouped disclosure row showing the count `4` instead of 4 identical stacked rows

#### Scenario: Sensitive entry on macOS remains masked until explicit Reveal
- **WHEN** a user selects a sensitive knowledge entry in macOS `HQKnowledgeView`
- **THEN** the reader loads without `--reveal`, shows a locked placeholder with a Reveal button, and only decrypts when the user clicks Reveal

### Requirement: Mobile Knowledge streamlines reading hierarchy, supports Active Rules and Vault views, and refines iPad split
The Mobile Knowledge interface SHALL provide `All`, `Inbox`, `Active Rules`, and `Vault` views, display `tags` and `backlinks`, mask sensitive entries until explicitly revealed (`reveal=0` → `reveal=1`), move `Record details` into an `ⓘ` info sheet, support pull-to-refresh and retry, match primary CTA icons to each action, auto-dismiss completion notices, and split iPad layouts at `>= 680pt` with an `HQCard` entry.

#### Scenario: Mobile reader masks sensitive entry until tapped Reveal and opens Entry Info on demand
- **WHEN** a user opens a sensitive entry on Mobile
- **THEN** the initial fetch passes `reveal=0`, displays a locked prompt until `Reveal` is tapped, and keeps record metadata inside the `ⓘ` Entry Info sheet rather than inline under the prose
