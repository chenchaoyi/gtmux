# Local preview connections

**English** · [中文](in-app-previews.zh.md) · [User guide](../guides/in-app-previews.md)

## How it works with modern frameworks

Tapping a loopback URL opens a dedicated native preview sheet without leaving gtmux:

1. The app asks your paired host (`POST /api/preview/sessions`) to verify the local port is listening and mint a short-lived, isolated preview session.
2. `gtmux serve` proxies traffic from the ephemeral in-app WebView to the local dev server on your host — over LAN or your existing gtmux tunnel, with no extra ports to expose.
3. Because the proxy handles root-relative paths, `Host`/`Origin` rewriting, server redirects, app cookies, and WebSocket upgrades, frameworks such as **Astro** (`/_astro/...`), **Vite** (`/@vite/client` + HMR WebSocket), **Next.js** (`/_next/...`), **React**, and local API routes (`/api/...`) work out of the box.

## Security boundaries for localhost preview

- **Owner devices only**: `POST /api/preview/sessions` rejects guest share links with HTTP `403`. Revoking a paired device immediately invalidates any active preview sessions it created.
- **Loopback-only, no SSRF**: Only `http://` targets on `127.0.0.1`, `localhost`, or `[::1]` with an explicit port are accepted. LAN IPs, cloud metadata addresses, external hosts, and `gtmux serve`'s own listening port are refused.
- **No credential exposure**: gtmux Bearer tokens stay in native requests outside WebKit/WebView and are never handed to the previewed page. The WebView uses ephemeral storage (`WKWebsiteDataStore.nonPersistent()` on iOS; cookie cleanup on Android) and exposes no JavaScript bridge to gtmux.
- **No fallthrough to gtmux**: Once a preview session expires or is closed, requests carrying its cookie receive HTTP `410` rather than falling through to gtmux's own Web UI.
- **External links stay outside**: Tapping an external `https://` link inside a previewed site opens it in an in-app Safari view (iOS) or the system browser (Android). Camera, microphone, geolocation, and file downloads are denied.

## Troubleshooting localhost preview

- **“No local web server is listening on …”**: Confirm the background dev server is still running in its pane and bound to `127.0.0.1` or `localhost` on that exact port.
- **“Update gtmux on the host …”**: The paired Mac/Linux host is running an older `gtmux serve` without `/api/preview/sessions`. Run `gtmux update` on the host.
- **Preview on Web workspace**: Because a browser tab shares the same origin as gtmux's Web UI, the `Path=/` preview session cookie is intentionally limited to isolated mobile WebViews. On the host machine itself, open `127.0.0.1` links directly in a browser tab.
