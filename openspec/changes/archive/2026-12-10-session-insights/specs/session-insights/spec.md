# session-insights Specification

## Purpose
Provide local-first, cgo-free, zero-token multi-agent session analytics (`gtmux insights` and `/api/insights`) built from incremental watermarks over native agent transcripts, plus stale orphan cleanup for `usage/` per-session counter files.

## ADDED Requirements

### Requirement: Incremental single-ledger transcript indexing without duplicating raw logs
`internal/insights` MUST scan native transcripts across Claude Code, Codex, Antigravity (`agy`), Kimi Code, OpenCode, and DeepSeek Harness (`dsh`) incrementally from per-file `(size, mtime, byte_offset)` watermarks stored in a single compact ledger under `state.StorePath("insights")`, without copying raw transcripts or importing `internal/app` or `internal/hq`.

#### Scenario: Incremental resume matches full scan
- **WHEN** a transcript JSONL is scanned across two or more incremental passes split at arbitrary byte offsets
- **THEN** the resulting session summary, prompt buckets, skill counts, tool error/loop counts, and aggregated report equal those produced by a single full scan
- **AND** re-running with unchanged `(size, mtime)` performs zero re-parsing.

#### Scenario: Machine-injected traffic is excluded from human prompt metrics
- **WHEN** transcripts contain `gtmux send` payloads, HQ wake lines (`» gtmux·...`), tool output payloads, or system harness wrappers
- **THEN** those records are excluded from real user prompt counts, heatmap bins, and prompt-style buckets.

### Requirement: Deterministic multi-agent analytics and friction drill-down
The insights aggregator MUST support filtering by timeframe (`days`, `0` = all), `agent`, and `project`, and return: KPI totals (sessions, real prompts, avg turns, tokens and cache hit rate, correction/rework rate, high-friction count), a 24h × 7d activity heatmap, agent and project breakdowns, prompt-style vs. rework/turns comparison, Skills & slash-command rankings plus dormant installed skills, tool call/failure/consecutive-loop stats, and drillable high-friction sessions.

#### Scenario: Friction loops and dormant skills are surfaced accurately
- **WHEN** a session has 3 or more consecutive errors from the same tool and an installed skill has zero invocations in the selected timeframe
- **THEN** the tool's `loops` counter is incremented, the session is marked high-friction with a clear reason, and the unused skill appears in `dormant_skills`.

### Requirement: CLI, owner-only HTTP API, and background slow-tick sync
gtmux MUST expose `gtmux insights [--days N] [--agent A] [--project P] [--sessions] [--refresh] [--json]` (documented in EN/ZH CLI help and `docs/cli*.md`, fitting 80 columns) and `GET /api/insights` + `GET /api/insights/sessions` gated to owner/paired scopes (returning HTTP 403 for guest share links), with time-budgeted incremental refreshes driven from `gtmux serve` slow-tick.

#### Scenario: Guest share token is denied insights access
- **WHEN** a guest share link requests `GET /api/insights` or `GET /api/insights/sessions`
- **THEN** the server responds with HTTP 403 and exposes no session analytics.

### Requirement: Stale orphan usage counter hygiene
`diskHygieneSweep` MUST prune stale `usage/*.json` counter files older than 60 days whose backing native transcript no longer exists on disk, while preserving all active, recent, or log-backed counters.

#### Scenario: Only stale orphan usage counters are removed
- **WHEN** `PruneStaleCounters` runs over a mix of recent counters, old counters with an existing transcript, and old counters whose transcript is missing
- **THEN** only the old counters with missing transcripts are deleted.

### Requirement: Cross-surface Insights views
Session Insights MUST be accessible inside HQ Workspace on Web (`hq-insights.js` tab in HQ Hub), macOS (`HQResourcePage.insights` + `HQInsightsView`), iPad (2-column adaptive `InsightsSheet`), and Phone (concise vertical summary sheet + `HQResourceCards` entry), obeying `docs/design/UI-CRAFT.md`.

#### Scenario: Surfaces render empty, populated, and filtered states cleanly
- **WHEN** a user opens Session Insights on Web, macOS, iPad, or Phone with populated or empty data
- **THEN** KPIs, filters, Skills/Tools metrics, and friction details render without layout overflow, bare triangle icons, or missing localization.
