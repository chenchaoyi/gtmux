## Tasks

- [ ] Finalize open design decisions with user (auto-unread on finish vs manual-only, clear semantics, radar placement, HQ boundary)
- [ ] Author `design.md` and delta specs under `specs/` and validate with `openspec validate session-review-flag --strict`
- [ ] Seal test design in `docs/test/designs/session-review-flag.json` before test code
- [ ] Implement host-persisted review flag state and API/SSE sync in Go core (`internal/radar`, `internal/server`)
- [ ] Implement UI indicators, toggles, and clear behavior across macOS menu bar, Web, iPhone, iPad, and Android
- [ ] Add unit and cross-surface regression tests and verify all gates
