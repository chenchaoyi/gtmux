## ADDED Requirements

### Requirement: Theme-consistent Mobile DiffModal and Trace Jump-to-Chat

Mobile `DiffModal` SHALL adapt all surfaces, cards, hunks, and syntax highlighting to the active light/dark palette, support selectable code rows, Expand/Collapse all, manual refresh, and persisted wrap preference. Mobile `TraceModal` SHALL render the shared overview minimap bar, separate record-type and session filter sections, use theme-contrast Markdown links and document-preview appearance, and provide a Jump-to-Chat action that scrolls `ChatView` to that turn.

#### Scenario: Light-mode DiffModal supports selection, expand-all, refresh, and persisted wrap

- **WHEN** a user opens `DiffModal` in light mode
- **THEN** its body, summary bar, file cards, and syntax colors use light surfaces with selectable code lines
- **AND** toggling Wrap persists across modal reopens, and Expand/Collapse all and Refresh controls work in place

#### Scenario: Mobile TraceModal overview and Jump-to-Chat

- **WHEN** a user opens `TraceModal` on a session with recorded turns and selects a record
- **THEN** the overview minimap renders above the timeline, Kind and Session filters appear in separate sections, and activating `Jump to chat` closes Trace and scrolls `ChatView` to that turn
