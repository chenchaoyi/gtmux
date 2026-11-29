## 1. Specification & Sealed Test Design

- [ ] 1.1 Validate `agy-quota-limits` OpenSpec artifacts with `openspec validate agy-quota-limits --strict`
- [ ] 1.2 Author and seal `docs/test/designs/agy-quota-limits-20261129.json` (`AGY-LMT-001`, `AGY-LMT-002`) before writing test code

## 2. Core Quota Adapter & Surface Presentation

- [ ] 2.1 Implement `internal/limits/agy.go`, add `KindSessionModel` in `internal/limits/limits.go`, and update `internal/radar/usagesources.go`
- [ ] 2.2 Support `session-model` window titles, pace spans, and comparisons across `macapp/`, `mobileapp/`, and `shared/UsageWidgets/`
- [ ] 2.3 Update bilingual docs (`docs/cli*.md`, `docs/guides/agent-integrations*.md`), mobile `1.0.211` version/release notes, and test mappings

## 3. Verification & Archive

- [ ] 3.1 Pass Go race tests, Swift tests, Mobile `npm run check`, `./scripts/check-design.sh`, and `make test-design`
- [ ] 3.2 Archive `agy-quota-limits` into `openspec/specs/` and verify PR test-design commit history
