# Tasks: kb-active-learning-and-vault

## 1. Test Design
- [x] Author and seal `docs/test/designs/kb-active-learning-and-vault-20261130.json` and commit OpenSpec + sealed design before editing code or tests.

## 2. Cross-OS Sensitive Entry Vault (`K1`)
- [x] Add build-tagged vault key custody adapters (`secretvault.go`, `secretvault_darwin.go`, `secretvault_linux.go`, `secretvault_other.go`) using cgo-free `filippo.io/age`.
- [x] Encrypt `Body` and `Alt.Body` into `BodyEnc` / `Alt.BodyEnc` on sensitive writes (`add`, `supersede`, `alt`, `sensitive`), redact sensitive bodies in rendered `.md` files with `0600` permissions, and add `show --reveal` plus owner-authenticated decrypt in `KnowledgeEntry` and macOS `HQResourceStore`.
- [x] Add `gtmux knowledge vault <status|init|export-key|import-key|encrypt>` and the `doctor` vault health row in `hqChecks`.

## 3. Active Learning, Self-Built Tools, and `spawn --inject-kb`
- [x] Surface `knowledge/tools/<script>` in `ConsultItem.Tools` and `memoryCard`, boosting tool-linked `howto` entries for diagnostic/dispatch queries.
- [x] Upgrade `spawnPreflight` to `ConsultForSpawn` (with `MatchKnowledge` fallback) and implement opt-in `gtmux spawn --inject-kb` with bounded non-sensitive cards and best-effort usage receipt recording.

## 4. Lint Evolution Loop, Miner Denoising, and Spool Compaction
- [x] Add `escalation-due` (`review`), exempt `accounts` and sensitive entries from `monolingual`, and aggregate `orphan`/`monolingual`/`assumed-kind` in default CLI `lint` output with `--detail`.
- [x] Tighten `internal/mine/errors.go` `errorDeny` and add `gtmux knowledge compact` to prune settled records from `.pending-distill.jsonl`.

## 5. Bilingual Docs, HQ Presentation, and Verification
- [x] Update bilingual docs (`README.md`/`.zh.md`, `docs/knowledge.md`/`.zh.md`, `docs/guides/hq-supervisor.md`/`.zh.md`, `docs/guides/knowledge-review.md`/`.zh.md`, `docs/cli.md`/`.zh.md`, `docs/design/knowledge-layers.md`/`.zh.md`) and `internal/app/helpdata.go`.
- [x] Map new tests in `docs/test/implementations.json`, refresh test design, run `make check`, `CGO_ENABLED=0 go build ./cmd/gtmux`, `cd macapp && swift test`, and `./scripts/check-design.sh`.
- [x] Archive OpenSpec change `kb-active-learning-and-vault`.
