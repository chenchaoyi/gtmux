# Delta Specification: session-insights (Phase 2)

## MODIFIED Requirements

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

## ADDED Requirements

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
