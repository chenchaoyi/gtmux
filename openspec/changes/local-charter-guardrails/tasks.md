# Tasks: local-charter-guardrails

## 1. Test design (seal and commit first)
- [ ] Write and seal `docs/test/designs/local-charter-guardrails-20261130.json` (`LCG-001`, `LCG-002`).

## 2. Implementation & tests
- [ ] Update `carryIntoLocalWithWriter()` in `internal/knowledge/distribute.go` to replace superseded ancestor sections in place and refuse hand-edited/duplicate ancestor conflicts.
- [ ] Add `CarrierBudgetBytes`, `CarrierBudgetStatus()`, and `carrier-budget` lint check in `internal/knowledge/lint.go`.
- [ ] Add `localCharterRow()` budget check in `internal/app/doctor.go` and update bilingual CLI docs (`docs/cli.md`, `docs/cli.zh.md`).
- [ ] Add unit tests in `internal/knowledge/distribute_test.go`, `internal/knowledge/lint_test.go`, and `internal/app/doctor_test.go`.

## 3. Verification & archive
- [ ] Map selectors in `docs/test/implementations.json`, run `python3 scripts/test_design.py --refresh`, `make test-design`, `make check`, and `./scripts/check-design.sh`.
- [ ] Archive OpenSpec change `local-charter-guardrails` (`npx --yes @fission-ai/openspec@2.2.0 archive local-charter-guardrails --yes`).
