## ADDED Requirements

### Requirement: Mac Command Palette provides IME-safe keyboard routing and top-anchored pointer-display layout
`CommandPaletteController` and `CommandPaletteView` SHALL pass keys through during IME composition, support `Ctrl+N`/`Ctrl+P`, clear a non-empty query on first `Escape`, re-focus search on every open, and keep selection stable across refreshes. Plain `1–9` replies SHALL fire only for loaded waiting options when empty. The panel SHALL open on the pointer display, anchor its top edge while resizing, and own its `SurfaceVisibility`.

#### Scenario: User types CJK with IME and filters agents on a secondary display
- **WHEN** the user opens `⌘⌥G` on a secondary display, composes Chinese text with an IME, filters to one result, and presses `Escape` twice
- **THEN** IME keys pass through without jumping or closing, the panel stays top-anchored on the pointer display, the first `Escape` clears the query, and the second `Escape` hides the panel

### Requirement: Mac Command Palette covers HQ, watched/external sessions, row modifiers, and quick commands
`CommandPaletteView` and `PaletteModel` SHALL surface HQ, watched panes, external/native sessions, and built-in quick commands (`>` mode, keyword search, and empty-fleet fallback) with relevance-ranked search. Rows SHALL show `waitingRowTint`, `errored`, `bg`, `detached`, `latest`, section counts, `⌘1–9` keycaps, calibrated light/dark borders, `⌘⏎` secondary open, and safe `⌘C` pane copy.

#### Scenario: User accesses HQ, watched/external sessions, and quick commands from Command Palette
- **WHEN** the user searches `hq`, an external/watched session, or a quick command (or prefixes with `>`) in `⌘⌥G`
- **THEN** matching sessions and quick actions appear ranked by relevance, `⏎` runs the primary action, `⌘⏎` opens HQ Workspace or the desktop conversation reader when applicable, and `⌘C` with no text selection copies the selected pane identifier
