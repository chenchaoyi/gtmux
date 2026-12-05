# localhost-web-preview Specification

## Purpose

Allow paired owner devices to preview local HTTP development servers running on the host machine directly inside the gtmux mobile app when loopback URLs appear in conversation replies, over LAN or tunnel, without exposing gtmux credentials or opening the host to SSRF.

## Requirements

### Requirement: Owner-Only Loopback Preview Sessions
The HTTP server MUST provide `POST /api/preview/sessions` and `DELETE /api/preview/sessions` restricted strictly to owner/full-scope callers (`master` and paired `device`), and MUST reject guest callers, non-loopback targets, non-HTTP schemes, missing/invalid ports, and the server's own listening port(s).

#### Scenario: Guest caller is refused
- **WHEN** a guest share-link caller sends `POST /api/preview/sessions` with `{"url":"http://127.0.0.1:4321/"}`
- **THEN** the server responds with HTTP 403 Forbidden and creates no preview session

#### Scenario: Non-loopback or self-port target is refused
- **WHEN** an owner sends `POST /api/preview/sessions` targeting a non-loopback host (such as `http://192.168.1.5:3000/` or `http://169.254.169.254:80/`) or targeting `gtmux serve`'s own listening port
- **THEN** the server responds with HTTP 400 Bad Request and creates no preview session

#### Scenario: Unreachable local port reports structured failure
- **WHEN** an owner sends `POST /api/preview/sessions` targeting a loopback port where no server is listening
- **THEN** the server responds with HTTP 502 Bad Gateway and JSON body containing `"code":"unreachable"`

#### Scenario: Valid local server creates a preview session
- **WHEN** an owner sends `POST /api/preview/sessions` for a running loopback HTTP server `http://127.0.0.1:<port>/writing/post?draft=1`
- **THEN** the server responds with HTTP 200 OK containing a session `id`, normalized `target`, `path`, single-use `entry_url`, and `expires_at`

### Requirement: Isolated Reverse Proxy with Root-Relative Assets and WebSocket HMR
The HTTP server MUST exchange a single-use `entry_url` for an `HttpOnly` `gtmux_preview` session cookie and proxy subsequent preview requests — including root-relative asset paths, local API paths, redirects, and WebSocket upgrades — to the bound loopback server without forwarding gtmux credentials or falling through to gtmux's Web UI when expired.

#### Scenario: Entry token sets HttpOnly cookie and redirects once
- **WHEN** a client requests `GET /_gtmux/preview/enter/<token>`
- **THEN** the server sets an `HttpOnly; SameSite=Lax; Path=/` `gtmux_preview` cookie and returns HTTP 302 Found to the initial target path
- **AND** a second request to the same entry token is rejected with HTTP 410 Gone

#### Scenario: Root-relative assets, Host rewriting, and cookies work cleanly
- **WHEN** the preview client requests `/` and `/_astro/app.js` with `Cookie: gtmux_preview=<id>; app_sess=abc`
- **THEN** the server proxies both requests to the bound loopback port with `Host` rewritten to the loopback target, strips `gtmux_preview` while preserving `app_sess=abc`, and returns the upstream responses

#### Scenario: WebSocket upgrade is tunneled for HMR
- **WHEN** the preview client opens a WebSocket upgrade request carrying a valid `gtmux_preview` cookie
- **THEN** the server upgrades and bidirectionally tunnels the WebSocket connection to the bound loopback server

#### Scenario: Expired or deleted preview session does not fall through to gtmux Web UI
- **WHEN** a preview session is deleted via `DELETE /api/preview/sessions?id=<id>` or expires, and a client sends a request with that `gtmux_preview` cookie (and no gtmux Bearer token)
- **THEN** the server preserves the closed preview boundary (marking `gtmux_preview` as an expired sentinel rather than deleting it) and responds with HTTP 410 Gone instead of serving gtmux's Web UI

#### Scenario: Authenticated gtmux API requests are unaffected
- **WHEN** a request carries a valid gtmux `Authorization: Bearer` token
- **THEN** it is routed to gtmux's normal API handlers even if a `gtmux_preview` cookie is present

