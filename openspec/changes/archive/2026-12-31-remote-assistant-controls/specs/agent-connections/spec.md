## ADDED Requirements

### Requirement: Remote assistant grants
The optional MCP resource SHALL authorize each request independently, expose only granted tools and isolate relay identities without terminal control.
#### Scenario: A grant is withdrawn
- **WHEN** a client retries after its grant is removed
- **THEN** the next request is denied even on an existing transport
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
