# Change: Unify and Polish Session Pages Across App and Browser

## Why

A cross-surface audit of the Mobile App (Phone & iPad) and Web Browser (Focused single-pane & Workbench Tile) session pages exposed concrete functional gaps and cross-surface divergences across headers, composer toolbars, Diff, Display settings, fullscreen chrome, and Trace:

1. **Web desktop usability & parity gaps**: `.cx-keys` (snippets, input history, terminal keys) is hidden on desktop (`pointer: fine`); Diff polling replaces the entire DOM on change (wiping expanded trees, wrap state, and scroll); Workbench tiles lack waiting approval cards and Chat send echo; `pollConversationStatus` misses `bg`/`error`/`since` updates and `.chat-state` shows green `idle` on errored panes; Chat lacks a jump-to-bottom button and expand-all toggle.
2. **Mobile Diff, display & fullscreen gaps**: `DiffModal` hardcodes dark body/cards under light mode, disables text selection, and lacks expand-all, refresh, and persisted wrap; `terminalLayout` (`fit`/`original`) resets on every pane switch; `DesktopConversationView` lacks display settings and fullscreen; light-mode Chat fullscreen hardcodes dark circular buttons; `Diff` hides on detached-HEAD repos; `HistoryModal` clear does not distinguish current scope vs all projects.
3. **Trace isolation & parity**: Neither surface lets users jump from a Trace record back to that turn in Chat; Mobile `TraceModal` leaves the shared `overview()` model unwired, hardcodes low-contrast `BRAND` links in light mode, merges Kind and Session into one flat filter list, and omits `appearance`/copy-path fallback in document preview; Web Trace duplicates `&context=1` and polls without ETag from Terminal mode.

## What Changes

- **Web (`internal/server/web/`)**: Show composer quick-tools/keys bar on desktop, preserve Diff tree/wrap/scroll across polls with Expand/Collapse all and Retry, bring approval cards + Chat send echo + `onAction` + readable native `⌘K` coverage to Workbench tiles, sync `bg`/`error`/`since` in `pollConversationStatus` and header/`.chat-state`, add Chat Jump-to-Bottom & Expand-all, respect typography settings in `.live-output`, stop `ArrowUp`/`ArrowDown` from hijacking Focused Terminal scrolling, add Jump-to-Chat from Trace, deduplicate `&context=1`, add ETag polling for Trace from Terminal, and clean up dead JS/CSS.
- **Mobile (`mobileapp/src/`)**: Theme `DiffModal` cleanly for light & dark palettes with selectable rows, Expand/Collapse all, manual refresh, and persisted wrap; persist `terminalLayout` (`fit`/`original`) globally; wire `SessionDisplayMenu` + fullscreen into `DesktopConversationView`; adapt Chat fullscreen floating buttons to light/dark palettes; align iPad `JumpToBottom` with the reading column; clarify/scope `HistoryModal` clear; allow Diff on tmux panes without a named branch; wire shared `overview()` bar, sectioned Kind/Session `FilterMenu`, high-contrast links, `openFile` appearance/copy-path, and Jump-to-Chat into `TraceModal` & `ChatView`.

## Surfaces

- **Terminal / CLI**: No CLI behavior changes; Web/Mobile terminal views gain consistent display persistence, non-hijacked desktop arrow navigation, and desktop special-key access.
- **macOS menubar**: Unchanged in this PR (already polished in #1995 and HQ HITL in #1998).
- **Phone**: Light-mode `DiffModal` with selection/expand/refresh, persisted terminal wrap, display & fullscreen controls on external conversations, light-mode fullscreen controls, scoped history clear, and `TraceModal` overview bar + Jump-to-Chat + sectioned filters.
- **iPad**: Same Mobile improvements plus `JumpToBottom` aligned to the centered `READING_WIDTH` column in Chat.
- **Web**: Desktop composer key/snippet/history bar, state-preserving Diff with Retry/Expand-all, Workbench Tile approval cards & Chat send echo, consistent `errored`/`bg` headers & `.chat-state`, Chat Jump-to-Bottom & Expand-all, Live View typography sync, and Trace Jump-to-Chat + ETag polling.

## Impact

- Affected specs: `browser-mirror`, `mobile-chat-view`, `mobile-app`.
- Affected code: `internal/server/web/{app.js,style.css,trace-view.js,app.test.cjs}` and `mobileapp/src/{screens/DetailScreen.tsx,screens/DesktopConversationView.tsx,ui/ExternalConversationHeader.tsx,ui/DiffModal.tsx,ui/ChatView.tsx,ui/JumpToBottom.tsx,ui/Composer.tsx,ui/HistoryModal.tsx,ui/fontSettings.ts,trace/TraceModal.tsx}`.
