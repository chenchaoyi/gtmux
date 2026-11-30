# Design: Sensitive KB Vault Backup & Restore UX

## Architecture & Decisions

### 1. Armored `age` Scrypt Recovery Bundle (`--file`)
- Uses `filippo.io/age` (`age.NewScryptRecipient` / `age.NewScryptIdentity`) and `filippo.io/age/armor` — already in `go.mod`, 100% cgo-free, cross-OS, and standard `age` format.
- Plaintext payload inside the armored ciphertext includes short header comments (`# gtmux HQ knowledge vault recovery key`, `# public key fingerprint: <fp>`, `# created: <rfc3339>`, `# restore: gtmux knowledge vault restore <file>`) followed by the `AGE-SECRET-KEY-1...` line.
- Minimum passphrase length: 8 runes (refuses empty or weak short passphrases cleanly).
- Passphrase input: on TTY, reads twice with echo disabled via `golang.org/x/term.ReadPassword`; non-TTY callers pass `--passphrase-file <path|->` (never argv).
- Output path: if `--file` points to an existing directory, writes `<dir>/gtmux-kb-recovery-<fp>.age`; written atomically with `0600` permissions.

### 2. Silent Clipboard Handoff & Hash-Checked Auto-Clear (`--copy`)
- Clipboard adapter (`internal/knowledge/vaultbackup.go`):
  - macOS: `pbcopy` / `pbpaste`
  - Linux: prefers `wl-copy`/`wl-paste`, then `xclip -selection clipboard`, then `xsel --clipboard`.
  - Package-level function variables (`clipboardReadFn`, `clipboardWriteFn`, `scheduleClipboardClearFn`, `openPasswordsAppFn`, `runExternalStdinFn`) allow deterministic unit testing without touching the host clipboard, launching GUI apps, or spawning external password-manager CLIs.
- Auto-clear: spawns `os.Executable()` detached with `knowledge vault --clear-clipboard-if-hash <hex-sha256> --after <seconds>`. Because only the SHA-256 hash is passed on argv, the recovery key never appears in process listings (`ps`). After sleeping, the helper reads the clipboard and overwrites it with `""` **only** if `sha256(strings.TrimSpace(current)) == expectedHash`.
- macOS Passwords handoff: when `/System/Applications/Passwords.app` exists and `--no-open` is not set (and stdin is a TTY, or explicitly requested via `--open-passwords`), launches `open -a Passwords` and prints suggested item fields (`gtmux-kb-vault`, `hq-<fp>`, paste into Password).

### 3. Password Manager CLI Integrations (`--to 1password`, `--to pass`)
- `1password`: checks `op` in PATH and invokes `op item create --category="Secure Note" --title="gtmux KB vault (<fp>)"` piping a minimal JSON template via stdin (`op item create -`), or structured field stdin, so the secret never appears in argv.
- `pass`: checks `pass` in PATH and invokes `pass insert -m -f gtmux/kb-vault-<fp>` piping the annotated recovery block via stdin.

### 4. Restore Flow (`gtmux knowledge vault restore`)
- Accepts `[file]` (or `--file <path|->`) or `--from-clipboard`.
- Auto-detects format:
  1. Armored (`-----BEGIN AGE ENCRYPTED FILE-----`) or binary (`age-encryption.org/v1`) → decrypts using scrypt passphrase (TTY prompt or `--passphrase-file`).
  2. Plaintext (containing an `AGE-SECRET-KEY-1...` line, ignoring `#` comments) → parses directly.
- Extracts the `AGE-SECRET-KEY-1...` identity line, stores it via `ImportVaultKey`, and prints the backend, fingerprint, and count of encrypted sensitive entries now readable on this host.
- When `--from-clipboard` succeeds, clears the clipboard immediately if it still matches the imported key.

### 5. Non-Secret Backup Metadata (`.vault-meta.json`)
- Stored in `filepath.Join(Dir(), ".vault-meta.json")` (`0600`), containing only:
  - `last_backup_at` (int64 unix seconds)
  - `last_backup_method` (`"file" | "clipboard" | "1password" | "pass" | "export"`)
  - `public_key_fingerprint` (string)
- Included as optional fields on `VaultStatusReport` (`LastBackupAt`, `LastBackupMethod`) so `gtmux knowledge vault status` shows whether the current key has been backed up off-device and reminds the user gently when not yet backed up.
