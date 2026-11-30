## 1. OpenSpec & Test Design
- [ ] Validate OpenSpec change `kb-vault-backup-restore` (`--strict`).
- [ ] Author and seal `docs/test/designs/kb-vault-backup-restore.json` and commit the sealed test design before touching any test files.

## 2. Implementation (`internal/knowledge/`)
- [ ] Implement armored `age` scrypt recovery bundle encode/decode (`vaultbackup.go`), minimum passphrase validation, and non-secret `.vault-meta.json` backup metadata tracking.
- [ ] Implement cross-OS clipboard read/write helpers, hash-checked `--clear-clipboard-if-hash` detached clear helper, optional macOS `Passwords.app` handoff, and `1password`/`pass` stdin-only CLI adapters.
- [ ] Wire `gtmux knowledge vault backup` (interactive TTY menu + `--file`, `--copy`, `--to`, `--passphrase-file`, `--clear-after`, `--no-open`) and `gtmux knowledge vault restore` (`[file]`, `--file`, `--passphrase-file`, `--from-clipboard`).
- [ ] Refine `vault init`, `vault status`, `export-key`, and usage messages to clearly explain local OS keystore custody vs. off-device backup.

## 3. Tests, Docs & Verification
- [ ] Add unit & CLI tests in `internal/knowledge/secretvault_test.go` covering passphrase bundle backup/restore, wrong passphrase failure, silent clipboard copy + hash-checked clear (both match and changed-clipboard preservation), `--from-clipboard` restore + immediate clear, password-manager stdin handoff, and backup metadata in `vault status`.
- [ ] Map new test selectors in `docs/test/implementations.json` and run `python3 scripts/test_design.py --refresh`.
- [ ] Update bilingual docs (`docs/knowledge.md`/`.zh.md`, `docs/cli.md`/`.zh.md`) and `internal/app/helpdata.go`.
- [ ] Archive OpenSpec change `kb-vault-backup-restore`, run `make check`, `./scripts/check-design.sh`, and `python3 scripts/test_design.py --pr-history`.
