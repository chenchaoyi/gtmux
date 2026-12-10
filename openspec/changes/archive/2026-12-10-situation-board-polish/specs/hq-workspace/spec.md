## ADDED Requirements

### Requirement: Situation Board API provides a structured live-correlated executive summary alongside raw Markdown
`GET /api/hq/board` and `gtmux hq --board --json` SHALL preserve `exists`, `updated_at`, and `text` while adding a deterministic, zero-LLM `structured` executive summary that parses bilingual board sections and correlates listed panes with live fleet state, host resource health, and freshness budgets.

#### Scenario: Bilingual board is parsed and correlated with live fleet status
- **WHEN** `notes/board.md` contains a live-panes table, a `Still waiting on you` / `还等你定的` decision section, a `Handoff log` / `交接记录` section, and a `Standing context` / `常备边界` section, and a client requests `GET /api/hq/board`
- **THEN** the response includes `Cache-Control: no-store`, preserves `exists`, `updated_at`, and `text`, and returns `structured` containing `freshness`, `fleet` KPIs, numbered `decisions` with suggestion detection, live-correlated `panes` sorted by operational priority, `reaped` panes, `untracked_panes` drift items, `handoffs` with stable IDs, and `standing` policy cards

#### Scenario: Unrecognized custom board format degrades gracefully
- **WHEN** `notes/board.md` uses custom prose or non-standard Markdown headings without standard tables
- **THEN** `hq.ParseBoard` returns a valid non-nil `structured` payload with `freshness`, `fleet`, and fallback `sections` without panicking or dropping raw `text`

### Requirement: Web HQ Hub Situation Board renders an executive briefing conforming to UI Craft rules
The Web HQ Hub Board tab SHALL present a structured executive briefing (KPI strip, lifted pending decisions with HQ composer prefill, live-correlated pane cards with jump-to-pane, chronological handoff timeline, collapsible standing context, search/filter bar, and Raw Markdown toggle) within a bounded reading measure (`<= 960px`) with opaque sticky controls, `>= 14px` SVG stroke chevrons, and explicit hover/focus affordances.

#### Scenario: User scans global status and jumps directly to a pane or replies to a decision on Web
- **WHEN** the user opens the Situation Board tab in Web HQ Hub
- **THEN** pending decisions appear at the top with inline recommendation/reply buttons that prefill the HQ composer, fleet panes render as live-correlated status cards with clickable `%N` focus actions, shell/reaped panes collapse by default, and switching to `Raw` displays the full rendered Markdown with `_italic_` and file-link support
