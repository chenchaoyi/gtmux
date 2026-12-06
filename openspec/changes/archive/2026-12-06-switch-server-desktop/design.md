# Design: Switch Server on Web, macOS Menubar, and CLI

## Architecture & Data Flow
1. **Single credential store (`~/.config/gtmux/remotes.json`, `0600`)**:
   - `internal/connect/remotes.go` extends `Remote` with `ID` (URL-safe slug like `bwh`, disambiguated deterministically on collision) and `Name` (display name from `POST /api/enroll` `serverName` or user rename).
   - Legacy formats (`"token"` string or `{"token": "...", "alts": [...]}`) load seamlessly and synthesize a stable slug `ID` from the hostname/path when absent.
   - Tokens NEVER leave Go core in API responses (`GET /api/remotes`, `POST /api/remotes`, `PATCH /api/remotes`) or CLI stdout (`gtmux remotes list`).

2. **Owner-only API & SSRF-safe reverse proxy (`internal/server/remotes.go`)**:
   - Every `/api/remotes` and `/api/remote/<id>/*` route is gated by `accessOwner` (share guests receive `403 Forbidden`) and registered in `access_coverage_test.go`.
   - `/api/remote/<id>/<rest>`:
     - Only accepts `<id>` matching a persisted entry in `remotes.json` — never accepts caller-supplied hostnames or URLs.
     - Only forwards paths under `/api/` (rejecting arbitrary non-API paths with `404`) and blocks recursive proxying (`/api/remote/` and `/api/remotes` return `400 Bad Request`).
     - Strips inbound `Authorization` and `Cookie`, injects `Authorization: Bearer <remote.Token>`, forwards `Accept`, `Content-Type`, `If-None-Match`, `Last-Event-ID`, and `X-Gtmux-*` headers, and uses `httputil.ReverseProxy` with `FlushInterval: -1` so SSE (`/api/stream`) flushes immediately without buffering.
     - On connection error to a remote with recorded `Alts`, optionally attempts `connect.FindMoved` recovery or returns `502 Bad Gateway` with a clean JSON error body.

3. **Web Frontend (`internal/server/web/app.js`, `style.css`)**:
   - `ACTIVE_REMOTE` (`{id, name}` or `null` for Local) initialized from URL query `?server=<id>` (or localStorage if present and valid in `/api/remotes`, falling back to Local if removed).
   - `apiPath(path)` rewrites `/api/...` → `/api/remote/<id>/api/...` when `ACTIVE_REMOTE` is active, EXCEPT for local-only control endpoints (`/api/remotes`, `/api/enroll`, `/api/share` when managing local pairing) which explicitly bypass the remote prefix.
   - Switching server resets pane selection, closes and reopens SSE (`/api/stream`), clears per-server chat/catalog caches, updates URL `?server=<id>` via `history.replaceState`, and immediately refreshes radar (`agents`, `panes`, `share`).
   - Header displays a compact server pill ONLY when `REMOTES.length > 0` (zero visual clutter for single-machine users); Settings includes an owner-only **Connected servers / 连接其他机器** section with `+ Connect server` (paste pair link or URL+code), rename, and remove.

4. **macOS Menubar (`macapp/Sources/GtmuxBar/`)**:
   - `RemoteServersStore` fetches `/api/remotes?probe=1` from local `gtmux serve` (using the existing authenticated loopback bearer token; no new credentials in Swift) and publishes `remotes: [RemoteServerSummary]` + `selectedID: String?` (`nil` = This Mac).
   - `AgentStore` polls `/api/agents` when `selectedID == nil`, and `/api/remote/<id>/api/agents` when a remote server is selected (clearing stale agents and showing a clean unreachable/retry notice if the remote is offline).
   - `MenuView` renders a compact server switcher pill strip inside the measured chrome header ONLY when `!remoteServers.remotes.isEmpty`, and updates row click dispatch: local rows focus the local terminal; remote rows open the local Web UI directly to `http://127.0.0.1:<port>/?server=<id>#pane=<paneID>` (plus a secondary action to launch `gtmux attach <url> <paneID>` in the local terminal).
   - Footer remains explicitly scoped to This Mac so users never confuse local machine settings/pairing with remote server views.
