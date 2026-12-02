## ADDED Requirements

### Requirement: Web HQ dialog exposes tabbed access to Board, Knowledge, and Events
For owner or full-paired Web callers (`SHARE.all`), the Web HQ dialog SHALL expose read-only tabs alongside Matters for Board (`GET /api/hq/board`), Knowledge (`GET /api/hq/knowledge` and `GET /api/hq/knowledge/entry`), and Events (`GET /api/hq/events`). Each tab SHALL render untrusted content safely via DOM construction, distinguish loading, empty, and failed states, and guard against stale responses or HTTP 401 revocation.

#### Scenario: Owner reads Situation Board and Knowledge Base in the browser
- **WHEN** an owner opens the Web HQ dialog and selects the Board tab
- **THEN** the browser fetches `GET /api/hq/board` and renders the situation board Markdown and update time (or an explicit empty notice when no board exists)
- **WHEN** the owner selects the Knowledge tab, enters a search query, and clicks an entry
- **THEN** the browser queries `GET /api/hq/knowledge?q=<query>`, displays matching entries and any pending `candidate_items`, and opens the selected entry body from `GET /api/hq/knowledge/entry?id=<id>`

#### Scenario: Owner filters HQ Events and handles auth loss safely
- **WHEN** an owner opens the Events tab and toggles a severity or HQ-actions filter
- **THEN** the browser fetches `GET /api/hq/events` with the corresponding query parameters and renders the newest-first event feed
- **WHEN** any HQ tab request returns HTTP 401
- **THEN** the dialog closes cleanly and the page transitions to the expired access gate without rendering partial content
