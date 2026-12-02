# Mobile Situation Board Reading & Navigation UX

## Why

The HQ situation board (`BoardSheet`) is the commander's overview of every active pane, waiting decision, and handover entry, often spanning 8–48 KB of structured Markdown. Currently `BoardSheet` has several friction points on iPhone, iPad, iPhone Duo, and Android:
1. No search/filter control to quickly find a pane (`%12`), project, or PR across sections and `###` handover entries.
2. No direct jump from a pane mentioned on the board to its live session (even though `HQScreen` already holds `agents` and `onOpenPane` for `HQActsSheet` and `TasksSheet`).
3. No pull-to-refresh to fetch a fresh board on demand between 30-second background polls.
4. No safe-area insets (clipping under Android status bars / landscape notches) and no centered `READING_WIDTH` column or hardware-keyboard Escape dismissal on iPad / unfolded iPhone Duo.
5. Links render in muted gray (`pal.fg2`) instead of the app's reading link color, and neither local document preview (`openFile`) nor localhost web preview (`openPreview`) is wired inside the board.
6. `###` sub-entries omit item counts, and multi-entry sections lack an inline Expand all / Collapse all toggle.

## What Changes

1. **Pure board model (`mobileapp/src/screens/boardModel.ts`)**:
   - `filterBoardOutline(sections, ask, query)`: case-insensitive search across `ask` items, `##` sections, and `###` entries; returns matched items, matched outline, and the set of keys to auto-expand while a query is active.
   - `extractBoardLivePanes(sections, agents)`: extracts live panes referenced on the board (deduplicated, ordered with `waiting` panes first, then `working`, then `idle`/`running`) for one-tap session jumping.
   - `extractPaneId(text)`: extracts a single leading pane ID (`%\d+`) from a stacked table row's head for in-card jump buttons.
2. **Enhanced `BoardSheet` (`mobileapp/src/screens/BoardSheet.tsx`)**:
   - Safe-area insets (`useSafeAreaInsets`), hardware keyboard Escape (`useModalEscape`), and centered `READING_WIDTH` column on wide canvases (iPad & iPhone Duo).
   - Lightweight search bar (`hq-board-search`) with clear button and "No matching notes" state; preserves the user's pre-search expansion state when cleared.
   - Live pane quick-jump chip strip (`hq-board-pane-<id>`) showing status dots and jumping directly to the pane via `onOpenPane`, plus in-row `"Open %N ›"` button inside expanded stacked pane rows (`MarkdownView` optional `onOpenPane`).
   - Pull-to-refresh (`RefreshControl`) wired to `onRefresh` / `refreshing`.
   - Count badges on countable `###` sub-entries and an inline Expand all / Collapse all control inside multi-entry sections.
   - Readable accent links via `readingColors(pal).link` plus `openFile` and `openPreview` wiring.
3. **`HQScreen` wiring (`mobileapp/src/screens/HQScreen.tsx`)**:
   - Pass `agents`, `onOpenPane`, `onRefresh`, `refreshing`, `openFile`, and `openPreview` to `BoardSheet`.

## Surfaces

- **Terminal (`terminal` / `终端`)**: No CLI changes; reads the existing `GET /api/hq/board` payload.
- **Menu bar (`menubar` / `菜单栏`)**: Not applicable; macOS menu bar does not host `BoardSheet`.
- **Phone (`phone` / `手机`, iPhone, iPhone Duo, Android)**: Gains safe-area protection, in-board search, live pane quick-jump strip & expanded-row jump button, pull-to-refresh, `###` count badges, expand/collapse all for multi-entry sections, and clickable document/localhost preview links.
- **iPad (`iPad`)**: Gains all phone improvements plus a centered `READING_WIDTH` reading column and hardware-keyboard `Escape` dismissal.
- **Web (`Web`)**: Web HQ Hub already ships its own board tab in `hq-hub.js`; this change improves the mobile native `BoardSheet` surface.
