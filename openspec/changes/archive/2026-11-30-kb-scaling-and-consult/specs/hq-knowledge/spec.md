# hq-knowledge Delta Specification

## ADDED Requirements

### Requirement: Sensitive and hypothesis entries never leak through machine renders or dispatch echo
The knowledge engine SHALL exclude `Sensitive` entries from `machine.md` renders (`renderMachine`) and SHALL refuse marking any entry with a non-HQ audience (`machine`, `repo`, or `everyone`) as `Sensitive` until it has been withdrawn, whether pending or already landed. Dispatch-time matching (`MatchKnowledge`) SHALL exclude both `Sensitive` and `StatusHypothesis` entries.

#### Scenario: Already-landed machine entry cannot be marked sensitive without withdraw
- **WHEN** an entry landed with audience `machine` is passed to `gtmux knowledge sensitive <id> --confirmed "…"`
- **THEN** the command refuses and instructs the caller to run `gtmux knowledge withdraw <id> --why …` first
- **AND** `renderMachine` omits any `Sensitive` entry even if present in historical state

#### Scenario: Dispatch echo skips sensitive and hypothesis entries
- **WHEN** `MatchKnowledge` matches a dispatch goal against a base containing `Sensitive` and `StatusHypothesis` entries
- **THEN** neither `Sensitive` nor `StatusHypothesis` entries appear in the echo output

### Requirement: CLI authoring supports structured memory scope and compact legacy consult cards
`gtmux knowledge add` and `gtmux knowledge supersede` SHALL accept `--scope`, `--project`, `--summary`, and `--actions` flags to author a validated `MemoryRule`. `Consult` SHALL render legacy entries (`Memory == nil`) as bounded summary cards pointing to `gtmux knowledge show <id>` when abbreviated, while keeping structured `MemoryRule` cards and `Exceptions` untruncated.

#### Scenario: CLI-authored scoped entry is directly consultable
- **WHEN** HQ runs `gtmux knowledge add --topic workflows --title "…" --scope project --project /repo/a --summary "…" --actions release`
- **THEN** `gtmux knowledge consult --project /repo/a --action release` returns the entry for `/repo/a` and excludes it for `/repo/b`

#### Scenario: Long legacy entry fits within default consult budget
- **WHEN** a legacy `machine`-audience entry with a 3,000-character body matches a `Consult` query with default budget 1,200
- **THEN** `Consult` returns a bounded summary card naming `gtmux knowledge show <id>` within budget instead of dropping it for budget overflow

### Requirement: Knowledge index preserves custom topic descriptions and accepts HQ-subtree writes
`KnowledgeIndex` SHALL populate each custom topic's `Desc` from `t.Title`. HQ write mutations SHALL be accepted from `state.HQHome()` and any subdirectory beneath it. `gtmux knowledge list` SHALL support `--summary` to omit full entry bodies and source lists in JSON output.

#### Scenario: Custom topic description is preserved in KnowledgeIndex
- **WHEN** a custom topic is declared with `gtmux knowledge topic release --desc "Release checklists"`
- **THEN** `KnowledgeIndex` populates `Topics[].Desc` with `"Release checklists"`

#### Scenario: HQ mutation succeeds from an HQ subdirectory
- **WHEN** HQ executes a knowledge mutation with working directory `<HQHome>/notes`
- **THEN** the HQ role gate accepts the write just as it does from `<HQHome>`

### Requirement: Knowledge HTTP API and clients support conditional polling and virtualized lists
`GET /api/hq/knowledge` SHALL return `Cache-Control: no-store`, support `ETag` / `If-None-Match` (`304 Not Modified`), support gzip encoding when requested, and support optional `q`, `topic`, and `kind` query filters. Mobile clients SHALL send `If-None-Match` and virtualize long knowledge entry lists; macOS menu-bar polling SHALL use `knowledge list --summary --json` and load entry bodies on demand.

#### Scenario: Conditional knowledge poll returns 304 Not Modified when unchanged
- **WHEN** a client requests `GET /api/hq/knowledge` with `If-None-Match` matching the current `ETag`
- **THEN** the server responds `304 Not Modified` with `Cache-Control: no-store` and no response body

#### Scenario: Filtered knowledge query narrows returned entries
- **WHEN** a client requests `GET /api/hq/knowledge?topic=pitfalls&q=alias`
- **THEN** the server returns only matching entries within `pitfalls` while keeping the standard `KnowledgeIndexPayload` shape
