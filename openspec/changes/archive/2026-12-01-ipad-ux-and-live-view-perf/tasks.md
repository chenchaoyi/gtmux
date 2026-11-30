## 1. OpenSpec & Test Design
- [x] Validate OpenSpec change `ipad-ux-and-live-view-perf` (`--strict`).
- [x] Author, seal, and commit `docs/test/designs/ipad-ux-and-live-view-perf-20261130.json` prior to any test edits.

## 2. Live View Expand Performance (P0-A2)
- [x] Implement tail-first initial window (`LIVE_INITIAL_TAIL_LINES = 64`) and progressive upward scrollback hydration in `LiveProgress.tsx`.
- [x] Memoize `ChatTurnsBody` in `ChatView.tsx` so Live View toggle and 1.5s pane updates never reconcile Markdown turns.

## 3. iPad P0 Fixes (5 items)
- [x] Pass in-flow `onShowSidebar` (`44×44`) from `SplitShell` into `DetailView`, `HQView` (`HQWorkspaceView`/`HQConsoleView`), `PaneBrowserView`, and `DesktopConversationView` (plus fullscreen `fsBar`).
- [x] Fix `SplitShell` native session resolution using `sameAgent`.
- [x] Fix `KnowledgeSheet` topic back-navigation, search placement, measured width split threshold, active row highlight, and `ActBar` keyboard avoidance.
- [x] Sync React Navigation stack with `WorkspaceContext.selection` across `compact ↔ regular` transitions in `App.tsx`.

## 4. iPad P1 & P2 Polish (10 items)
- [x] Center and cap `RowSheet`, `AttachSheet` (+ `accessible={false}` backdrop), `SnippetsPicker`, `SnippetsModal`, `HistoryModal`, `PairingScreen`, and `fullCompose`.
- [x] Complete hardware keyboard controls (`⌘K` focus when open, `⌘⏎` inline send, `useModalEscape` across remaining modals + `ActBar`-first `Esc`, cursor sync + readable native rows in `KeyCommandBridge`, `⌘=`/`⌘-` in HQ/Desktop views, modal `⌘F` capture, `⌘⇧N`, `⌘,`).
- [x] Align Chat/HQ composer/cards to `READING_WIDTH` on `regular` and stop `HQConsoleView` from folding its header on `workspaceMode`.
- [x] Make `PaneBrowserView` responsive 1/2/3-column masonry by measured width.
- [x] Add sidebar active highlight for HQ/All panes, quiet not-started HQ card, `layout` prop + `shellDrift.test.ts` `useSizeClass` guard, `HoverPressable`, fullscreen sidebar auto-hide, safe-area & `TerminalKeyPanel` cleanup, and full-width single-item `HQBriefCard`.

## 5. Tests, Docs & Verification
- [x] Add/update Jest tests covering all sealed cases, map selectors in `docs/test/implementations.json`, and run `python3 scripts/test_design.py --refresh`.
- [x] Run `cd mobileapp && npm run check`, `./scripts/check-design.sh`, and archive OpenSpec change `ipad-ux-and-live-view-perf`.
