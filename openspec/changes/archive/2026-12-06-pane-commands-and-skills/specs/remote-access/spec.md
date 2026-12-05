## ADDED Requirements

### Requirement: Per-pane command and skill discovery endpoint
The server SHALL expose `GET /api/pane/commands?id=%N` gated by pane read access, returning the pane's normalized agent key, working directory, built-in/TUI/custom commands, and `SKILL.md` skills with language-agnostic slugs, descriptions, argument hints, and confirmation metadata.

#### Scenario: Discovering project and user skills with project precedence
- **WHEN** a pane's working directory and user home both define a `SKILL.md` with the same slug
- **THEN** `GET /api/pane/commands` returns the project skill entry once with `source: "project"` and omits the shadowed user copy

#### Scenario: Share guest without pane read scope is denied
- **WHEN** a share-link guest requests `GET /api/pane/commands` for an unshared pane
- **THEN** the server responds with `403 Forbidden`

### Requirement: Dedicated command execution and slash-command routing
The server SHALL expose `POST /api/command` gated by pane input access and support an optional `mode` field on `POST /api/send`, routing explicit commands, Terminal-mode single-line slash commands, and bare single-line control slash commands (`/exit`, `/clear`, `/new`, `/compact`) through TUI keystroke submission rather than native user-prompt wrappers or bracketed paste.

#### Scenario: Executing /exit via command endpoint or bare slash input
- **WHEN** an authorized client sends `/exit` via `POST /api/command` or as a bare single-line input in Chat or Terminal mode
- **THEN** the server routes it via keystroke command execution instead of wrapping it as an ordinary agent prompt

#### Scenario: Multi-skill invocation adapts syntax to the target agent
- **WHEN** a client sends selected skill slugs with a user prompt to `POST /api/command` with `kind: "skill"`
- **THEN** the server formats `$slug` prefixes for Codex panes and `/slug` prefixes for other agents before delivering the turn
