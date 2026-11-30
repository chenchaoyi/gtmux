## ADDED Requirements

### Requirement: iPad regular shell preserves navigation, non-overlapping chrome, responsive density, and keyboard control

On iPad regular canvases, `SplitShell` SHALL render its collapsed-sidebar toggle in-flow inside main-pane headers (`44×44`), select native sessions by `sameAgent`, and sync navigation across `compact ↔ regular` transitions. Modals SHALL stay centered and bounded, `PaneBrowserView` and `KnowledgeSheet` SHALL size columns by measured width, and hardware shortcuts (`⌘K`, `⌘⏎`, `Esc`, `⌘=`/`-`, `⌘⇧N`, `⌘,`) and pointer hover SHALL work consistently.

#### Scenario: Collapsed sidebar toggle sits in-flow and never overlaps HQ or Detail header controls

- **WHEN** the iPad sidebar is hidden while viewing HQ Console, HQ Overview, Detail, All panes, or an external conversation
- **THEN** the `44×44` show-sidebar button renders inside the view's header row rather than floating over the back button, avatar, or title

#### Scenario: Multitasking width transitions preserve the active session across compact and regular shells

- **WHEN** an iPad window resizes from `compact` to `regular` while on `Detail`, `HQ`, or `Panes`, or from `regular` to `compact` while a session is selected in `SplitShell`
- **THEN** the navigation stack transitions cleanly so the active session stays visible in `SplitShell` on `regular` and as a pushed screen on `compact`

#### Scenario: KnowledgeSheet on iPad allows returning from topics and highlights the active entry

- **WHEN** a user opens a topic in `KnowledgeSheet` on iPad and selects an entry
- **THEN** the left column retains its back button to the full index, shows the topic title, and marks the active entry row as selected

#### Scenario: Selecting a second native session in iPad SplitShell opens that exact session

- **WHEN** two or more native/desktop sessions with empty `pane_id` appear in the iPad sidebar and the user selects the second one
- **THEN** `SplitShell` resolves the live agent using `sameAgent` and displays the second session rather than jumping back to the first
