# hq-knowledge Specification Delta

## ADDED Requirements

### Requirement: Sensitive knowledge entries are encrypted at rest across operating systems

The ledger SHALL encrypt `Body` and `Alt.Body` of sensitive entries at rest using cgo-free `age` X25519 (`body_enc`), clearing plaintext bodies before persisting to `.ledger.jsonl` and redacting them in rendered topic `.md` files (`0600`). OS key custody SHALL live in platform adapters (`GTMUX_KB_KEY` override, macOS Keychain or Linux Secret Service when available, with automatic `0600` key-file fallback). Normal index, search, consult, and lint reads SHALL NOT touch the private key.

#### Scenario: Sensitive entry written via CLI is encrypted at rest and redacted on render

- **WHEN** HQ runs `gtmux knowledge add --topic accounts --title "prod-ssh" --body-file - --sensitive --confirmed "yes"`
- **THEN** `.ledger.jsonl` stores `body_enc` with no plaintext secret body, `accounts.md` (`0600`) renders a lock placeholder instead of the body, `gtmux knowledge show` hides the body by default, and `gtmux knowledge show --reveal` decrypts and prints the original body

#### Scenario: Vault lifecycle commands manage key custody and migrate legacy plaintext secrets

- **WHEN** an operator runs `gtmux knowledge vault status`, `export-key`, `import-key`, and `encrypt`
- **THEN** `status` reports the active backend and encrypted/unencrypted sensitive counts, `export-key` and `import-key` transfer the `age` identity across machines without passing secrets in argv, and `encrypt` atomically encrypts existing plaintext sensitive entries in `.ledger.jsonl`

#### Scenario: Doctor reports sensitive vault health

- **WHEN** `gtmux doctor` inspects an HQ home with sensitive entries
- **THEN** the HQ section reports whether the sensitive vault key is ready and whether any sensitive entries remain unencrypted

### Requirement: Self-built tools and scoped knowledge surface proactively at consult and spawn

`ConsultItem` SHALL expose normalized `knowledge/tools/<script>` references and include them in compact cards, prioritizing tool-linked `howto` entries for diagnostic and dispatch queries. `gtmux spawn` preflight SHALL prefer `Consult` over legacy echo, and `gtmux spawn --inject-kb` SHALL attach bounded non-sensitive, non-hypothesis cards (at most 3 cards, 300 tokens) to the worker goal.

#### Scenario: Consult surfaces HQ self-built tool paths on diagnostic queries

- **WHEN** `gtmux knowledge consult` runs for a diagnostic query matching a `howto` entry that references `tools/sys-check.sh`
- **THEN** the returned `ConsultItem` includes `knowledge/tools/sys-check.sh` in `tools` and the rendered card names the script path

#### Scenario: Spawn --inject-kb attaches bounded non-sensitive cards only

- **WHEN** `gtmux spawn --inject-kb` prepares a worker payload in a repo that has scoped project rules alongside sensitive and hypothesis entries
- **THEN** the payload appends at most 3 non-sensitive, non-hypothesis cards within 300 estimated tokens and excludes sensitive, `accounts`, and hypothesis entries

### Requirement: Lint surfaces escalation signals cleanly while miner and compaction curb noise

`Lint` SHALL flag recurring entries as `escalation-due` (`review`) at `hits >= 3` unpromoted or `hits >= 6` promoted, and exempt `accounts` and sensitive entries from `monolingual`. CLI `lint` SHALL summarize `orphan`, `monolingual`, and `assumed-kind` by default unless `--detail` is set. `mine` SHALL filter generic shell/runtime errors, and `knowledge compact` SHALL prune settled spool lines.

#### Scenario: Lint flags escalation-due and exempts accounts from monolingual

- **WHEN** `Lint` inspects a base with a recurring unpromoted pitfall (`hits >= 3`) and a monolingual sensitive `accounts` entry
- **THEN** `Lint` reports `escalation-due` (`review`) for the pitfall and emits no `monolingual` finding for the `accounts` entry

#### Scenario: Miner denylist filters generic shell and Python runtime noise

- **WHEN** transcript mining scans tool output containing `AttributeError`, `JSONDecodeError`, or `ls: foo: No such file or directory`
- **THEN** no recurring-error candidate is emitted for those lines

#### Scenario: Knowledge compact prunes settled candidates while preserving pending ones

- **WHEN** HQ runs `gtmux knowledge compact` after settling some candidates in `.ledger.jsonl`
- **THEN** `.pending-distill.jsonl` retains all unsettled candidates verbatim and removes only candidates already settled in the ledger
