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
#### Scenario: User files remain after removal
- **WHEN** only unrelated files remain in the skill folder
- **THEN** report the folder as unmanaged, preserve it on repeat removal and decline to install over it
#### Scenario: Customized hook configuration
- **WHEN** refreshing or removing registered handlers
- **THEN** preserve compound commands, foreign handlers and group policy, and refuse to overwrite malformed binding lists
#### Scenario: Client removed but configuration retained
- **WHEN** an owned hook remains after the agent executable was removed
- **THEN** automatic removal includes that hook, preserves foreign content and skips unrelated configuration
#### Scenario: Separate decisions
- **WHEN** the user removes hooks and the menu-bar app together
- **THEN** the CLI, remote services, personal data and optional skill stay separate

### Requirement: Remote assistant grants
The optional MCP resource SHALL authorize each request independently, expose only granted tools and isolate relay identities without terminal control.
#### Scenario: A grant is withdrawn
- **WHEN** a client retries after its grant is removed
- **THEN** the next request is denied even on an existing transport
#### Scenario: A policy changes while the connector runs
- **WHEN** policy is unavailable, the pinned endpoint changes or no grants remain
- **THEN** do not forward tokens, recheck grants after any ongoing introspection, and advertise only scopes of the current valid policy
#### Scenario: A client shares several chats
- **WHEN** no trusted conversation identity is present
- **THEN** replies cannot be listed or read
#### Scenario: Independent clients retry
- **WHEN** two authorized clients submit the same external request ID
- **THEN** they use separate records and only an identical retry in the same context is idempotent

### Requirement: Native component review
Settings SHALL show managed components, require explicit selection and confirmation, and report residual items after removal.
#### Scenario: Ownership changes during review
- **WHEN** the inventory changes before confirmation is applied
- **THEN** no stale plan is executed and a new review is required
#### Scenario: An installation includes protected data
- **WHEN** an operator reviews removal
- **THEN** unowned skills, the running app, session history and paired devices remain outside the selection
