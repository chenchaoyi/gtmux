# Proposal: Knowledge Base Reading, Full-Text Search, and Candidate Closure UX

## Problem

As an operator's HQ knowledge base grows to hundreds of entries (e.g., 360+ entries across 7 topics), the mobile Knowledge sheet exhibits several concrete usability bottlenecks:

1. **Search bar clipping & noisy metadata**: Scrolling clipped wrapped `[zh]` tags directly beneath the fixed search input; `[zh]` appended inline to titles caused awkward wrapping/truncation; 90% of rows repeated default `HQ reference` boilerplate; custom kebab-case topic slugs (`agent-reliability`) rendered raw alongside localized labels.
2. **Discovery & search gaps**: Users could not inspect high-impact entries (`hits` count and `Most used` sort), filter by standing rules / high hits / sensitive, search inside a topic drill-down view, or match keywords inside entry bodies via `/api/hq/knowledge?q=...`.
3. **Dead-end workflows**: The bottom `N captured notes waiting for HQ to write up` footer was static non-interactive text, and reading an entry offered no quick path to toggle original/translated text or ask HQ to revise an entry.

## Solution

1. **Backend (`internal/knowledge`, `internal/server`, `internal/app`)**:
   - Extend `GET /api/hq/knowledge?q=...` to also match plaintext live entry bodies (`Body` and `Alt.Body`, skipping encrypted/vault-locked payloads) via `KnowledgeBodyMatchIDs`.
   - Include bounded pending candidate summaries (`candidate_items`, up to 20 newest pending candidates with `key`, `topic`, `lesson`, `source`, `pane`, `at`) on `KnowledgeIndexPayload` so surfaces can display pending notes without an extra round trip.
2. **Mobile & iPad (`mobileapp/src/screens/KnowledgeSheet.tsx`, `KnowledgeEntryReader.tsx`, `knowledgeModel.ts`, `knowledgePresentation.ts`, `HQScreen.tsx`)**:
   - **P0**: Add bottom hairline divider/background to the search bar container; move language tags (`ZH`/`EN`) out of title prose into a clean metadata pill; suppress repetitive default `HQ reference` metadata while highlighting non-default rules; humanize custom kebab-case topic display names.
   - **P1**: Surface `×hits` on referenced entries; add `Recent` / `Most used` toggle and quick filter chips (`All` / `Standing rules` / `High hits` / `Sensitive`); keep search available inside topic drill-down views; merge debounced server-side body-search matches (`client.hqKnowledgeSearch`).
   - **P2**: Make the bottom pending candidates footer expandable to inspect `candidate_items` and prefill an HQ write-up prompt; add original/translation language toggle and an `Ask HQ to revise` action in `KnowledgeEntryReader`.

## Surfaces

- **Terminal**: No CLI output changes; `internal/knowledge` exposes `KnowledgeBodyMatchIDs` and bounded `CandidateItems` on `KnowledgeIndexPayload`.
- **Menubar**: N/A (does not embed the Knowledge Base reader).
- **Phone**: Full P0 + P1 + P2 KnowledgeSheet and KnowledgeEntryReader upgrade, wired to HQ composer prefill in `HQScreen`.
- **iPad**: Shares `KnowledgeSheet` and `KnowledgeEntryReader` in both compact and split two-column layouts.
- **Web**: Compatible with additive optional `candidate_items` field and enhanced `GET /api/hq/knowledge?q=...` body matching.
