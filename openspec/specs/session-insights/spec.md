# session-insights Specification

## Purpose

Provide local-first, cgo-free, zero-token multi-agent session analytics (`gtmux insights` and `/api/insights`) built from incremental watermarks over native agent transcripts, plus stale orphan cleanup for `usage/` per-session counter files.

## Requirements

### Requirement: Incremental single-ledger transcript indexing without duplicating raw logs
`internal/insights` MUST scan native transcripts across Claude Code, Codex, Antigravity (`agy`), Kimi Code, OpenCode, DeepSeek Harness (`dsh`), Cursor (`cursor`), and Gemini CLI (`gemini`) incrementally from per-file `(size, mtime, byte_offset)` watermarks stored in a single compact ledger under `state.StorePath("insights")`, using pure Go (`CGO_ENABLED=0`), without copying raw transcripts or importing `internal/app` or `internal/hq`.

#### Scenario: Incremental resume matches full scan
- **WHEN** a transcript JSONL is scanned across two or more incremental passes split at arbitrary byte offsets
- **THEN** the resulting session summary, prompt buckets, skill counts, tool error/loop counts, and aggregated report equal those produced by a single full scan
- **AND** re-running with unchanged `(size, mtime)` performs zero re-parsing.

#### Scenario: Machine-injected traffic is excluded from human prompt metrics
- **WHEN** transcripts contain `gtmux send` payloads, HQ wake lines (`» gtmux·...`), tool output payloads, or system harness wrappers
- **THEN** those records are excluded from real user prompt counts, heatmap bins, and prompt-style buckets.

#### Scenario: Cursor and Gemini CLI transcripts are indexed without cgo
- **WHEN** `Sync` scans Cursor `agent-transcripts/*.jsonl` and Gemini CLI `chats/session-*.json` (with `.project_root`) files
- **THEN** sessions, prompts, tool calls, tool errors, tokens, and project attribution are indexed under `cursor` and `gemini`
- **AND** subsequent incremental scans skip unchanged files and resume appended JSONL files from saved byte offsets.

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

### Requirement: Deterministic secret and PII redaction before coaching review
Before synthesizing any coaching review sample, `internal/insights` MUST mask PEM private keys, Bearer/JWT tokens, provider API keys, labeled secrets, emails, mainland China mobile numbers, and Luhn-valid payment cards, while preserving git commit SHAs, UUIDs, and file paths.

#### Scenario: Sensitive strings are masked while technical identifiers survive
- **WHEN** `RedactText` processes text containing an API key, JWT, email, phone number, Luhn card, labeled password, plus a git SHA and UUID
- **THEN** every secret/PII item is replaced with a `[REDACTED_*]` placeholder and counted in `hits`
- **AND** the git SHA and UUID remain intact.

### Requirement: Opt-in periodic deep review and one-click KB capture
gtmux MUST provide an opt-in coaching review triggered only on explicit request via `gtmux insights review` or `POST /api/insights/review`, persisted in `state.StorePath("insights", "review.json")`, with owner-only `POST /api/insights/kb` capture and HTTP 403 for guest tokens.

#### Scenario: Review persists and one-click KB capture records a candidate
- **WHEN** an owner invokes `POST /api/insights/review` and then `POST /api/insights/kb` for a recommendation
- **THEN** `review.json` stores the generated 3-column review, `GET /api/insights` includes `latest_review`, a KB candidate is created, and the recommendation is marked `saved_to_kb: true`
- **AND** a guest token requesting `GET /api/insights/review`, `POST /api/insights/review`, or `POST /api/insights/kb` receives HTTP 403.

### Requirement: Cross-surface Coaching Review UI
Web (`hq-insights.js`), macOS (`HQInsightsView`), iPad, and Phone (`InsightsSheet`) MUST display the opt-in Coaching Review section inside Session Insights with a Generate Review trigger, redaction badge, 3-column Strengths / Improvements / Recommendations layout, one-click Save to KB action, and Discuss with HQ handoff.

#### Scenario: Coaching Review renders empty, generated, and saved states across surfaces
- **WHEN** a user views the Coaching Review section before generating, triggers Generate Review, and clicks Save to KB
- **THEN** the UI transitions cleanly from empty opt-in callout to the 3-column review and marks the saved recommendation without layout overflow or missing localization.

### Requirement: Actionable friction evidence
Mobile Insights SHALL expose tool counts, loop meaning and indexed error excerpts on demand. High-friction sessions SHALL show full identity, supporting signals and available session-local tool evidence. A user MAY copy a follow-up or prepare an HQ draft with a suggested action and verification step. Opening details SHALL NOT send or persist a task.

#### Scenario: Inspect a high score
- **WHEN** a session with tool failures is expanded
- **THEN** the leading failing tools come only from that session and no more than three samples are included
- **AND** older reports still expose counters without inferred attribution

#### Scenario: Prepare a follow-up
- **WHEN** a user selects a follow-up action
- **THEN** the draft includes evidence, a next step and acceptance criteria without raw errors or filesystem paths

### Requirement: Durable history across cleanup and compression
Insights SHALL retain valid summaries on confirmed source deletion, identify unavailable originals, and count each agent and session identity once across reports, lists and review samples. It SHALL stream Codex zstd rollouts in both session trees, reuse unchanged watermarks and read DSH committed frames.

#### Scenario: A rollout moves to compressed storage
- **WHEN** a JSONL disappears and a zstd copy with the same native session ID arrives in a different path
- **THEN** the live copy replaces the missing source in the report and a subsequent unchanged pass reads zero rollout bytes

#### Scenario: Only the summary survives
- **WHEN** the original is missing at upgrade or after a sync
- **THEN** the summary still contributes within its time window, the session shows that its original is missing and review does not open it

### Requirement: Evidence for human and tool metrics
Insights SHALL exclude automatic traffic and built-in controls from human workflow signals, group linked worktrees by repository, count at most one failure per matched call and base review comparisons on observed sample sizes.

#### Scenario: Interleaved outcomes
- **WHEN** different tools run together and results arrive with IDs or in a native ordered batch
- **THEN** only the matching tool receives the outcome, a success breaks its streak, and duplicate or unmatched results cannot create errors

#### Scenario: Automated follow-up
- **WHEN** a relay wake follows an assistant reply
- **THEN** it adds no human prompts, corrections or heatmap activity and review avoids claims about faster resolution

### Requirement: Readable session summaries and optional review
The Insights surfaces SHALL distinguish historical metrics from live alerts using text, spacing and neutral grouping. Review generation SHALL remain opt-in. Visible review metadata SHALL describe the selected scope, sample and masking without implementation identifiers.

#### Scenario: Before review
- **WHEN** an owner opens a populated report without a review
- **THEN** they can scan counts and inspect issues without first generating a review
- **AND** the optional review entry briefly describes local processing

#### Scenario: Generated review
- **WHEN** evidence repeats the displayed metric
- **THEN** it is displayed once per item, retaining any distinct evidence
- **AND** the review keeps its actions, including knowledge capture and discussion with HQ
