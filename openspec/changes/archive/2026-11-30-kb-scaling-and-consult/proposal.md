# Proposal: HQ Knowledge Base Privacy, Consult Closure, and 1,000-Entry Scaling

## Why
A live single-machine gtmux HQ knowledge base has grown past 900 active entries (7.47 MiB ledger, 3,208 operations), exposing three architectural bottlenecks and two privacy/correctness gaps:
1. **Privacy & safety leaks**: `renderMachine()` does not skip `Sensitive` entries, `knowledge sensitive` permits marking already-landed non-HQ entries without withdrawal, and `MatchKnowledge()` (used by `gtmux spawn`) does not filter `Sensitive` or `StatusHypothesis` entries.
2. **Retrieval blind spots**: `gtmux knowledge consult` excludes ~90% of unpromoted legacy entries because `knowledge add`/`supersede` have no CLI flags to author `MemoryRule` (`scope`, `project`, `summary`, `actions`), while legacy entries lacking `Memory.Summary` feed their full body (median 671 Han chars ≈ 1,342 estimated tokens) into `consult` and exceed the default 1,200-token budget on a single match.
3. **Scaling & polling bottlenecks**: Every write reads and parses the entire ledger in `ledgerBackupOnce()`, folds twice, and re-renders every topic file; `Lint()` performs `O(L×N)` link scans and `O(N²)` pairwise overlap synchronously on `serve`'s slow tick; `/api/hq/knowledge` omits custom topic descriptions (`t.Body` instead of `t.Title`), lacks caching/ETag/gzip/filtering, and serves ~500 KiB every 30s to mobile (`ScrollView` non-virtualized rendering) while macOS spawns `knowledge list --json` (~1.8 MiB full bodies) every 20s.

## What Changes
- Close privacy/safety leaks in `renderMachine()`, `knowledgeSensitive()`, and `MatchKnowledge()`.
- Fix `KnowledgeIndex()` custom topic descriptions (`t.Title`) and allow HQ mutations from subdirectories beneath `state.HQHome()` (matching `events --since-seq`).
- Add `--scope`, `--project`, `--summary`, and `--actions` flags to `knowledge add`/`supersede`, add compact bounded legacy cards in `Consult()` (preserving structured `MemoryRule` cards and untruncated `Exceptions`), hash raw ledger bytes for `ConsultResult.Snapshot`, and add `knowledge list --summary` to omit bodies/sources for lightweight clients.
- Eliminate redundant full-ledger reads/re-renders on writes (`ledgerBackupOnce` fast-path + single-fold targeted topic rendering), index `Lint()` link resolution and inverted-posting-list near-duplicate pruning with stat-keyed caching, and add stat-keyed caching, `ETag`/`304 Not Modified`, `Cache-Control: no-store`, `gzip`, and optional `?q=&topic=&kind=` filtering to `GET /api/hq/knowledge`.
- Update mobile (`api/client.ts` `If-None-Match` ETag cache + `KnowledgeSheet.tsx` `FlatList` virtualization) and macOS (`HQResourceStore.swift` `--summary` polling + on-demand `knowledge show` detail fetch + cached `topics`).

## Surfaces
- **terminal**: New optional CLI flags (`--scope`, `--project`, `--summary`, `--actions` on `add`/`supersede`; `--summary` on `list`), HQ-subtree mutation CWD support, privacy-filtered `spawn` KB echo, compact legacy cards in `consult`, faster writes/lint.
- **menubar**: `HQResourceStore` switches 20s KB polling from full-body `knowledge list --json` to `knowledge list --summary --json` (~10× smaller), caches grouped `topics`, and loads full entry body on demand via `knowledge show <id> --json`.
- **phone**: `GtmuxClient.hqKnowledge` sends `If-None-Match` and reuses cached `KnowledgeIndex` on `304 Not Modified`; `KnowledgeSheet` virtualizes topic and search entry lists with `FlatList`.
- **iPad**: Same `If-None-Match`/`304` polling optimization and virtualized `FlatList` in the Knowledge split-view list column.
- **Web**: No UI change; `GET /api/hq/knowledge` remains backward-compatible and adds `ETag`, `Cache-Control: no-store`, gzip, and optional query filtering for any HTTP consumer.
