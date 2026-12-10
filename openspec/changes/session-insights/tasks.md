# Tasks — Session Insights (Phase 1)

- [ ] Add `"insights": "hq"` store registration in `internal/state/layout.go`
- [ ] Implement `internal/insights` incremental single-ledger scanner, noise filter, prompt/skill/tool/friction extractors, and aggregator (`CGO_ENABLED=0`)
- [ ] Implement `usage.PruneStaleCounters` and wire into `internal/hq/diskhygiene.go`
- [ ] Wire throttled incremental insights sync into `internal/hq/slowtick.go`
- [ ] Add `gtmux insights` CLI command, 80-column EN/ZH help entries, `AGENTS.md`, `docs/cli.md`, `docs/cli.zh.md`, and `api/contract.md`
- [ ] Add owner-only `GET /api/insights` and `GET /api/insights/sessions` routes in `internal/server` and wire `Deps` in `internal/app/serve.go`
- [ ] Add Go unit tests and `PBT-031` property tests for `internal/insights`, `internal/usage`, `internal/server`, and `internal/app`
- [ ] Implement Web HQ Hub `Insights` tab (`hq-insights.js`, `index.html`, `app.js`, `style.css`) and Node tests
- [ ] Implement macOS `HQResourcePage.insights`, `HQResourceStore` fetch, `HQInsightsView.swift`, and XCTest coverage
- [ ] Implement Mobile/iPad `insights` API client, `HQResourceCards` entry, `InsightsSheet.tsx`, and Jest tests
- [ ] Run multi-surface verification (`make check`, `./scripts/check-design.sh`, `swift test`, Web & Mobile tests, rendered visual checks)
