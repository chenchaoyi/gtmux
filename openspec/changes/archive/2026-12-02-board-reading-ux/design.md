# Design: Mobile Situation Board Reading & Navigation UX

## Modularity & Invariants

- All search filtering, live-pane extraction, and pane-ID parsing live in a pure, dependency-free module `mobileapp/src/screens/boardModel.ts` so `BoardSheet.tsx` stays declarative and easy to maintain.
- All existing `BoardSheet` invariants remain untouched:
  - First non-empty section opens by default; `###` entries remain collapsed on initial render so layout cost stays minimal (`outline * 3 < all`).
  - Lifted `Still waiting on you` / `还等你定的` decision section stays at top and is never duplicated in the outline.
  - Polling re-parses preserve expanded sections/entries and never snap shut mid-read.
  - Closed rows in `MarkdownView` `StackedTable` (`foldRows`) never render long status bodies or extra field labels; the optional `"Open %N ›"` button renders ONLY inside the expanded row card.

## Component Wiring

- `BoardSheet`:
  - Uses `useSafeAreaInsets()` with graceful fallback (`{top: 0, bottom: 0, left: 0, right: 0}` in unit tests without a SafeAreaProvider, via `useSafeAreaInsets` or safe wrapper). Note: check how `DetailScreen` / `KnowledgeSheet` handle `useSafeAreaInsets` in Jest! (In `jest.setup.js`, `react-native-safe-area-context` is mocked cleanly.)
  - Search bar (`testID="hq-board-search"`) is shown when the board has content. While `query.trim() !== ''`, `filterBoardOutline` computes matching `ask` items and sections/children, auto-expanding matching sections and entries. Clearing the query restores the user's saved `open` set.
  - Live pane quick-jump strip renders only when `onOpenPane` is supplied AND at least one live pane from `agents` appears on the board. Sorted by `statusRank` (`waiting` → `working` → `idle` → `running`).
  - `boardMdColors(pal)` reuses `readingColors(pal).link` so links are legible in both light and dark modes.
  - `openFile` and `openPreview` are optional props passed down to every `MarkdownView` inside `BoardSheet`, keeping read-only/demo callers working without extra setup.
