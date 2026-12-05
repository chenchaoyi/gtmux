# Tasks: Property-Based Testing (PBT) Foundation & Wave 1

- [x] Create bilingual PBT methodology, Wave 1 design catalog, and Wave 2 backlog (`docs/test/PBT.md`, `docs/test/PBT.zh.md`) and link from `TEST-PLAN.md`/`.zh.md` and `DESIGN-WORKFLOW.md`/`.zh.md`
- [x] Seal `docs/test/designs/pbt-wave1.json` (`PBT-001`–`PBT-010`) and commit the sealed design before writing test code
- [x] Add `pgregory.net/rapid` to `go.mod` and `fast-check` to `mobileapp/package.json` (`devDependencies`), plus `make test-pbt` and `make test-pbt-deep` in `Makefile`
- [x] Implement Go Wave 1 PBT suites (`PBT-001`–`PBT-007`: `dispatch`, `prompt`, `events`, `diag`, `resource`, `state` state machine, `knowledge`)
- [x] Implement Mobile Wave 1 PBT suites (`PBT-008`–`PBT-010`: `diag` redaction, `pendingChatEcho`, `ansi` + `activityItems` bounds)
- [x] Map all selectors in `docs/test/implementations.json`, refresh `docs/test/*`, validate OpenSpec strict, archive change, and run full `make check` + `cd mobileapp && npm run check`
