## ADDED Requirements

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
