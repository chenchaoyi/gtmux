# Design: kb-reading-search-candidates

## Backend Extensions

1. **Full-text body search on `GET /api/hq/knowledge?q=...`**:
   - `internal/knowledge.KnowledgeBodyMatchIDs(q string) map[string]bool` splits `q` on whitespace into lowercased terms and returns live entry IDs whose `Body` or `Alt.Body` (plaintext only — encrypted entries without decrypted body are skipped safely) contains all terms.
   - `internal/server.Deps` gains optional `HQKnowledgeBodyMatch func(q string) (map[string]bool, error)`.
   - `filterKnowledgeIndex` accepts `bodyMatches map[string]bool` and keeps rows matching either metadata fields or `bodyMatches[id]`.
   - `internal/app/serve.go` wires `HQKnowledgeBodyMatch: knowledge.KnowledgeBodyMatchIDs`.
2. **Pending candidate summaries in `KnowledgeIndexPayload`**:
   - Add `KnowledgeCandidateRow` (`key`, `topic`, `lesson`, `source`, `pane`, `at`) and `CandidateItems []KnowledgeCandidateRow \`json:"candidate_items,omitempty"\`` to `KnowledgeIndexPayload`.
   - Populate up to 20 newest pending candidates from `PendingCandidates()` inside `KnowledgeIndex(now)` so clients show the exact pending notes when tapping the footer without adding a new endpoint.

## Mobile Presentation & State

1. **P0 Visual Cleanup**:
   - Wrap the search bar (and filter chips) in a header bar container with `backgroundColor: pal.bg` and `borderBottomWidth: StyleSheet.hairlineWidth`, cleanly separating fixed controls from scrolled content.
   - In `EntryRow`, use `resolveEntry(e, zh)` directly so `EntryTitle` never appends `[zh]`/`[en]` inline; show a compact `ZH`/`EN` pill in the metadata row when `resolved.tag` is non-empty.
   - Only display `knowledgeUsage(e, zh).line` in list rows when the entry has a non-default use (`!!e.audience || !!e.promoted_at || !!e.landed_at`), suppressing repetitive `HQ reference` on 90% of rows.
   - Add `formatTopicDisplay(value, zh)` that delegates known topics to `knowledgeTopic` and formats unknown kebab/snake slugs (e.g. `agent-reliability` → `Agent reliability`) without altering `knowledgeTopic`'s exact compatibility contract.
2. **P1 Browsing & Search**:
   - Add `sortMode: 'recent' | 'hits'` (`Recent` / `Most used`) and `filterMode: 'all' | 'rules' | 'hits' | 'sensitive'` (`All` / `Standing rules` / `High hits` / `Sensitive`) in `KnowledgeSheet`.
   - Render `×{e.hits}` in `EntryRow` metadata when `(e.hits ?? 0) >= 2`.
   - Keep `findBar` visible in `pane.kind === 'topic'` so users can filter within large topics like `Corrections`.
   - Add `client.hqKnowledgeSearch(q, signal)` (`GET /api/hq/knowledge?q=...`) invoked with a 250ms debounce when `query.trim().length >= 2`, merging any server-returned entries not already matched locally (marking them with a `Matched in body` / `命中正文` metadata hint).
3. **P2 Action Loops**:
   - Make the pending candidates footer a toggleable card revealing `index.candidate_items` (lesson, topic, age) plus a button `Ask HQ to write up` (`onAskHQ`).
   - In `KnowledgeEntryReader`, add a language toggle pill (`Original` / `Translation`) when both halves exist (`alt_title` or `alt_body`), and add `Ask HQ to revise` (`onAskHQ`) in the `More` menu.
