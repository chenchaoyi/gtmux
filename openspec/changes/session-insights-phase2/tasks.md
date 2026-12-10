# Tasks: Session Insights Phase 2

1. [ ] Create and seal test design (`docs/test/designs/session-insights-phase2.json`) and validate OpenSpec `--strict`.
2. [ ] Implement pure-Go Cursor (`cursor`) and Gemini CLI (`gemini`) transcript adapters in `internal/insights/extract_more.go` and wire them into `Sync`.
3. [ ] Implement `internal/insights/redact.go` (secret/PII redaction + redacted sample pack builder) and `internal/insights/review.go` (opt-in 3-column review synthesis, persistence, `saved_to_kb` tracking).
4. [ ] Expose `gtmux insights review` CLI subcommand, owner-only `GET/POST /api/insights/review` and `POST /api/insights/kb` endpoints, and attach `latest_review` to `GET /api/insights`.
5. [ ] Update docs (`api/contract.md`, `docs/cli.md`, `docs/cli.zh.md`, `internal/app/helpdata.go`).
6. [ ] Add Coaching Review UI (Generate Review, 3-column output, Save to KB, Discuss with HQ) across Web (`hq-insights.js`), macOS (`HQInsightsView.swift`), and Mobile/iPad (`InsightsSheet.tsx`).
7. [ ] Refresh test design implementation mappings, archive OpenSpec, visually verify Web Coaching Card, and run `make check` + `./scripts/check-design.sh` + `--pr-history`.
