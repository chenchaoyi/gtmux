## MODIFIED Requirements

### Requirement: Native remote host management in Preferences

The macOS app SHALL offer Add Server in its menu even before the first pairing and in Preferences under Remote & Sharing alongside the remote host list, online status and confirmed removal. Both entries SHALL open the same link-first AddRemoteHostSheet. The opposite action SHALL explicitly allow devices to connect to this Mac. The pairing window SHALL label the copyable browser URL as a pairing link. All mutations SHALL use local gtmux serve without persisting remote secrets in the app.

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

### Requirement: Gear menu exposes frequent actions
The gear menu SHALL contain Open local workspace, Environment check, Settings, Add Server, Connect Devices to This Mac, Check for updates and Quit.
It SHALL NOT duplicate What's new or Environment check entries. Upgrade notes SHALL
remain automatically presented and manually accessible in Software update preferences;
post-update environment checks SHALL retain their existing flow.

#### Scenario: Open the gear menu
- **WHEN** a user opens the menu
- **THEN** the existing workspace, environment and settings actions remain available and the two directions of pairing are separate
