## ADDED Requirements

### Requirement: Surfaced share errors, distinct errored Command Palette group, and minimum symbol size

The macOS menu-bar app SHALL surface localized `ShareStore.lastError` in `NewShareSheet` and `PreferencesView`, distinguish errored idle sessions from normal idle sessions in `CommandPaletteView` with unique IDs and amber `ERRORED` / `出错` styling, resolve prompt avatars from the sender's agent family name, enforce ≥12pt SF Symbols on single-line modifiers, and label `session` quotas as `5h limit` / `5 小时额度`.

#### Scenario: Command Palette lists both an errored session and an idle session

- **WHEN** the user opens Command Palette while at least one session is in an errored idle state and another is normally idle
- **THEN** the two groups carry distinct SwiftUI identifiers and the errored group header renders as `ERRORED` / `出错` in the errored status color
