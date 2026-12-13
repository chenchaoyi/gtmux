## Tasks

- [ ] Finalize open design decisions with user (CLI command placement, read/relay vs dispatch authority boundary, deduplication with `machine.md`)
- [ ] Author `design.md` and delta specs under `specs/` and validate with `openspec validate agent-skill-setup --strict`
- [ ] Seal test design in `docs/test/designs/agent-skill-setup.json` before test code
- [ ] Author embedded gtmux `SKILL.md` template and cross-harness installer/sync logic in Go core
- [ ] Wire `gtmux doctor` health check and update bilingual CLI documentation
- [ ] Add unit tests covering install, idempotent upgrade, removal, and permission safety
