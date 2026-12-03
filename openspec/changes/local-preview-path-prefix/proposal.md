# Proposal: Path-Prefixed Tunnel Support for Local Web Preview

## Why
Self-hosted multi-tenant gtmux tunnels route each Mac under a path prefix on a shared domain (e.g. `https://tunnel.ccy.dev/p35047`). The initial localhost web preview release blocked any non-root base URL with `unsupported_route` because the preview cookie used `Path=/` and root-relative dev-server assets (`/@vite/client`, `/node_modules/...`, `/favicon.svg`) resolved against the root origin without the `/p<port>` prefix. Supporting path-prefixed tunnels directly — with tenant-scoped cookie isolation and prefix-aware proxy rewriting — unlocks live localhost dev-server preview for every remote self-tunnel user without changing Caddy or VPS topology.

## What Changes
- **Go Server (`internal/server/preview.go`, `internal/server/preview_rewrite.go`)**:
  - Accept optional validated `base_path` on `POST /api/preview/sessions` (empty for LAN / dedicated origins, e.g. `/p35047` for shared path-prefixed tunnels).
  - Scope `gtmux_preview` cookies strictly to `Path=<base_path>` (or `/` when empty) and prefix `entry_url`, entry redirect, and relative `Location` redirects with `base_path`.
  - Preserve tenant cookie boundaries on session expiry/deletion by scoping sentinel cookies to the session's `base_path` instead of leaking a root `Path=/` cookie across tenants.
  - When `base_path != ""`, strip `base_path` from upstream `Referer` and rewrite proxied HTML (`href`/`src`/`action`/`poster`/`data`/`srcset` + inline `<style>`), CSS (`url(/...)`, `@import`), and JS ESM (`from "/..."`, `import "/..."`, `import("/...")`) root-relative URLs to include `base_path`, plus inject a minimal `<head>` runtime shim for `fetch`, `XMLHttpRequest`, `WebSocket`, and `history.pushState`/`replaceState`. Zero rewriting runs when `base_path == ""`.
- **Mobile Client (`mobileapp/src/api/client.ts`, `mobileapp/src/preview/nativeWebPreview.ts`)**:
  - Allow path-prefixed server base URLs in `GtmuxClient.webPreviewRequest` and pass `basePath` to native preview controllers (rejecting malformed base paths safely).
- **Native iOS & Android Preview (`WebPreviewController.swift`, `WebPreviewActivity.kt`)**:
  - Forward `base_path` in `POST /api/preview/sessions`, verify `entry_url` stays under `basePath` (failing clearly with an "update host gtmux" message on older servers), strip `basePath` in displayed path / Copy URL, and auto-prefix same-origin main-frame navigations that omit `basePath`.

## Surfaces
- **Terminal / CLI**: `gtmux serve` handles optional `base_path` on `/api/preview/sessions`, scopes cookies per tenant prefix, and rewrites path-prefixed preview responses cleanly.
- **Menubar**: No menubar UI change required.
- **Phone**: Localhost preview links in Chat and Board now work over path-prefixed self-tunnels (`https://tunnel.ccy.dev/p<port>`) on both iOS and Android.
- **iPad**: Shares the same `GtmuxClient` and iOS `WebPreviewController` implementation as iPhone.
- **Web**: No Web UI change required; existing dedicated-origin preview behavior stays unchanged.
