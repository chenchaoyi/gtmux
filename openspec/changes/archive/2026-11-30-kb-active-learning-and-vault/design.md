# Design: kb-active-learning-and-vault

## 1. Cross-OS Sensitive Entry Vault (`internal/knowledge/secretvault*.go`)

- **Ciphertext format**: Encrypt `Body` and `Alt.Body` with `filippo.io/age` X25519 into `BodyEnc` / `Alt.BodyEnc` using `"age-b64:" + base64.StdEncoding.EncodeToString(ciphertext)` and clear plaintext `Body` / `Alt.Body` before appending to `.ledger.jsonl`.
- **Zero-prompt reads and writes**:
  - Save the public recipient (`age1...`) at `knowledge/.vault.pub` (`0600`) so encryption (`add --sensitive`, `supersede`, `sensitive`, `vault encrypt`) never needs to unlock the private key once initialized.
  - Normal `foldKnowledge`, `KnowledgeIndex`, `list`, `search`, `consult`, `spawn`, `lint`, and `review export` never touch the private key.
  - Decryption occurs only on explicit `gtmux knowledge show <id> --reveal` or owner-authenticated `KnowledgeEntry(id)` (and `sensitive --off`).
- **Platform key custody** (no `runtime.GOOS` switches in core logic):
  - Resolution order: (1) `GTMUX_KB_KEY` env var, (2) OS keystore via build-tagged adapter (`secretvault_darwin.go` via `/usr/bin/security`, `secretvault_linux.go` via `secret-tool` when `DBUS_SESSION_BUS_ADDRESS` is set, `secretvault_other.go` unsupported), (3) `0600` local key file `knowledge/.vault.key` inside a `0700` directory.
  - `GTMUX_KB_VAULT_BACKEND=auto|keychain|secret-tool|file` allows deterministic testing and explicit operator selection without touching the host login keychain in tests.
- **Topic & promotion renders**:
  - Rendered topic `.md` files never contain sensitive entry bodies; sensitive entries render with a lock placeholder directing the reader to `gtmux knowledge show <id> --reveal`.
  - `writeTopicRender` and `renderPromotions` write with `0600` permissions.
- **Migration (`gtmux knowledge vault encrypt`)**:
  - Under `withKnowledgeLock`, initializes the vault if needed, encrypts every live sensitive entry's plaintext body/alt body, scrubs historical plaintext bodies of currently-sensitive IDs from `.ledger.jsonl` via atomic temp-write + verify-decrypt + rename, and re-renders topic files.

## 2. Active Learning, Self-Built Tools, and `spawn --inject-kb`

- **First-class tools in `Consult`**:
  - `ConsultItem` gains `Tools []string` listing normalized `knowledge/tools/<script>` paths found in the entry.
  - `memoryCard` appends a concise `Tools: ...` line when tool paths are referenced and not already present in the card text.
  - Tool-linked `howto` entries receive a relevance boost (`+0.35`) on diagnostic/dispatch queries and are eligible for `role:"hq"` even before `MemoryRule` backfill (marked with a `needs_verify` note).
- **Spawn preflight & opt-in injection**:
  - `ConsultForSpawn(cwd, goal, budget)` runs `Consult` with `Role: "worker"`, `Action: "dispatch"`, `Project: cleanRepo(cwd)`, capped at 3 cards and `budget` tokens (default 300), falling back to `MatchKnowledge` when no structured cards match.
  - `gtmux spawn --inject-kb` attaches compact non-sensitive, non-hypothesis cards (max 3 cards, <=300 tokens) in a delimited context footer appended to the dispatched goal and best-effort records a `shown` usage receipt with a hashed task key.

## 3. Lint Evolution Loop, Miner Denoising, and Spool Compaction

- **`escalation-due`**: `lintWith` emits a `review` finding when a live non-sensitive, non-hypothesis entry has `Hits >= 3 && Audience == ""` or `Hits >= 6 && Audience != ""`.
- **Monolingual exemption**: `op.Sensitive || op.Topic == "accounts"` are exempt from `monolingual`.
- **Aggregated lint output**: `gtmux knowledge lint` (human text mode) prints all `issue` and actionable `review` findings while summarizing `orphan`, `monolingual`, and `assumed-kind` counts in a footer line; `--detail` expands all findings; `--json` remains full.
- **Miner error denylist**: Expand `internal/mine/errors.go` `errorDeny` to drop generic Python runtime trace errors (`AttributeError`, `JSONDecodeError`, `ValueError: substring not found`, `KeyError`, `TypeError`, `IndexError`, `SyntaxError`, `NameError`) and routine shell probe misses (`ls/stat/grep/cat/rm/wc: ...: No such file or directory`).
- **Spool compaction**: `gtmux knowledge compact` (HQ-gated, under `withKnowledgeLock`) rewrites `.pending-distill.jsonl` atomically keeping only unsettled candidate records (whose IDs have no committed settlement in `.ledger.jsonl`), leaving normal `add`/`dismiss` source-retention semantics intact.
