# Proposal: Switch Server on Web, macOS Menubar, and CLI (`switch-server-desktop`)

## Problem
Users running `gtmux` across multiple hosts (for example, a local MacBook plus a 24×7 Linux VPS such as `bwh`) can already switch servers in the iOS/iPad/Android app, but on desktop they must either remember separate browser URLs and re-pair per origin or SSH manually, and the macOS menu-bar popover can only inspect the local Mac. Meanwhile, `gtmux attach` already persists paired owner tokens in `~/.config/gtmux/remotes.json` (`0600`), yet neither `gtmux serve`, Web, nor the menu-bar app surfaces those paired servers.

## Solution (Phase 1 — Unified Single-Server Switcher)
Reuse `~/.config/gtmux/remotes.json` as the single source of truth for paired remote servers and introduce a consistent **Switch Server** experience across CLI, `gtmux serve`, Web, and macOS Menubar — staying **completely invisible** for single-machine users (0 saved remotes) and growing naturally once ≥1 remote server is added:

1. **Unified remote registry (`internal/connect/remotes.go` + `gtmux remotes` CLI)**:
   - Extend `remotes.json` entries (backward-compatible with legacy string tokens and `{token, alts}`) with stable `id` and display `name` (auto-populated from `POST /api/enroll`'s `serverName` when redeeming a pair link, or customizable via rename).
   - Add `gtmux remotes [list|add|remove|rename]` CLI subcommands; `gtmux attach` also persists `serverName` automatically on pairing.
2. **Owner-only server management & transparent reverse proxy (`internal/server/`)**:
   - `GET /api/remotes` (optional `?probe=1`), `POST /api/remotes` (redeem pair link / code / token), `DELETE /api/remotes?id=<id>`, `PATCH /api/remotes` (rename) — strictly owner-only (`403 Forbidden` for share guests) and never returning bearer tokens.
   - `/api/remote/<id>/*` — strictly owner-only reverse proxy forwarding `/api/*` (HTTP + SSE streaming) to the paired remote looked up exclusively from `remotes.json` (zero arbitrary-URL SSRF), replacing the caller's bearer token with the remote's owner token.
3. **Web Server Switcher (`internal/server/web/`)**:
   - Single-machine users see zero extra chrome; Connected Servers management lives cleanly inside Settings (`+ Add Server`, rename, remove).
   - Once ≥1 remote server is connected, a compact Server Switcher pill appears in the Web header (`This machine` ↔ remote servers) and `?server=<id>` deep-links directly to a remote server. Switching re-routes `api()` and SSE through `/api/remote/<id>` on the same local origin (zero CORS, zero re-pairing, full parity for Radar, Chat, Live Terminal, Workbench, Commands & Skills, Diff, Activity, HQ, and Usage).
4. **macOS Menubar Server Switcher (`macapp/`)**:
   - Pure consumer of local `gtmux serve` (`/api/remotes` and `/api/remote/<id>/api/agents`).
   - Invisible when 0 remotes are connected; when ≥1 remote exists, shows a compact server switcher bar at the top of the popover (`This Mac` | `<remote>`).
   - Honest remote actions: clicking a local session focuses the local terminal as before; clicking a remote session opens it directly in the local Web UI (`http://127.0.0.1:<port>/?server=<id>#pane=%N`) and offers a secondary `gtmux attach` terminal action. Local-only footer controls (`Pair`, `Preferences`, `Quit`) remain clearly scoped to This Mac.

## Surfaces
- **Terminal / CLI**: Adds `gtmux remotes list|add|remove|rename` (plus automatic `serverName` capture in `gtmux attach`), managing `~/.config/gtmux/remotes.json` (`0600`) without printing tokens.
- **macOS menu-bar**: Adds a single-server switcher bar (hidden when 0 remotes exist) consuming local serve's `/api/remotes` and `/api/remote/<id>/api/agents`, with honest remote click actions (Web view + `gtmux attach`) and a clearly Mac-scoped footer.
- **Phone**: No breaking change; keeps its existing native Switch Server model, which serves as the mental-model reference for Web and Menubar parity.
- **iPad**: No breaking change; keeps its existing native Switch Server model.
- **Web**: Adds Connected Servers management in Settings, a conditional header Server Switcher pill (hidden when 0 remotes exist), `?server=<id>` deep-link support, and same-origin proxying via `/api/remote/<id>` so all panels work seamlessly against remote servers.
