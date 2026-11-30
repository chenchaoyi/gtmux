## ADDED Requirements

### Requirement: Live View expands immediately with tail-first scrollback and isolated chat renders

Expanding Live View in `ChatView` SHALL render only a bounded tail window (at most 64 lines initially) on the opening frame and expand older scrollback lines on demand when scrolling upward, while isolating Live View state and 1.5s pane updates from reconciling the conversation turns tree.

#### Scenario: Expanding Live View mounts only the initial tail window and loads older lines on demand

- **WHEN** a user expands Live View on a pane holding 600 lines of terminal scrollback
- **THEN** the initial expanded render mounts only the trailing 64-line window (2 chunks) instead of all 600 lines, and loading earlier output expands upward without losing scroll position

#### Scenario: Toggling Live View or updating live pane lines does not re-render conversation turns

- **WHEN** Live View is toggled open or new terminal output arrives while viewing a multi-turn conversation
- **THEN** the memoized conversation turns body does not re-render due to live pane line changes alone
