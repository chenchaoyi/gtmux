# menu-bar-app (delta)

## ADDED Requirements

### Requirement: Native remote host management in Preferences

In `Preferences -> Remote & Sharing`, the macOS menu-bar app SHALL show a `Remote hosts`
section listing paired remote servers from local `gtmux serve` (`GET /api/remotes`) with
online indicators, confirmed removal (`DELETE /api/remotes`), and an `Add remote host…`
button opening `AddRemoteHostSheet`. All remote mutations SHALL go through local
`gtmux serve` without storing remote tokens in the app.

#### Scenario: Adding and removing a remote host through local serve

- **WHEN** the user opens `Add remote host…` in `Preferences -> Remote & Sharing` and
  submits a pasted pairing link (`#c=…` or `gtmux://`) or a host with a pairing code or
  bearer token
- **THEN** `AddRemoteHostSheet` hides the secret field for complete links, sends the
  matching `POST /api/remotes` payload with optional display name to local `gtmux serve`,
  and refreshes the remote hosts list on success

### Requirement: Contextual remote setup guide and aligned mobile pairing hint

`AddRemoteHostSheet` SHALL include contextual `macOS` and `Linux` setup instructions with
copyable commands, and `PairingCodeContent` SHALL update its mobile hint to
`Get Started → Pair via QR Code` / `开始连接 → 扫码配对` to match the progressive mobile
onboarding flow.

#### Scenario: Contextual OS instructions and updated mobile pairing hint

- **WHEN** the user toggles `macOS` or `Linux` in `AddRemoteHostSheet`
- **THEN** concise setup steps and 1-tap copyable commands appear for that platform
- **AND** `PairingCodeContent` displays `Get Started → Pair via QR Code` / `开始连接 → 扫码配对`
