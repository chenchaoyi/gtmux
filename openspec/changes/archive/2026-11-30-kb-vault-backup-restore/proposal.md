# Change: Smooth Sensitive KB Vault Backup & Restore UX

## Why

The sensitive KB vault automatically stores its `age` X25519 key in the OS keystore (macOS Keychain, Linux Secret Service, or a `0600` key file), so day-to-day decryption requires zero operator interaction. However, the current recovery workflow only offers `gtmux knowledge vault export-key`, which dumps a raw `AGE-SECRET-KEY-1...` line to stdout and tells the operator to "store it in a password manager". That creates three friction points:
1. Operators are left wondering whether their key is already stored in Keychain and why they need to copy a raw string.
2. Printing the plaintext key to a terminal risks leaking it into scrollback/logs and leaves the operator guessing which fields to fill in Apple Passwords / 1Password / Bitwarden.
3. Cross-machine restore requires manually creating a temporary plaintext file or piping raw key material instead of restoring from a passphrase-encrypted bundle or clipboard.

## What Changes

- Add `gtmux knowledge vault backup` supporting:
  - Passphrase-encrypted recovery bundles (`--file <path>`, standard armored `age` scrypt format, readable by both `gtmux knowledge vault restore` and standalone `age -d`; interactive double-entry with hidden echo, or `--passphrase-file <path|->` for scripts/tests, never argv).
  - Silent clipboard handoff (`--copy`): copies the key directly to the OS clipboard (`pbcopy` / `wl-copy` / `xclip` / `xsel`) without printing plaintext to the terminal, schedules a safe hash-checked auto-clear after `--clear-after` seconds (default `60`, `0` disables) using a detached internal helper that carries only the SHA-256 hash (never the secret), and optionally opens macOS `Passwords.app` with concrete field guidance (`--no-open` opts out).
  - Direct password-manager CLI integration (`--to 1password` via `op item create` stdin template; `--to pass` via `pass insert -m` stdin) without ever placing secrets in command-line arguments.
  - Interactive menu when invoked with no mode flags on a TTY (explaining that the key is already stored in the local OS keystore for daily use, and offering the detected off-device backup options).
  - Backup metadata ledger (`.vault-meta.json`, `0600`, no secrets) recording the last backup timestamp, method, and key fingerprint so `gtmux knowledge vault status` can distinguish "ready locally" from "off-device backup recorded".
- Add `gtmux knowledge vault restore [file]` supporting:
  - Restoring from a passphrase-encrypted `.age` recovery bundle (interactive hidden passphrase prompt or `--passphrase-file <path|->`), a raw `AGE-SECRET-KEY-1...` file/stdin, or `--from-clipboard` (immediately clearing the clipboard if it held the key).
  - Importing the recovered identity into the local OS keystore (`macos-keychain` / `linux-secret-service` / `keyfile`) and reporting how many encrypted sensitive entries are now readable.
- Refine `vault init`, `vault status`, and `export-key` messages so operators clearly see that the key is already saved in their local OS keystore for daily use and that `vault backup` is only for off-device / machine-migration recovery.
- Update bilingual docs (`docs/knowledge.md`/`.zh.md`, `docs/cli.md`/`.zh.md`) and `internal/app/helpdata.go`.

## Surfaces

- **terminal**: Primary surface — new `gtmux knowledge vault backup` and `gtmux knowledge vault restore` subcommands, refined `vault init`/`status`/`export-key` guidance, and hidden `--clear-clipboard-if-hash` internal worker flag.
- **menubar**: No UI layout changes; continues reading decrypted sensitive entries transparently via `gtmux knowledge show --reveal` and OS keystore.
- **phone**: No protocol or UI changes; owner-authenticated `GET /api/hq/knowledge/{id}` remains unchanged.
- **iPad**: Same as phone — no changes required.
- **Web**: No Web UI changes required; documentation pairs updated for future website doc sync.
