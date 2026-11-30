## ADDED Requirements

### Requirement: Vault backup and restore protect recovery keys across machines

`gtmux knowledge vault backup` SHALL support passphrase-encrypted armored `age` scrypt bundles (`--file`, `0600`), silent clipboard handoff (`--copy` with hash-checked auto-clear), and stdin-only password-manager CLI handoff (`--to 1password|pass`), recording non-secret metadata in `.vault-meta.json`. `gtmux knowledge vault restore` SHALL restore encrypted bundles, raw keys, or `--from-clipboard` into the local keystore.

#### Scenario: Passphrase-encrypted recovery bundle backs up and restores across hosts

- **WHEN** an operator runs `gtmux knowledge vault backup --file <bundle.age> --passphrase-file <pw>` on host A and `gtmux knowledge vault restore <bundle.age> --passphrase-file <pw>` on host B with the copied encrypted ledger
- **THEN** `<bundle.age>` is written `0600` in armored `age` format containing no plaintext `AGE-SECRET-KEY-1`, `vault status` on host A records the backup metadata, wrong passphrases fail cleanly on host B, and the right passphrase imports the key into host B's keystore so encrypted entries decrypt

#### Scenario: Silent clipboard backup never prints plaintext and hash-checked clear preserves new clipboard content

- **WHEN** an operator runs `gtmux knowledge vault backup --copy --no-open`
- **THEN** stdout and stderr contain no `AGE-SECRET-KEY-1`, the clipboard receives the recovery key, a hash-checked clear task is scheduled carrying only the SHA-256 hash, clearing wipes the clipboard when unchanged, and clearing leaves the clipboard untouched if the operator copied different text afterward

#### Scenario: Clipboard restore imports key and immediately clears the clipboard

- **WHEN** an operator runs `gtmux knowledge vault restore --from-clipboard` on a host while the clipboard holds an `AGE-SECRET-KEY-1...` recovery key
- **THEN** the key is imported into the local keystore and the clipboard is cleared immediately

#### Scenario: Password-manager handoff sends recovery key via stdin only

- **WHEN** an operator runs `gtmux knowledge vault backup --to 1password` or `--to pass`
- **THEN** the recovery key is passed strictly over stdin to the external CLI and never appears in argv, and `.vault-meta.json` records the backup method and timestamp
