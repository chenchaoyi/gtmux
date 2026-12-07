# Change: Cross-Surface Knowledge Management System (Phase 1 — Calm Reader, Standalone Web View, Graph & Health)

## Why

A cross-surface audit of gtmux's Knowledge Base (Go core, macOS Menubar, Web browser, and iPhone/iPad) alongside live usage metrics (367 live entries, 36 landed rules, 39 `escalation-due` recurring lessons, 120 broken bare-slug `[[wikilinks]]`, and 147 entries piled into the legacy `corrections` topic) shows that while `internal/knowledge/` already provides a strong append-only engine, the three UI surfaces expose less than 30% of it and present it like an internal audit ledger rather than a calm, user-friendly Knowledge Management System:

- **Graph & retrieval blind spots**: Bare `[[slug]]` links break even when the slug uniquely identifies a live entry; index rows lack body snippets and backlink counts; `GET /api/hq/knowledge/entry` auto-decrypts sensitive entries without an explicit reveal parameter; carrier sync status, 24 KiB rule budget, vault custody, and `escalation-due` suggestions are invisible over HTTP.
- **Web browser**: Trapped inside the floating HQ Hub modal (unreachable when no HQ pane is running), 100% read-only, single-column without split view, raw English wire slugs (`pitfalls`, `howto`, `mined`), search reloads destroy input focus, and unconstrained reading width stretches lines across 1600px.
- **macOS Menubar / HQ Workspace**: Entry titles render at 15pt (smaller than body headings), `MarkdownBody` prose is unselectable, `[[wikilinks]]` render cyan without navigating, standard `[label](url)` links print raw syntax, zero filters/sorts/timestamps/body-search, `HQMemoryBar` permanently crowds top chrome, and sensitive entries auto-reveal on click. Additionally, consecutive background wake turns in HQ conversation render as repeated identical `> 观察信号与处理过程` rows.
- **Mobile (iPhone / iPad)**: Drops `tags`, `encrypted`, `snippet`, and `backlinks` returned by the server; stacks redundant `Details` and `Record details` disclosures; lacks `Active Rules` and `Vault` views, pull-to-refresh, and masked-by-default sensitive viewing; collapses iPad portrait split view into phone mode.

Phase 1 delivers the calm, monochrome-first KMS reading, navigation, graph, health, and remote-action foundation across all surfaces, setting up Phase 2 (remote capture + 1-step promote/carry + candidate dismiss) and Phase 3 (safe CAS in-place editing via `ApplyReview`).

## What Changes

1. **Go Knowledge Engine & Owner HTTP API**:
   - Resolve unique bare `[[slug]]` wikilinks cleanly (while keeping genuinely ambiguous slugs flagged as `ambiguous-link`) and compute live `backlinks` + `backlink_count`.
   - Enrich `KnowledgeEntryRow` with plaintext `snippet` (empty for sensitive/encrypted entries) and `backlink_count`; enrich `KnowledgeEntryFull` with `backlinks`, `memory` summary, and explicit `reveal=0` opt-out for encrypted/sensitive entries (backward-compatible default when omitted).
   - Add owner-only `GET /api/hq/knowledge/health` returning carrier sync status, `LOCAL.md` / `machine.md` 24 KiB budget bytes, lint summary + top `escalation_due` suggestions, and vault custody status.
   - Rank `GET /api/hq/knowledge?q=` results (metadata matches ahead of body-only matches) and support `scope=rules|vault|tools` filter.
2. **Web Standalone Knowledge Workspace**:
   - Promote Knowledge Base to a first-class standalone main-workspace view reachable from the top bar, sidebar, and `⌘K` palette even when no HQ pane is running (with HQ Hub linking straight into it).
   - Calm monochrome-first 3-pane desktop layout (Nav rail: `All` / `Inbox` / `Active Rules` / `Vault` / `Tools` / `Topics` + quiet carrier budget footer; List rail with sticky live search that preserves focus and clean 2-line cards; Centered `max-width: 720px` reader with clickable `[[wikilinks]]`, backlinks, bilingual toggle, copy button, masked-by-default Vault reveal, collapsible `ⓘ` Entry Info inspector, and full support for existing remote lifecycle actions + `Ask HQ to revise` / `Ask HQ to write up`).
   - Full bilingual display vocabulary matching macOS/Mobile (no raw wire slugs) and responsive narrow-screen (`<=600px`) single-column layout.
3. **macOS Menubar / HQ Workspace**:
   - Upgrade `HQKnowledgeView` to a calm, resizable 3-pane KMS with `All` / `Inbox` / `Active Rules` / `Vault` / `Topics` views, search + filter + sort, `ⓘ` Entry Info inspector, and a top-right `Manage` popover housing `HQMemoryBar` and Carrier/Lint/Vault health.
   - Fix core reader defects: 22pt bold entry title, selectable `MarkdownBody` prose across all block types, clickable `[[wikilink]]` navigation + Backlinks, `[label](url)` & `*italic*` parsing, clean desktop table rendering, bilingual toggle, copy action, and masked-by-default sensitive entry reveal (`--reveal` only after clicking Reveal).
   - Collapse consecutive HQ background wake turns in `HQWorkspaceConversation` into a single calm grouped disclosure (`Background checks · N` / `后台自动巡检 · N 次`).
4. **Mobile (iPhone & iPad)**:
   - Unify views (`All`, `Inbox`, `Active Rules`, `Vault`), add `tags` / `encrypted` / `snippet` / `backlinks` typing and UI, pull-to-refresh + Retry CTA, masked-by-default sensitive reading (`reveal=0` → explicit Reveal), clickable `[[wikilinks]]` + Backlinks, cleaner reader moving `Record details` into an `ⓘ` info sheet (eliminating redundant disclosure clutter), fix primary CTA icon per action, auto-dismiss confirmation toast, and refine iPad split threshold (`>= 680pt`) + iPad `HQCard` shortcut.

## Surfaces

- **Terminal / CLI**: Unique bare-slug `[[wikilink]]` resolution in `internal/knowledge` improves `show`, `render`, and `lint` accuracy; CLI mutation gates and existing JSON contracts remain backward-compatible.
- **Menubar**: Upgraded `HQKnowledgeView` 3-pane calm KMS, fixed `MarkdownBody` text selection / links / clickable wikilinks / masked Vault reveal, `Manage` popover for backup & health, and grouped HQ wake disclosure in `HQWorkspaceConversation`.
- **Phone**: Unified calm views (`All` / `Inbox` / `Active Rules` / `Vault`), masked Vault reveal, `tags` & `backlinks`, `ⓘ` entry info sheet, pull-to-refresh, fixed CTA icon, and auto-dismiss toast.
- **iPad**: Refined split-view threshold (`>= 680pt`), dedicated `HQCard` Knowledge entry point, and the same upgraded calm KMS reader/inspector.
- **Web**: New standalone main-workspace Knowledge Base view (accessible even without a running HQ pane), calm 3-pane layout, live focus-preserving search, localized vocabulary, clickable wikilinks, masked Vault reveal, `ⓘ` inspector, and wired remote actions (`carry`, `land`, `withdraw`, `retire`, `feedback`, `Ask HQ`).

## Impact

- Affected specs: `openspec/specs/hq-knowledge/spec.md`
- Affected packages: `internal/knowledge`, `internal/server`, `internal/app`, `internal/server/web`, `macapp/Sources/GtmuxBar`, `mobileapp/src`
- No breaking wire changes: all new JSON fields are additive (`omitempty`), `reveal` query parameter defaults to existing behavior when omitted, and no `.ledger.jsonl` schema rewrite is required.
