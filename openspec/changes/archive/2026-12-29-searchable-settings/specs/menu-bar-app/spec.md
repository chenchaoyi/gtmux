## ADDED Requirements
### Requirement: Searchable settings navigation
Settings SHALL provide local search across visible categories and setting names and use sidebar navigation where space allows. Existing routes and access restrictions SHALL be preserved.

#### Scenario: Locate a setting
- **WHEN** a person enters a setting name
- **THEN** show matching groups and their controls or a clear empty state and a way to restore navigation

#### Scenario: Adapt to the available window
- **WHEN** settings opens or the usable space changes
- **THEN** the active detail remains readable and controls remain accessible without horizontal scrolling

## MODIFIED Requirements
### Requirement: macOS Settings uses tabbed navigation, refreshes on reopen, supports standard shortcuts, and surfaces toggle errors
The macOS menu-bar Settings window SHALL be titled `gtmux Settings` / `gtmux 设置` (updating live when Language changes), organize sections as searchable sidebar tabs with direct entries for servers, devices and sharing, refresh all backing stores on every window reopen, support standard `⌘W` and `⌘,` shortcuts, and surface inline errors or system-approval guidance when stateful toggles fail.

#### Scenario: Reopening the retained Settings window refreshes backing state
- **WHEN** the Settings window is closed and reopened via `PreferencesController.show`
- **THEN** the refresh trigger increments so remote access, paired devices, sharing, server mode, notifications, diagnostics, and launch-at-login status re-sync with live system state

### Requirement: Native remote host management in Preferences

The macOS app SHALL offer Add Server in its menu even before the first pairing and in Preferences under Remote servers alongside the remote host list, online status and confirmed removal. Both entries SHALL open the same link-first AddRemoteHostSheet. The opposite action SHALL explicitly allow devices to connect to this Mac. The pairing window SHALL label the copyable browser URL as a pairing link. All mutations SHALL use local gtmux serve without persisting remote secrets in the app.

#### Scenario: Add a server with a trusted link

- **WHEN** a user pastes an owner pairing link
- **THEN** show its destination without credentials and require confirmation before POST /api/remotes
- **AND** allow viewing sessions or finishing without changing selection after success

#### Scenario: Manual setup and recovery

- **WHEN** the user needs a manual connection
- **THEN** provide address, pairing code or token and an optional name without requiring them for a complete link
- **AND** reject guest links, offer a way to open an existing server without redeeming another code and allow explicit re-pairing
- **AND** give actionable localized recovery for invalid codes or failed connections without reflecting secrets

#### Scenario: Adding and removing a remote host through local serve

- **WHEN** the user adds a host in Preferences and later confirms removal
- **THEN** use DELETE /api/remotes and refresh the list
