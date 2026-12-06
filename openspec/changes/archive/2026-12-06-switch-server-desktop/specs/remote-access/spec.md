## ADDED Requirements

### Requirement: Owner-managed remote server registry and CLI
The system SHALL persist paired remote server metadata (`id`, `name`, `url`, `alts`, and `0600`-protected owner `token`) in `~/.config/gtmux/remotes.json` while remaining backward-compatible with legacy bare-token and `{token, alts}` entries, and SHALL expose `gtmux remotes [list|add|remove|rename]` without ever printing bearer tokens to stdout.

#### Scenario: Pairing a remote server via CLI stores its server name and lists it without tokens
- **WHEN** an owner runs `gtmux remotes add <pair-link>` (or `gtmux attach <pair-link>`) against a host whose `POST /api/enroll` returns `serverName`
- **THEN** `remotes.json` records a stable `id`, `name`, `url`, and `0600` owner token, and `gtmux remotes list --json` returns the entry without the token field

#### Scenario: Legacy remotes.json entries remain readable and assignable
- **WHEN** `remotes.json` contains a pre-existing `"https://host.example": "tok"` entry without `id` or `name`
- **THEN** `ListRemotes` synthesizes a deterministic URL-safe `id` and readable fallback `name` without losing the stored token

### Requirement: Owner-only remote server management and transparent reverse proxy API
The server SHALL expose owner-only endpoints `GET /api/remotes`, `POST /api/remotes`, `PATCH /api/remotes`, `DELETE /api/remotes`, and `/api/remote/<id>/api/*` proxying HTTP and SSE requests to paired remotes looked up strictly from `remotes.json`.

#### Scenario: Share guest is denied remote server listing and proxying
- **WHEN** a share-link guest token calls `GET /api/remotes`, `POST /api/remotes`, or `GET /api/remote/bwh/api/agents`
- **THEN** the server responds with `403 Forbidden`

#### Scenario: Owner proxy injects remote bearer token and blocks SSRF or recursive proxying
- **WHEN** an owner requests `GET /api/remote/<id>/api/agents` for a known `<id>` in `remotes.json`
- **THEN** the server forwards the request to `<remote.URL>/api/agents` with `Authorization: Bearer <remote.Token>`, rejects unknown `<id>` with `404 Not Found`, and rejects recursive `/api/remote/<id>/api/remote/...` paths with `400 Bad Request`
