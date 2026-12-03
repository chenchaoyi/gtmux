## ADDED Requirements

### Requirement: Mobile pairing adopts server-reported display name while preserving local aliases

When redeeming a v2 pairing QR, pair URL, or share code via `POST /api/enroll`, the mobile app SHALL use a non-empty `serverName` from the enrollment response as the server's default display name (falling back to any QR `name` or URL host label on older servers) while preserving any custom local alias previously set by the user on that phone.

#### Scenario: Direct pairing adopts serverName instead of tunnel host label

- **WHEN** the user scans a Direct v2 pairing QR or opens `https://tunnel.ccy.dev/p59948/#c=<code>` for a server reporting `serverName: "bwh"`
- **THEN** the newly saved server displays `"bwh"` rather than `"tunnel"`, and re-pairing an already renamed server keeps the user's custom local alias while updating its underlying `macName`
