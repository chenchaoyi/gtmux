## ADDED Requirements

### Requirement: Consistent Mobile display persistence, external header controls, and scoped history clear

Mobile `DetailScreen` SHALL persist terminal line-wrap layout (`fit` vs `original`) across sessions, adapt fullscreen Chat controls to the active light/dark palette, align iPad Chat `JumpToBottom` with the reading column, and expose Diff for non-native tmux panes even on detached HEAD. `DesktopConversationView` SHALL expose `SessionDisplayMenu` and fullscreen toggle, and `HistoryModal` clear SHALL distinguish current-session clear from clearing all projects.

#### Scenario: Terminal layout persists and external conversations offer display settings

- **WHEN** a user switches terminal layout to Original width and reopens a pane, or opens a readable external conversation
- **THEN** the saved terminal layout is restored and `DesktopConversationView` provides the display size menu and fullscreen control

#### Scenario: Scoped input history clear avoids silent cross-project wipe

- **WHEN** a user taps Clear inside `HistoryModal`
- **THEN** the confirmation explicitly separates clearing the current session scope from clearing all projects