### Requirement: Chat Loopback URL Detection and Native Mobile Preview
The mobile app MUST detect explicit-port loopback HTTP URLs in Markdown links, inline code spans, and bare prose for owner connections and open them in an isolated native web preview viewer with navigation and viewport controls.

#### Scenario: Loopback URLs in links, inline code, and bare prose trigger preview for owners
- **WHEN** an owner views a chat message containing `[preview](http://127.0.0.1:4321/a)`, `` `http://localhost:5173/b` ``, or bare `http://[::1]:3000/c`
- **THEN** each loopback URL renders as a tappable preview link that invokes `openPreview` with the normalized URL instead of launching the device OS browser

#### Scenario: Non-loopback links and non-URL code spans are unchanged
- **WHEN** a chat message contains `https://example.com`, `` `npm run dev` ``, or `` `[literal](https://example.test)` ``
- **THEN** external links keep OS link behavior and non-URL code spans remain plain inline code

#### Scenario: Guest connections do not get localhost preview links
- **WHEN** a guest views a chat message containing a loopback URL
- **THEN** `openPreview` is not wired and localhost preview cannot be opened

### Requirement: Bilingual In-App Conversation Previews Guide
The repository MUST ship a paired English and Chinese scenario guide (`docs/guides/in-app-previews.md` and `docs/guides/in-app-previews.zh.md`) documenting gtmux's in-app conversation preview capabilities (both conversation documents and localhost web server live preview).

#### Scenario: Bilingual guide pair is present and complete
- **WHEN** a developer reads `docs/guides/in-app-previews.md` or `docs/guides/in-app-previews.zh.md`
- **THEN** both documents cover conversation document previews and localhost web server preview, including supported formats, workflow tips, and security boundaries

### Requirement: Path-Prefixed Tunnel Local Preview
The HTTP server and mobile native preview controllers MUST support localhost web server preview over path-prefixed shared tunnels (such as `https://tunnel.ccy.dev/p<port>`) with tenant-scoped cookie isolation and root-relative asset/navigation rewriting, while leaving dedicated-origin and LAN previews unchanged.

#### Scenario: Path-prefixed session scopes cookie and entry URL to base_path
- **WHEN** an owner sends `POST /api/preview/sessions` with `{"url":"http://127.0.0.1:4321/writing/post","base_path":"/p35047"}`
- **THEN** the server responds with `entry_url` starting with `/p35047/_gtmux/preview/enter/`
- **AND** redeeming the entry token sets `gtmux_preview` with `Path=/p35047` and redirects to `/p35047/writing/post`

#### Scenario: Proxied HTML, CSS, JS, and Location redirects preserve the tunnel base_path
- **WHEN** a path-prefixed preview session proxies HTML containing root-relative links, inline `<style>` `url(/...)` fonts, external CSS, ESM `import "/..."` modules, or a relative `Location: /login` redirect
- **THEN** root-relative URLs, inline CSS font URLs, ESM module specifiers, and relative redirects are rewritten to include `/p35047` without double-prefixing or mutating external/protocol-relative URLs
- **AND** the HTML includes the runtime shim prefixing root-relative `fetch`, `XMLHttpRequest`, `WebSocket`, and `history` paths

#### Scenario: Invalid base_path is rejected and expired tenant sessions never leak a root cookie
- **WHEN** an owner supplies a malformed `base_path` (such as `/p35047/../other` or `//evil`)
- **THEN** the server responds with HTTP 400 Bad Request
- **AND** when a path-prefixed preview session expires or is deleted, `410 Gone` responses scope any sentinel cookie to `/p35047` rather than `Path=/`

#### Scenario: Mobile client builds path-prefixed preview requests for shared tunnels
- **WHEN** `GtmuxClient.webPreviewRequest` is called on a client whose base URL is `https://tunnel.ccy.dev/p35047`
- **THEN** it returns a `WebPreviewRequest` carrying `basePath: "/p35047"`, `sessionURL: "https://tunnel.ccy.dev/p35047/api/preview/sessions"`, and `baseURL: "https://tunnel.ccy.dev/p35047"`
