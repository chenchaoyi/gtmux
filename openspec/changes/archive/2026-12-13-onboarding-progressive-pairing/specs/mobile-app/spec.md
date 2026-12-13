# mobile-app (delta)

## ADDED Requirements

### Requirement: First-run Welcome Hero and returning Add Server entry

On first run (zero saved servers), the mobile app SHALL present a focused Welcome Hero
with a `Get Started` action, a discoverable `View demo` / `查看演示` button when demo
mode is offered, and quick Language/Appearance controls. Returning users opening "Add a
server" when servers are already saved SHALL land directly on `Connect to Host` (`choose`).

#### Scenario: First-run Welcome Hero vs returning Add Server

- **WHEN** pairing opens with zero saved servers
- **THEN** the app shows the Welcome Hero with `Get Started`, `View demo` / `查看演示`,
  and quick Language/Appearance controls
- **AND** when a returning user with saved servers opens "Add a server", the sheet starts
  directly at `Connect to Host` (`choose`)

### Requirement: Responsive progressive pairing sheet and Back unwinding

Steps `choose`, `qr`, and `manual` SHALL render in a bottom-docked rounded sheet on
portrait phones and a centered floating rounded card on iPad, wide, or compact landscape
viewports, using vector stroke icons (`>= 16px`). Back navigation and Android hardware
Back SHALL unwind an open setup guide first, then `qr`/`manual` to `choose`, then
`choose` to `welcome` (first run) or dismiss the modal.

#### Scenario: Progressive navigation and Back unwinding

- **WHEN** the user opens `qr` or `manual` from `choose` and expands the setup guide
- **THEN** pressing Back or Android hardware Back first collapses the guide, then returns
  to `choose`, then returns to `welcome` (first run) or closes the modal (returning)

### Requirement: Embedded QR scanner and contextual OS setup guide

The QR step SHALL embed a rounded camera viewfinder directly inside the sheet (offering
inline Settings and manual-entry recovery if camera access is denied) above a contextual
`Instructions for [macOS] [Linux]` setup guide whose expanded cards provide copyable
commands with copied feedback.

#### Scenario: Embedded QR scanner and contextual OS setup guide

- **WHEN** the user chooses `Pair via QR Code` and toggles `macOS` or `Linux`
- **THEN** the sheet renders the embedded rounded viewfinder and expands concise setup
  steps with 1-tap copyable commands and copied feedback

### Requirement: Smart manual host entry with pasted-link detection

The manual entry step SHALL auto-detect complete pasted owner pairing links and guest
share links, displaying a detected badge and hiding the Token input while a complete link
is present. It SHALL accept an optional custom display name, preserve field-specific empty
validation without network calls, and retain Keychain retry safety without re-redeeming
spent single-use codes.

#### Scenario: Smart manual entry with pasted link and optional custom name

- **WHEN** the user pastes a complete owner pairing link (`#c=…`) or guest share link
  (`#code=…`) into Server Address
- **THEN** the form shows a link-detected indicator, hides the separate Token field, and
  saves the optional custom display name when provided
- **AND** empty required fields still report field validation without contacting the
  network, and a Keychain save failure after redeeming a code offers `Retry saving`
