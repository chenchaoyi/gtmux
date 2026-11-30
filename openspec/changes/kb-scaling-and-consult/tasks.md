# Tasks: kb-scaling-and-consult

## 1. Test design (seal and commit before test edits)
- [ ] Write and seal `docs/test/designs/kb-scaling-and-consult-20261130.json` covering privacy guards, CLI scoped authoring, compact legacy consult cards, `KnowledgeIndex` custom topic desc, HQ-subtree cwd gate, `list --summary`, fast `Lint`, HTTP ETag/304/gzip/filter, mobile ETag + `FlatList`, and macOS `--summary` + on-demand detail load.

## 2. Go core (`internal/knowledge/`, `internal/server/`, `internal/app/`)
- [ ] Guard `op.Sensitive` in `renderMachine()`, disallow marking landed non-HQ entries sensitive in `knowledgeSensitive()`, and filter `Sensitive` + `StatusHypothesis` in `MatchKnowledge()`.
- [ ] Fix `KnowledgeIndex()` custom topic `Desc` (`t.Title`) and widen `fromHQHome()` to accept subdirectories of `state.HQHome()`.
- [ ] Add `--scope`, `--project`, `--summary`, `--actions` to `knowledge add`/`supersede`, add compact bounded legacy card rendering + fast `Snapshot` hashing in `consult.go`, and add `knowledge list --summary`.
- [ ] Optimize `ledgerBackupOnce()`, single-fold targeted rendering in `commitKnowledge()`, `O(1)` link resolution + inverted-index near-duplicate pruning + stat-keyed caching in `lint.go`/`knowledgeapi.go`.
- [ ] Add `ETag`/`304`, `Cache-Control: no-store`, gzip, and `?q=&topic=&kind=` filtering to `GET /api/hq/knowledge`, and update CLI help & bilingual docs (`docs/cli.md`, `docs/cli.zh.md`).

## 3. Mobile & macOS clients (`mobileapp/`, `macapp/`)
- [ ] Add `If-None-Match` / `304` ETag caching to `GtmuxClient.hqKnowledge()` and switch `KnowledgeSheet` topic/search `EntryList` to virtualized `FlatList`.
- [ ] Switch `HQResourceStore` to `knowledge list --summary --json`, cache `topics`, and load full entry body on demand via `knowledge show <id> --json` in `HQKnowledgeView`.

## 4. Verification & Archive
- [ ] Map all new/updated test selectors in `docs/test/implementations.json`, run `python3 scripts/test_design.py --refresh`, `make test-design`, and `--pr-history`.
- [ ] Run `make check`, `./scripts/check-design.sh`, `cd mobileapp && npm run check`, and `cd macapp && swift test`.
- [ ] Archive OpenSpec change `kb-scaling-and-consult` (`npx --yes @fission-ai/openspec@2.2.0 archive kb-scaling-and-consult --yes`), open PR, verify CI, and merge.
