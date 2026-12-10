## MODIFIED Requirements

### Requirement: Situation Board API provides a structured live-correlated executive summary alongside raw Markdown
`GET /api/hq/board` and `gtmux hq --board --json` SHALL preserve `exists`, `updated_at`, and `text` while adding a deterministic, zero-LLM `structured` executive summary that parses bilingual board sections and correlates listed panes with live fleet state, host resource health, and freshness budgets.

#### Scenario: Bilingual board is parsed and correlated with live fleet status
- **WHEN** `notes/board.md` contains a live-panes table, a `Still waiting on you` / `还等你定的` decision section, a `Handoff log` / `交接记录` section, and a `Standing context` / `常备边界` section, and a client requests `GET /api/hq/board`
- **THEN** the response includes `Cache-Control: no-store`, preserves `exists`, `updated_at`, and `text`, and returns `structured` containing `freshness`, `fleet` KPIs, numbered `decisions` with suggestion detection, live-correlated `panes` sorted by operational priority, `reaped` panes, `untracked_panes` drift items, `handoffs` with stable IDs, and `standing` policy cards

#### Scenario: Unrecognized custom board format degrades gracefully
- **WHEN** `notes/board.md` uses custom prose or non-standard Markdown headings without standard tables
- **THEN** `hq.ParseBoard` returns a valid non-nil `structured` payload with `freshness`, `fleet`, and fallback `extra_sections` without panicking or dropping raw `text`
