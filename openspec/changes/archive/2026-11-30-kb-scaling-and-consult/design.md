# Design: HQ Knowledge Base Privacy, Consult Closure, and 1,000-Entry Scaling

## Architecture Decisions

### 1. Privacy & Correctness Invariants
- **`renderMachine()`**: Filter out `op.Sensitive` alongside `op.Audience != AudienceMachine || op.Status == StatusHypothesis`.
- **`knowledgeSensitive()`**: When marking an entry sensitive (`!f.off`), refuse whenever `cur.Audience != "" && cur.Audience != AudienceHQ` (covering both pending promotions AND already-landed `machine`/`repo`/`everyone` entries), instructing the caller to run `gtmux knowledge withdraw <id> --why …` first.
- **`MatchKnowledge()`**: Filter `live` to exclude `op.Sensitive || op.Status == StatusHypothesis` before invoking `search()`.
- **`KnowledgeIndex()`**: Read custom topic description from `t.Title` (where `knowledgeTopic` stores `--desc`) instead of `t.Body`.
- **`fromHQHome()`**: Resolve symlinks on both `os.Getwd()` and `state.HQHome()` and allow `cwd == home || strings.HasPrefix(cwd, home+string(os.PathSeparator))`, aligning with `events --since-seq` (`#960`).

### 2. Consult & CLI Structured Authoring
- **CLI flags on `add` and `supersede`**:
  - `--scope <local|project|hq|global>`
  - `--project <repo>` (required when `--scope project`, normalized with `cleanRepo`; rejected otherwise)
  - `--summary <text>` (optional concise action card summary; defaults to `op.Title` when `--scope` is set)
  - `--actions <csv>` (optional comma-separated action names)
  - When any of `--scope`/`--project`/`--summary`/`--actions` is passed, `--scope` is required (or inherited from predecessor on `supersede` if predecessor has `Memory`); builds a validated `MemoryRule` with `Confidence: "reported"` (preserving existing `Confidence`/`ProtectedReason`/`Evidence` on `supersede` when present).
- **Compact legacy card in `memoryCard()`**:
  - Structured `e.Memory != nil`: unchanged (`Title + Summary + Exceptions`, never truncating `Exceptions`).
  - Legacy `e.Memory == nil`: keep full body when `len([]rune(body)) <= 180`; otherwise take a clean ≤180-rune excerpt plus `"\nFull entry: gtmux knowledge show " + e.ID`. This keeps `TestConsultWholeCardsProtectedOverflowAndNegativeQuery` intact (whole-card selection, `TokenBudget: 1` still flags `MissingRequired`) while preventing multi-kilobyte legacy prose from blowing the default 1,200-token budget.
- **Fast `Snapshot` hashing**:
  - In `consultEntries()`, hash a deterministic digest over `(op.Op, op.ID, op.At, op.Seq, op.Title, op.Body, op.Supersedes, op.Audience, op.Status, op.Sensitive, op.Kind, op.Hits)` (or raw ledger bytes when loaded from disk via `Consult()`) without allocating a multi-MB `json.Marshal(ops)` slice.
- **`knowledge list --summary`**:
  - Adds `--summary` boolean flag to `knowledge list`. When combined with `--json`, emits each live entry without `body`, `alt.body`, or `sources`, keeping identity, titles (`title`, `alt.title`), topic, kind, provenance, hits, promotion/landing state, revision, and timestamps.

### 3. Write & Read Performance + `Lint()` Indexing
- **`ledgerBackupOnce()` fast-path**:
  - Check `os.Stat(src + ".bak-v1")` first; if it exists, return `nil` immediately.
  - Otherwise open `src` and scan only until the first valid JSON line with `"v" >= 2` (reading at most a few KB instead of parsing a 7.5 MiB file). Only read/copy the full file if every line is v1.
- **Single-fold targeted rendering in `commitKnowledge()`**:
  - After appending `op`, fold `append(ops, op)` in memory instead of calling `readKnowledgeState()` again.
  - Re-render only affected topic(s) (`op.Topic` and, for cross-topic `supersede`, `pred.Topic`), re-render `machine.md` only when the op touches a `machine`-audience entry or `machine.md` does not exist, and re-render `promotions/` only when promotion/landing/retire/supersede/withdraw/sensitive state changed.
- **`Lint()` indexing & caching**:
  - Precompute `liveByID`, `liveBySlug` (with ambiguity count), and `deadBySlug` (resolved through `successor` chains) in `O(N + S)`, making `resolve()` `O(1)` per link.
  - For `near-duplicate`, bucket live entries by `Kind`, build an inverted posting list `token -> []idx` per kind, accumulate shared token counts for `j > i`, and compute `overlap(toks[i], toks[j])` only for candidate pairs whose shared count meets `ceil(duplicateFloor * min(|toks[i]|, |toks[j]|))` — mathematically identical output in a fraction of the time.
  - Add an in-memory mutex-guarded stat cache in `internal/knowledge` keyed on `(ledgerPath, mtime, size, pendingPath, mtime, size)` for folded state (`KnowledgeIndex`) and `Lint` (including `tools` dir mtime and day bucket for time-based stale checks).

### 4. HTTP `/api/hq/knowledge` & Client Scaling
- **Server (`internal/server/hq.go`)**:
  - Always set `Cache-Control: no-store`.
  - Support optional `?q=`, `?topic=`, `?kind=` server-side filters (when absent, serve the exact unfiltered `KnowledgeIndex` JSON).
  - Compute strong ETag `"kb-<sha256[:16]>"` over the response bytes; return `304 Not Modified` when `If-None-Match` matches.
  - Gzip-compress response when client sends `Accept-Encoding: gzip` and payload ≥ 1 KiB.
- **Mobile (`mobileapp/`)**:
  - `GtmuxClient.hqKnowledge()` caches the last `{etag, value}` per client instance, sends `If-None-Match`, and returns the cached `KnowledgeIndex` on `304 Not Modified`.
  - `KnowledgeSheet.tsx` renders topic and search `EntryList` via virtualized `FlatList` instead of `<ScrollView>` + `.map()`, preserving all existing `testID`s, accessibility labels, scroll position tracking, and iPad split layout.
- **macOS (`macapp/`)**:
  - `HQResourceStore` polls `["knowledge", "list", "--summary", "--json"]`, caches computed `topics` on `entries` change, and exposes `loadEntryDetail(id:)` calling `["knowledge", "show", id, "--json"]` (cached by `id + revision`) when `HQKnowledgeView` opens an entry whose `body` is omitted.

## Risks & Trade-offs
- Changing `HQResourceStore` CLI invocation from `["knowledge", "list", "--json"]` to `["knowledge", "list", "--summary", "--json"]` assumes a matching CLI (`v1.0.217+`); `Gtmux.app` bundles its matching `gtmux` binary, and `HQKnowledgeView` still displays inline `entry.body` if present (preserving backward compatibility with tests and fixtures).
- Returning `304 Not Modified` on `/api/hq/knowledge` only triggers when a client sends `If-None-Match`, so older mobile clients and curl callers receive full `200 OK` JSON identically.
