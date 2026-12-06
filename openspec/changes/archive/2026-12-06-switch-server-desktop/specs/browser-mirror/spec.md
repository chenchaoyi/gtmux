## ADDED Requirements

### Requirement: Same-origin Web server switcher and Connected Servers management
The Web client SHALL stay visually unchanged when no remote servers are paired, SHALL provide owner-only Connected Servers management (`add`, `rename`, `remove`) inside Settings, and SHALL display a header Server Switcher pill once at least one remote server is connected so users can switch between the local host and any paired remote over `/api/remote/<id>` without changing browser origin or re-pairing.

#### Scenario: Single-machine Web view shows no server switcher pill
- **WHEN** an owner opens the Web client on a host with zero paired remote servers
- **THEN** the header omits the server switcher pill while Settings still provides a `Connect server` action to pair a remote host

#### Scenario: Switching Web to a paired remote routes API calls and SSE through /api/remote/<id>
- **WHEN** an owner selects a paired remote server (`bwh`) from the header Server Switcher (or opens `/?server=bwh`)
- **THEN** the Web client routes `/api/agents`, `/api/panes`, `/api/stream`, and pane actions through `/api/remote/bwh/api/...`, clears previous host pane state, and allows switching back to the local host cleanly
