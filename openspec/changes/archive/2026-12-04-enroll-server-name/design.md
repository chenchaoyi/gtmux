## Context

When pairing over a Direct tunnel (`https://tunnel.ccy.dev/p59948`), v2 QRs and `#c=<code>` / `#code=<code>` links carry no `name` field. `mobileapp/src/pairing/qr.ts` falls back to `labelFromUrl`, naming every Direct server `"tunnel"`. Meanwhile `gtmux tunnel --backend self --name bwh` starts an embedded `gtmux serve` without passing `name`, and `POST /api/enroll` only returns `{token, deviceId, scope}`.

## Decisions

1. **Expose `serverName` only after valid `POST /api/enroll` redemption**: Public `GET /api/health` keeps returning only `{status, service, boot}` so unauthenticated probes learn no host label. Only a caller redeeming a valid one-time enroll or share code receives optional `serverName`.
2. **Distinguish explicit `--name` from default hostname**: Track whether `--name` was explicitly supplied in `cmdTunnel` / `cmdServe`. `serverDisplayName(explicit)` prefers trimmed `explicit`, then `hostinfo.ComputerName`, then short `os.Hostname()` (stripping `.local` and `.localdomain`), then `"Server"`.
3. **Preserve phone-local custom aliases**: `upsertServer` already keeps `prior.name` whenever `prior.macName` is set by `renameServer` and updates `macName` to the server's latest reported name. Passing `serverName || result.name` from `enrollAndSave` and `redeemShareCodeAndSave` gives fresh pairings the real server name without overwriting custom renames.
4. **Harden mobile test determinism**: Cancel `DiagBuffer.saveTimer` inside `DiagBuffer.clear()` so delayed `'gtmux.diag.v1'` persistence cannot race with `AsyncStorage` assertions after test teardown, and extend Android cold-boot chat wait in `18-image-native-zoom-and-back` to 30s.
