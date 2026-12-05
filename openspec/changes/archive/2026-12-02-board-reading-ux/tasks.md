## 1. OpenSpec & Test Design

- [x] 1.1 Validate OpenSpec change `board-reading-ux` with `--strict`
- [x] 1.2 Author, seal, and commit test design in `docs/test/designs/board-reading-ux.json` before test edits

## 2. Implementation

- [x] 2.1 Add pure `mobileapp/src/screens/boardModel.ts` (search filtering, live pane extraction & priority sorting, row pane ID extraction)
- [x] 2.2 Add optional `onOpenPane` jump button inside expanded `StackedTable` rows in `mobileapp/src/ui/MarkdownView.tsx`
- [x] 2.3 Upgrade `mobileapp/src/screens/BoardSheet.tsx` (safe-area insets, wide `READING_WIDTH`, `useModalEscape`, search bar, live pane strip, `RefreshControl`, `###` count badges & expand/collapse all, high-contrast links & `openFile`/`openPreview`)
- [x] 2.4 Wire `agents`, `onOpenPane`, `onRefresh`, `refreshing`, `openFile`, and `openPreview` in `mobileapp/src/screens/HQScreen.tsx`

## 3. Tests & Verification

- [x] 3.1 Add unit and component tests in `mobileapp/src/screens/boardModel.test.ts` and `mobileapp/src/screens/BoardSheet.test.tsx`
- [x] 3.2 Refresh test design mappings (`python3 scripts/test_design.py --refresh`), run `cd mobileapp && npm run check` and `./scripts/check-design.sh`
- [x] 3.3 Archive OpenSpec change `board-reading-ux`
