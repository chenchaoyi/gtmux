## ADDED Requirements

### Requirement: All Panes browser provides scannable hierarchy, vector fold controls, and quick filters
The Web All Panes browser SHALL render session group headers with accessible vector SVG fold chevrons (`>= 14px`), opaque sticky backgrounds, visible row dividers, hover/focus affordances, a bounded desktop reading measure (`max-width: 960px`), and quick filter pills (`All`, `Agents`, `Shell`, and `Needs attention` when applicable) that compose with search.

#### Scenario: Collapsing and expanding a session uses an SVG chevron and preserves sticky boundaries
- **WHEN** the user views the All Panes browser on desktop or mobile
- **THEN** each session header displays an SVG fold icon (never a bare `▸`/`▾` character), a bottom divider, an opaque sticky background, and a hover highlight
- **AND** wide viewports keep session titles and status rollups within a centered reading column

#### Scenario: Filtering All Panes by category composes with search
- **WHEN** the user selects `Agents`, `Shell`, or `Needs attention` in the All Panes filter bar
- **THEN** only matching panes and their containing sessions remain visible alongside any active search query, and switching back to `All` restores the complete inventory

### Requirement: Tabbed dialogs maintain symmetric vertical breathing room and prevent card clipping
Tabbed browser dialogs such as HQ Hub SHALL apply symmetric top and bottom padding around tab bars below header dividers and wrap diagnostic KPI grids cleanly without right-edge overflow.

#### Scenario: HQ Hub tabs sit centered between dividers
- **WHEN** HQ Hub is opened on desktop or mobile
- **THEN** `.hq-hub-tabs` applies equal non-zero top and bottom padding between the header border and tab-bar border, and Machine KPI cards stay contained within the dialog body width
