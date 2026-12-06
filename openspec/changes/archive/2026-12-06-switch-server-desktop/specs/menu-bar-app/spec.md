## ADDED Requirements

### Requirement: Conditional macOS Menubar server switcher with honest remote actions
The macOS menu-bar popover SHALL hide its server switcher when no remote servers are paired, SHALL display a compact server switcher bar once at least one remote server is paired via local `gtmux serve`, SHALL poll the selected remote's agents through `/api/remote/<id>/api/agents`, and SHALL handle remote session clicks honestly by opening the local Web view targeting that remote server and pane while keeping local-only footer controls scoped to This Mac.

#### Scenario: Menubar hides server switcher on single-machine setups
- **WHEN** `/api/remotes` reports zero connected remote servers
- **THEN** `MenuView` renders no server switcher bar and behaves identically to single-host mode

#### Scenario: Selecting a remote server in Menubar loads remote agents and routes clicks to Web or gtmux attach
- **WHEN** the user switches the Menubar server bar from This Mac to a paired remote (`bwh`)
- **THEN** `AgentStore` fetches agents from `/api/remote/bwh/api/agents`, shows a clear offline message if unreachable, and clicking a remote session opens `/?server=bwh#pane=<paneID>` in the browser instead of attempting a local terminal focus
