## ADDED Requirements

### Requirement: Enrollment returns optional server display name

`gtmux serve` SHALL accept an optional `--name NAME` override (and `gtmux tunnel --name NAME` SHALL forward an explicit name to its embedded or managed `serve`), resolving `serverName` from `--name`, OS computer name, or short hostname (`.local` and `.localdomain` stripped). `POST /api/enroll` SHALL include non-empty `serverName` in `200` redemption responses while keeping unauthenticated `GET /api/health` unchanged.

#### Scenario: Redeem code on a named Direct server

- **WHEN** a device redeems a valid owner or share code via `POST /api/enroll` against a server started with `--name bwh`
- **THEN** the `200` response includes `"serverName": "bwh"` alongside `{token, deviceId, scope}`, invalid codes still return `401` without `serverName`, and `GET /api/health` returns only `{status, service, boot}`
