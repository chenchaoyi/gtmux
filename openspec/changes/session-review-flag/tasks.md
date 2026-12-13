## Tasks

- [x] Finalize open design decisions with user (1A dual-track auto+manual, 2A auto_clear vs manual persistence, 3A dynamic Needs review section between Waiting and Working, 4 strict human-side / owner-only boundary)
- [x] Author `design.md` and delta specs under `specs/` and validate with `openspec validate session-review-flag --strict`
- [x] Seal test design in `docs/test/designs/session-review-flag.json` before test code
- [ ] Implement host-persisted review flag state (`internal/state`, `internal/radar`), hook/sampler/focus/send lifecycle wiring, CLI flags (`gtmux agents`), and owner-only HTTP/SSE API (`internal/server`, `internal/diag`)
- [ ] Implement Needs review section, auto/manual indicators, toggles, Clear all, and auto-clear across macOS menu bar, Web, iPhone, iPad, and Android
- [ ] Add cross-surface tests, map selectors in `docs/test/implementations.json`, refresh test design records, and verify all quality gates
