## ADDED Requirements

### Requirement: Mobile Settings cards respect safe-area insets and surface Live Activity and system notification guidance
Phone and iPad Settings screens SHALL inset grouped cards horizontally, honor bottom and horizontal safe areas, remove dangling dividers on trailing rows, theme switches consistently, and expose iOS Live Activity status or Android notification-settings deep-linking alongside a clear warning when both notification alert kinds are disabled while master push is enabled.

#### Scenario: Android denied notification permission provides system-settings escape hatch
- **WHEN** Android reports `permission-denied` for push notifications in `SettingsScreen`
- **THEN** tapping the system-settings action calls `Linking.openSettings()` so the user can grant notification permission directly

#### Scenario: Master push enabled with both alert kinds disabled warns the user
- **WHEN** `pushEnabled` is true and both `pushKinds.waiting` and `pushKinds.done` are false
- **THEN** `SettingsScreen` displays an explicit warning subtitle explaining that notifications and Live Activity are paused
