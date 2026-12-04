## ADDED Requirements

### Requirement: macOS Settings uses tabbed navigation, refreshes on reopen, supports standard shortcuts, and surfaces toggle errors
The macOS menu-bar Settings window SHALL be titled `gtmux Settings` / `gtmux 设置` (updating live when Language changes), organize sections into clear tabs (`General`, `Remote & Sharing`, `Notifications`, `Diagnostics`), refresh all backing stores on every window reopen, support standard `⌘W` and `⌘,` shortcuts, and surface inline errors or system-approval guidance when stateful toggles fail.

#### Scenario: Reopening the retained Settings window refreshes backing state
- **WHEN** the Settings window is closed and reopened via `PreferencesController.show`
- **THEN** the refresh trigger increments so remote access, paired devices, sharing, server mode, notifications, diagnostics, and launch-at-login status re-sync with live system state
