# Design: Mac Command Palette Polish

## Key Routing & IME Safety

Extract a pure, testable `CommandPaletteKeyRouter` that evaluates key events before AppKit hands them off:
- When `hasMarkedText == true` (active CJK/IME composition), always return `.passThrough`.
- `Escape`: return `.clearQuery` when `!query.isEmpty`, else `.hide`.
- `↑` / `↓` and `Ctrl+P` / `Ctrl+N` (control-only): move selection with wrap-around and set `followScroll = true`.
- `Return` / keypad `Enter`:
  - With `.command` only (`⌘⏎`): `.activateSecondary` (opens HQ Workspace for HQ, Desktop Conversation for readable external sessions, or falls back to primary).
  - Unmodified: `.activatePrimary`.
- `⌘1`–`⌘9` (strictly `.command` only): `.directActivate(n - 1)`.
- `⌘C` (strictly `.command` only, AND `searchSelectionLength == 0`): `.copySelected` (copies pane ID / location to pasteboard with inline confirmation toast in the bottom bar).
- Plain `1`–`9` (no modifiers, `query.isEmpty`): return `.sendReply(n)` ONLY when the selected entry is a `.waiting` tmux agent whose loaded `WaitingReplyView` options explicitly contain option `n`. Otherwise `.passThrough` so digits type into search cleanly.

## Geometry, Multi-Monitor & Lifecycle

- `PaletteLayout.targetScreen(mouseLocation:screens:mainScreen:)` chooses the screen containing the pointer, falling back to `mainScreen`.
- `PaletteLayout.listHeight(content:visibleScreenHeight:)` caps measured `ListContentHeight` at `min(max(visible * 0.52, 260), 480)`.
- `PaletteLayout.anchoredFrame(current:newSize:visibleFrame:)` preserves `current.maxY` when height changes during typing/filtering, clamping within `visibleFrame` so the search bar never shifts vertically.
- `PaletteModel` exposes `focusNonce` (incremented on every `reset()`) and a dedicated `SurfaceVisibility` toggled in `toggle()` / `hide()` so search re-focuses on every open and `working` status rings animate only while visible.
- `PaletteModel` tracks `selectedEntryID` across live `AgentStore` updates, preserving identity when rows reorder and clamping safely when rows disappear.

## Unified Entry Model & Ranked Search

- `PaletteModel.entries` combines:
  1. `>` prefix → Command Mode (matching `PaletteCommand` entries only).
  2. Non-empty search → HQ (if matching), status sections (`waiting`, `errored`, `working`, `idle`), `watched`, `external`, `elsewhere`, and a trailing `Quick Actions` section for matching commands.
  3. Empty search → HQ + status sections + `watched` + `external` + `elsewhere`; when the fleet is completely empty, displays quick actions so `⏎` launches a new session immediately.
- `AgentStore.searchScore(_:query:)` ranks exact/prefix matches on primary/session/paneID > substring on primary/session/paneID > substring on secondary/agent/project > subsequence fuzzy matches, preserving natural order on ties.
- Visual tokens align to `Theme.Palette.of(scheme)` with proper dark/light hairline borders, `⌘1`–`⌘9` keycaps, section counts, `waitingRowTint`, `errored`/`bg`/`detached`/`latest` badges, and dynamic bottom-bar shortcut hints.
