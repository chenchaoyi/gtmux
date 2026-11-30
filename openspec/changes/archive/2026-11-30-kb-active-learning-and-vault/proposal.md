# Change: kb-active-learning-and-vault

## Why

HQ's knowledge base was built to make HQ sharper over time: remember hard-won pitfalls, keep HQ's own helper scripts (`knowledge/tools/`) discoverable, surface rules right before work starts, and safely hold sensitive operator facts (accounts, host IPs, SSH key paths). In practice, four gaps weaken that loop:

1. **Sensitive entries are plaintext on disk**: `--sensitive` blocks distribution past `hq`, but `.ledger.jsonl` and rendered topic `.md` files (`0644`) still store sensitive bodies in plaintext.
2. **Pre-dispatch context misses structured rules and tools**: `gtmux spawn` still echoes legacy `MatchKnowledge` lines instead of scoped `Consult` cards, cannot optionally attach compact KB cards to a worker dispatch, and `Consult` does not elevate HQ's self-built `knowledge/tools/` scripts.
3. **Evolution signals drown in backlog noise**: `lint` does not flag high-recurrence unpromoted entries (`escalation-due`), emits `monolingual` noise on personal `accounts`/`sensitive` entries, and prints hundreds of `orphan`/`monolingual`/`assumed-kind` lines ahead of real issues.
4. **Miner noise and spool growth**: `internal/mine/errors.go` still queues generic shell/Python exceptions (`AttributeError`, `JSONDecodeError`, `ls: ...: No such file or directory`), and settled candidates remain in `.pending-distill.jsonl` without an explicit compaction verb.

## What Changes

- **Cross-OS sensitive entry encryption (`K1`)**:
  - Add cgo-free `filippo.io/age` X25519 field-level encryption (`body_enc`) for sensitive entries in `.ledger.jsonl`, keeping non-sensitive entries plaintext and zero-overhead.
  - Redact sensitive bodies in rendered topic `.md` files and tighten rendered topic/promotion file modes to `0600`.
  - Keep OS key custody strictly inside build-tagged platform adapters (`secretvault_darwin.go` macOS Keychain with `0600` file fallback, `secretvault_linux.go` `secret-tool` Secret Service with `0600` file fallback, `secretvault_other.go` `0600` file fallback, plus `GTMUX_KB_KEY` override).
  - Add `gtmux knowledge vault <status|init|export-key|import-key|encrypt>`, `gtmux knowledge show <id> --reveal`, and a `doctor` vault health row in `hqChecks`.
- **Active learning & self-built tools**:
  - Surface `knowledge/tools/<script>` references directly in `ConsultItem.Tools` and `memoryCard`, boosting tool-linked `howto` entries for diagnostic/dispatch queries.
  - Upgrade `gtmux spawn` preflight to `Consult` (falling back to `MatchKnowledge`), and add opt-in `gtmux spawn --inject-kb` to attach bounded non-sensitive KB cards (<=300 tokens, max 3 cards) and record a best-effort `usage` receipt.
- **Lint evolution loop & miner denoising**:
  - Add `escalation-due` (`review`) in `lint` for recurring entries (`hits >= 3` unpromoted or `hits >= 6`), exempt `accounts`/sensitive entries from `monolingual`, and aggregate backlog findings (`orphan`, `monolingual`, `assumed-kind`) by default in CLI text output with `--detail` to expand.
  - Tighten `internal/mine/errors.go` `errorDeny` against transient dev/shell errors and add `gtmux knowledge compact` to prune already-settled candidate lines from `.pending-distill.jsonl`.
- **Bilingual docs & HQ presentation**:
  - Update `README.md`/`.zh.md`, `docs/knowledge.md`/`.zh.md`, `docs/guides/hq-supervisor.md`/`.zh.md`, `docs/guides/knowledge-review.md`/`.zh.md`, `docs/cli.md`/`.zh.md`, `docs/design/knowledge-layers.md`/`.zh.md`, and `internal/app/helpdata.go` so HQ's self-evolving knowledge base, self-built tools, and encrypted personal vault are clearly documented and highlighted.

## Surfaces

- **terminal**: `gtmux knowledge vault <status|init|export-key|import-key|encrypt>`, `gtmux knowledge show --reveal`, `gtmux knowledge lint [--detail]`, `gtmux knowledge compact`, `gtmux spawn --inject-kb`, `gtmux doctor` vault health row.
- **menubar**: macOS HQ workspace fetches sensitive entry detail with `--reveal` on explicit owner click; non-sensitive detail reads and index scans never touch Keychain.
- **phone**: Owner-authenticated `GET /api/hq/knowledge/entry` decrypts encrypted sensitive entries on demand (falling back cleanly to a locked notice if the host vault key is unavailable); `GET /api/hq/knowledge` index remains body-free and never touches the vault key.
- **iPad**: Same owner-authenticated detail endpoint and lock indicator as phone in split view.
- **Web**: Same owner-authenticated detail endpoint and lock indicator as phone/iPad; synced documentation (`README`, `docs/knowledge`, `docs/guides/hq-supervisor`, `docs/cli`) stays current for `ccy.dev`.

## Impact

- Affected packages: `internal/knowledge`, `internal/mine`, `internal/app`, `macapp/Sources/GtmuxBar`.
- No new external dependencies (`filippo.io/age` is already in `go.mod`); `CGO_ENABLED=0` is preserved.
- Non-sensitive ledger entries and existing golden outputs remain backward-compatible.
