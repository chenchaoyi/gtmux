# Proposal: Session Insights Phase 2 — Opt-in Redacted Coaching Review & Cursor/Gemini Adapters

## Why

Phase 1 delivered zero-token, incremental multi-agent analytics across 6 agents (`claude`, `codex`, `agy`, `kimi`, `opencode`, `dsh`) on CLI, Web, macOS, iPad, and Phone. Two high-value capabilities approved in the design remain:

1. **Multi-agent completeness (Cursor & Gemini CLI)**: Many users run Cursor Agent (`~/.cursor/projects/*/agent-transcripts/`) and Gemini CLI (`~/.gemini/tmp/*/chats/`) alongside Claude Code and Codex. Adding pure-Go, `CGO_ENABLED=0` adapters closes the coverage gap to 8 agents without introducing SQLite/cgo dependencies.
2. **Opt-in redacted periodic deep review + KB/HQ loop**: Quantitative charts tell users *what* happened, while an opt-in coaching review synthesizes *why* — comparing high-friction sessions against high-efficiency sessions after strictly masking secrets and PII, and letting users turn recommendations into KB rules with one click (`POST /api/insights/kb`) or continue the discussion with HQ.

## What Changes

- Add pure-Go (`CGO_ENABLED=0`) incremental transcript adapters for **Cursor** (`cursor`) and **Gemini CLI** (`gemini`) in `internal/insights`.
- Add `internal/insights/redact.go` to mask API keys, bearer/JWT tokens, PEM private keys, labeled secrets, emails, Chinese mobile numbers, and Luhn-valid payment card numbers while preserving git SHAs, UUIDs, and file paths.
- Add `internal/insights/review.go` for opt-in redacted deep review generation (`ReviewReport` with 3 columns: `strengths`, `improvements`, `recommendations`), atomic persistence in `state.StorePath("insights", "review.json")`, and optional `latest_review` embedding in `GET /api/insights`.
- Add CLI subcommand `gtmux insights review [--days N] [--agent A] [--project P] [--cached] [--json]` and owner-only HTTP endpoints `GET/POST /api/insights/review` and `POST /api/insights/kb` (returning HTTP 403 for guest tokens).
- Add the interactive Coaching Review card (Generate Review, 3-column Strengths / Improvements / Recommendations, one-click Save to KB, Discuss with HQ handoff) to Web, macOS, iPad, and Phone.

## Surfaces

- **Terminal / CLI**: `gtmux insights review [--days N] [--agent A] [--project P] [--cached] [--json]` prints a structured EN/ZH coaching review or JSON; `gtmux insights` includes Cursor and Gemini CLI sessions.
- **macOS Menubar / HQ Window**: `HQInsightsView` gains an opt-in Coaching Review section with Generate Review trigger, redaction indicator, 3-column summary, Save to KB button, and Discuss with HQ handoff.
- **Phone**: `InsightsSheet` adds a compact, single-column Coaching Review card with Generate Review, Save to KB, and Discuss with HQ actions without horizontal overflow.
- **iPad**: `InsightsSheet` renders the Coaching Review in an adaptive multi-column layout alongside the existing 2-column insights grid, plus Save to KB and Discuss with HQ actions.
- **Web**: `hq-insights.js` renders the Coaching Review card inside the HQ Hub Insights tab with Generate Review, redacted-hit transparency, Save to KB (`POST /api/insights/kb`), and Discuss with HQ handoff.

## Capabilities

### Modified Capabilities
- `session-insights`: Extend transcript indexing to Cursor and Gemini CLI, and add opt-in redacted deep review, one-click KB capture, and cross-surface Coaching Review UI.
