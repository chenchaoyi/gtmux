## ADDED Requirements

### Requirement: Direct remote-link subcommand and service identity

The system SHALL register `remote-link` as the primary hidden Direct client subcommand while keeping `tunnel-client` as an alias. New Direct user-service installations SHALL write `com.gtmux.remotelink` invoking `remote-link --port <port>` and remove any stale `com.gtmux.tunnel` or legacy `com.gtmux.selftunnel` service. Mode switches, teardown, status, doctor, storage maintenance, and menu-bar detection SHALL recognize both labels.

#### Scenario: New Direct install writes com.gtmux.remotelink and cleans legacy agents

- **WHEN** the user installs the Direct background service while a legacy `com.gtmux.selftunnel` or Cloudflare `com.gtmux.tunnel` service file exists
- **THEN** `com.gtmux.remotelink` is written with `remote-link --port <port>`
- **AND** both `com.gtmux.tunnel` and legacy `com.gtmux.selftunnel` are stopped and removed

#### Scenario: Legacy tunnel-client subcommand and selftunnel service remain compatible

- **WHEN** an existing host invokes `gtmux tunnel-client --port <port>` or still has only `com.gtmux.selftunnel` installed
- **THEN** `tunnel-client` routes to the same Direct client handler as `remote-link`
- **AND** `tunnelBackend`, status/doctor checks, teardown (`--unservice` / LAN switch), storage maintenance, and menu-bar detection recognize the legacy service

### Requirement: Automatic Direct service migration during gtmux update

During `gtmux update`, the system SHALL migrate an installed or loaded legacy `com.gtmux.selftunnel` service to `com.gtmux.remotelink` using `remote-link --port <port>`, and refresh any `com.gtmux.remotelink` service still invoking `tunnel-client`. Migration SHALL preserve the configured port (falling back to `8765`), preserve a valid installed `gtmux` executable path, never start an inactive service, and leave no duplicate Direct service files.

#### Scenario: Active legacy selftunnel service migrates smoothly with port and binary preserved

- **WHEN** `gtmux update` runs on a host with an active `com.gtmux.selftunnel` service configured for a custom port and valid `gtmux` executable path
- **THEN** `com.gtmux.remotelink` is written with that executable path and `remote-link --port <port>`
- **AND** `com.gtmux.selftunnel` is unloaded and removed before `com.gtmux.remotelink` is loaded

#### Scenario: Inactive legacy selftunnel service migrates without starting

- **WHEN** `gtmux update` runs on a host whose `com.gtmux.selftunnel` service file exists on disk but is not loaded
- **THEN** `com.gtmux.remotelink` replaces `com.gtmux.selftunnel` on disk
- **AND** `com.gtmux.remotelink` is not started

#### Scenario: Current com.gtmux.remotelink service restarts in place

- **WHEN** `gtmux update` runs on a host whose `com.gtmux.remotelink` service already uses `remote-link` and is loaded
- **THEN** `com.gtmux.remotelink` is restarted without rewriting or removing unrelated services
