# Design: Cross-Surface Knowledge Management System (Phase 1)

## Visual & Product Direction

- **Calm, monochrome-first editorial aesthetic**: Neutral surfaces, hairline borders, clear typography hierarchy (`22–24px` bold document title, `14–15px` prose at `1.65–1.75` line-height, `max-width: 720px` measure), and quiet muted metadata (`2d ago · ×6 · HQ rules`). Avoid rainbow/multi-color badge clutter on every list row; reserve color strictly for active selection/primary actions and genuine attention states (overdue `>= 14d` or carrier drift).
- **Truthfulness boundaries preserved**:
  - Recording or applying a rule still states clearly that new sessions load updated files while running sessions may need a restart, and product feedback does not confirm a release.
  - Sensitive entries stay encrypted at rest (`age` X25519), never appear in `machine.md`, repo blocks, `consult`, or plaintext body search, and now default to masked/locked display in GUI readers until the owner explicitly clicks **Reveal**.
  - All `/api/hq/knowledge*` endpoints remain strictly **OWNER-only** (`403` for guests).

## Technical Design

### 1. Unique-Slug Wikilink Resolution & Backlinks (`internal/knowledge/`)
- `resolveLinkTarget(ref string, live map[string]knowledgeOp, superseded map[string]string) (targetID string, ambiguous bool)`:
  1. Exact live ID match (`live[ref]`) → `(ref, false)`.
  2. Superseded chain match (`followSuperseded(ref, live, superseded)`) → `(target, false)`.
  3. Bare slug fallback (only when `!strings.Contains(ref, "/")`): collect all live entries whose slug (`strings.SplitN(id, "/", 2)[1]`) equals `ref`. If exactly 1 matches → `(matchID, false)`; if `> 1` → `("", true)` (`ambiguous-link`); if `0` → `("", false)` (`broken-link`).
- `computeBacklinks(live map[string]knowledgeOp, superseded map[string]string) map[string][]KnowledgeBacklink`: scans non-sensitive live bodies for `[[...]]` tokens, resolves via `resolveLinkTarget`, deduplicates per `(source, target)`, excludes self-links, and sorts deterministically by `at desc, id asc`.
- `extractSnippet(op knowledgeOp, lang string) string`: for non-sensitive entries, picks the first meaningful non-heading prose line from the selected body, strips inline markdown markers (`**`, `` ` ``, `[[...]]`, `[text](url)`), and trims cleanly to `<= 140` runes. Always returns `""` for sensitive/encrypted entries so no secret preview ever leaks into index rows.

### 2. HTTP API Additions (`internal/server/hq.go`, `internal/app/serve.go`)
- `GET /api/hq/knowledge`:
  - Existing query params `?topic=&kind=&q=` preserved; adds `?scope=rules|vault|tools`.
  - When `?q=` is present, entries whose metadata (`title`, `alt_title`, `id`, `topic`, `tags`) matches all terms rank before entries matching only in body text.
  - Each `KnowledgeEntryRow` includes additive `snippet` and `backlink_count`.
- `GET /api/hq/knowledge/entry?id=<id>&reveal=0|1`:
  - When `reveal=0` is explicitly passed AND the entry is `sensitive` or `encrypted`, `KnowledgeEntryWithReveal(home, id, false)` skips private-key decryption and returns `body: ""`, `alt_body: ""`, `encrypted: true` (or `sensitive: true`). Omitting `reveal` or passing `reveal=1` preserves existing on-demand decryption.
  - Response adds `backlinks: []KnowledgeBacklink` and `memory` (when present).
- `GET /api/hq/knowledge/health`:
  - Owner-only read-only endpoint returning `KnowledgeHealthPayload`:
    - `carriers`: per-agent sync state (`agent`, `path`, `state`, `detail`)
    - `budgets`: `{local_md_bytes, machine_md_bytes, limit_bytes}`
    - `lint`: `{counts, escalation_due: [{id, topic, title, hits, audience}]}` (bounded to top 20 by hits desc)
    - `vault`: `{initialized, key_reachable, backend, sensitive_total, sensitive_encrypted, sensitive_plaintext, last_backup_at}`

### 3. Web Standalone Main-Workspace View (`internal/server/web/`)
- Dedicated full-canvas container `#kb-workspace` (toggled cleanly against `#workbench` / `#focus` / `#radar` via a top-bar `Knowledge` button, sidebar shortcut, `⌘K` palette entry, and HQ Hub shortcut — reachable even when `supervisors.length === 0`).
- Pure helper module `internal/server/web/hq-hub.js` extended with unified bilingual presentation tables (`topicLabel`, `kindLabel`, `provenanceLabel`, `usageModel`), calm 3-pane renderer (`renderKnowledgeWorkspace`), live debounced search (preserving input DOM & focus across re-renders by updating only the results container!), clickable `[[wikilink]]` parsing in `mdInline` / KB renderer, Backlinks section, masked Vault card + explicit `Reveal` (`reveal=1`), collapsible `ⓘ` Entry Info drawer, Health popover (`GET /api/hq/knowledge/health`), and wired owner actions (`POST /api/hq/knowledge/act` for `carry`, `land`, `withdraw`, `retire`, plus `feedback` and `Ask HQ`).

### 4. macOS Menubar / HQ Workspace (`macapp/Sources/GtmuxBar/`)
- `HQKnowledgeView` upgraded to calm 3-pane `HSplitView` / resizable split:
  - Left Nav Rail (`All`, `Inbox`, `Active Rules`, `Vault`, `Topics`, plus quiet bottom carrier budget summary).
  - Middle List Rail (sticky search matching title/id/topic/tags/body-snippet, Kind/Scope filters, Recent/Most-used sort, total count, timestamps, snippet preview, zero `"HQ reference"` row clutter).
  - Right Reader (`22pt` bold title, quiet metadata strip, action bar with `EN/中`, `Copy`, `Manage` health/backup popover, `ⓘ` Inspector toggle; masked Vault card until explicit `Reveal`; selectable `MarkdownBody` with clickable `[[wikilinks]]`, real `[label](url)` links, `*italic*`, clean tables, and Backlinks).
- `HQWorkspaceConversation.swift`: group runs of consecutive `turn.signal == true` turns into a single calm disclosure (`Background checks · N` / `后台自动巡检 · N 次`) while keeping single non-grouped exchanges readable.

### 5. Mobile App (`mobileapp/src/`)
- Update `client.ts` types (`tags`, `encrypted`, `snippet`, `backlink_count`, `backlinks`, `memory`, `reveal` option on `knowledgeEntry`, and `knowledgeHealth()`).
- Upgrade `KnowledgeSheet.tsx` & `KnowledgeEntryReader.tsx`:
  - Top view selector (`All` / `Inbox` / `Active Rules` / `Vault`) + clean monochrome styling + pull-to-refresh + Retry CTA on error.
  - Masked sensitive entry display (`reveal=0` initial read → tap `"Reveal"` fetches `reveal=1`).
  - Move `Record details` into a dedicated `ⓘ` Entry Info modal/drawer; render body directly without the redundant default-open `Details` disclosure; show Backlinks and clickable `[[wikilinks]]`; fix primary CTA icon per action; auto-dismiss `done` banner; lower iPad split threshold to `680pt` and add Knowledge button to iPad `HQCard`.
