# agent-connections Specification

## Purpose

Support local agent discovery, scoped HQ communication and inspectable, reversible integrations.

## Requirements

### Requirement: Local discovery
The CLI and local stdio tools SHALL expose HQ presence, caller capabilities and actionable next steps without returning transcripts, private paths or credentials.
#### Scenario: No caller
- **WHEN** the caller cannot be established
- **THEN** discovery remains usable and conversation tools refuse access

### Requirement: Reversible skill integration
The application SHALL offer explicit preview, install, inspection and removal of its embedded collaboration skill.
#### Scenario: User customization
- **WHEN** an unowned, modified or linked skill occupies the destination
- **THEN** installation and removal preserve it and report a conflict

### Requirement: Scoped coordination
HQ tools SHALL bind to the original caller and reuse the durable relay with idempotent request IDs.
#### Scenario: Replay
- **WHEN** the caller retries identical content with the same request ID
- **THEN** keep one request and do not repeat its wake
#### Scenario: Caller changes
- **WHEN** the executing conversation changes
- **THEN** reject scoped operations until a fresh connection

### Requirement: Component inspection
An uninstall preview SHALL show detected hook registrations, local app and service files, skill ownership and retained data without changing configuration or running agent executables.
#### Scenario: Client removed but configuration retained
- **WHEN** an owned hook remains after the agent executable was removed
- **THEN** automatic removal includes that hook, preserves foreign content and skips unrelated configuration
#### Scenario: Separate decisions
- **WHEN** the user removes hooks and the menu-bar app together
- **THEN** the CLI, remote services, personal data and optional skill stay separate
