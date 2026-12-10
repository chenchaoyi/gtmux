# Design: Session Insights Phase 2

## 1. Pure-Go Adapters (Cursor & Gemini CLI)

- **Constraint**: `cmd/gtmux` must build with `CGO_ENABLED=0`. Neither adapter uses SQLite or cgo.
- **Cursor (`cursor`)**:
  - Scans `~/.cursor/projects/*/agent-transcripts/*/*.jsonl` and `~/.cursor/projects/*/agent-transcripts/*.jsonl` (overrideable via `SyncOptions.CursorRoots`).
  - Parses `{role: "user"|"assistant", message: {content: string | [{type, text, name, is_error, content}]}}` incrementally from byte watermarks.
  - Extracts workspace/project label from the project slug directory name and records real prompts, tool calls, tool errors, and consecutive failure loops.
- **Gemini CLI (`gemini`)**:
  - Scans `~/.gemini/tmp/*/chats/session-*.json` and `~/.gemini/tmp/*/chats/session-*.jsonl` (overrideable via `SyncOptions.GeminiRoots`).
  - Reads optional `<project>/.project_root` for the exact workspace path.
  - Extracts user prompts, `toolCalls` (`name`, `status`, `resultDisplay`), and `tokens` (`input`, `output`, `cached`, `thought`, `tool`).

## 2. Redaction Engine (`internal/insights/redact.go`)

- `RedactText(s string) (string, int)` applies deterministic masking in order:
  1. PEM private key blocks -> `[REDACTED_KEY]`
  2. Bearer headers & JWTs -> `[REDACTED_TOKEN]`
  3. Provider API keys (`sk-...`, `ghp_...`, `github_pat_...`, `AKIA...`, `xox...`, `AIza...`) -> `[REDACTED_SECRET]`
  4. Labeled key/value secrets (`password=`, `api_key:`, `secret=`, `token=`, etc.) -> preserves key name, masks value as `[REDACTED_SECRET]`
  5. Emails -> `[REDACTED_EMAIL]`
  6. Mainland China 11-digit mobile numbers -> `[REDACTED_PHONE]`
  7. Luhn-valid 13–19 digit card numbers -> `[REDACTED_CARD]`
- Git commit SHAs (7–40 hex), UUIDs, and file paths are left untouched so diagnostic value is preserved.

## 3. Opt-In Deep Review & KB Loop (`internal/insights/review.go`)

- Triggered **only** by explicit user action (`gtmux insights review` or `POST /api/insights/review`). Never runs automatically in background slow-tick.
- Samples up to 3 high-friction sessions and 3 high-efficiency grounded sessions within the selected timeframe/filters, passes all text fields through `RedactText`, and accumulates `RedactedHits`.
- Supports an optional `Runner` callback on `ReviewOptions` (for custom model enrichment over the already-redacted `RedactedSamplePack`) with a deterministic, zero-network behavioral synthesis engine as the default/fallback so CLI, Web, macOS, Mobile, and tests work fast and reliably everywhere.
- Persists atomically to `state.StorePath("insights", "review.json")`; `GET /api/insights` attaches `latest_review` when present.
- `POST /api/insights/kb` calls `knowledge.KnowledgeCapture(topic, lesson)` and marks the corresponding recommendation `saved_to_kb: true` in `review.json`.

## 4. Owner-Only Security & Cross-Surface UI

- `GET/POST /api/insights/review` and `POST /api/insights/kb` reject guest tokens with HTTP 403 (`scopeGuest`).
- Web, macOS, and Mobile/iPad render the Coaching Review card following `docs/design/UI-CRAFT.md`: symmetric padding, SVG/SF icons >= 14px, responsive 3/2/1-column layout, explicit loading/saved feedback, and Discuss-with-HQ prefill handoff.
