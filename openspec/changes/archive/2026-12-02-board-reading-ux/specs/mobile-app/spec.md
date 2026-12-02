## ADDED Requirements

### Requirement: Mobile Situation Board Search, Live Pane Jump, Refresh, and Reading Layout
The mobile `BoardSheet` MUST support in-board search across decisions, sections, and `###` entries; one-tap jumping to live panes referenced on the board; pull-to-refresh; safe-area and centered wide-canvas layout with Escape dismissal; sub-entry counts with section expand/collapse controls; and readable accent links wired for document and localhost previews.

#### Scenario: Searching filters decisions, sections, and entries while preserving prior open state
- **WHEN** the user types a search query into `hq-board-search`
- **THEN** only matching decision items, sections, and `###` entries are shown and auto-expanded
- **AND** clearing the query restores the full board with the user's previous expansion state intact

#### Scenario: Live panes referenced on the board offer one-tap session jumping
- **WHEN** `BoardSheet` receives `agents` and `onOpenPane` and the board mentions live panes such as `%12` or `%7`
- **THEN** live pane chips appear sorted with `waiting` panes first, and tapping a chip or the `"Open %N ›"` button inside an expanded table row invokes `onOpenPane` with that pane ID

#### Scenario: Multi-entry section offers expand-all and collapse-all controls without bloating initial render
- **WHEN** the user opens a section containing multiple `###` entries
- **THEN** entries start collapsed with countable badges, and an inline Expand all / Collapse all toggle expands or collapses all entries in that section

#### Scenario: Board links use high-contrast reading link color and support file/localhost previews
- **WHEN** `BoardSheet` renders Markdown links or loopback URLs with `openFile` / `openPreview` provided
- **THEN** links render in the theme's reading link color and invoke the corresponding preview handler on press
