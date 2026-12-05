# Change: Return server display name on enrollment for Direct and v2 pairings

## Why

Compact v2 pairing QRs and browser pair/share URLs (`https://tunnel.ccy.dev/p59948/#c=<code>`) omit `name` to stay small, so the mobile app falls back to `labelFromUrl(url)` and extracts `"tunnel"` from `tunnel.ccy.dev` even when the server was started with `--name bwh` or has a friendly host name. Returning an optional `serverName` from `POST /api/enroll` upon valid code redemption gives every pairing medium the server's real display name while keeping v2 QRs compact and `GET /api/health` unchanged.

## What Changes

- Accept optional `--name NAME` on `gtmux serve`, forward explicit `--name` from `gtmux tunnel` into embedded/service `serve`, and strip `.localdomain` as well as `.local` in `serverDisplayName`.
- Include optional `serverName` in `POST /api/enroll` `200` responses after a valid enroll or share code is redeemed (leaving unauthenticated `GET /api/health` unchanged).
- Consume `serverName` in mobile `enrollRedeem`, `enrollAndSave`, and `redeemShareCodeAndSave` while preserving existing user-set custom server aliases on re-pairing, plus harden `DiagBuffer.clear()` timer teardown and Android cold-boot wait.

## Surfaces

- **Terminal / CLI**: `gtmux serve` accepts `--name NAME` and `gtmux tunnel --name NAME` passes explicit names to `serve`.
- **macOS menu-bar app**: Unaffected (reads local `serve` directly).
- **Phone**: Direct and v2 QR/link pairings default to the server's real name (e.g. `bwh`) instead of `tunnel`, preserving user renames.
- **iPad**: Same shared pairing store behavior in split/regular server lists.
- **Web**: Unaffected (`POST /api/enroll` field is additive; browser view uses single-origin tab title).
