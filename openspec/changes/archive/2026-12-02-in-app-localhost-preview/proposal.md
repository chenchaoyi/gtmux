# In-App Localhost Web Server Preview

## Why

During web development with coding agents (Astro, Vite, Next.js, React, Go/Python HTTP servers), agents frequently start a local dev server on the host Mac (for example `npx astro dev --host 127.0.0.1 --port 4321`) and reply in chat with a loopback URL such as `http://127.0.0.1:4321/writing/my-post` (as a Markdown link, bare URL, or inline code span).

On a remote phone or iPad connected over LAN or a gtmux tunnel, tapping a `127.0.0.1` or `localhost` link fails because loopback refers to the phone itself rather than the host machine. Developers had to walk back to the desktop or set up ad-hoc port forwarding just to inspect a live page.

Additionally, gtmux now offers a cohesive suite of in-app conversation previews (local Markdown, HTML, PDF, images, code/text snapshots, and live localhost dev servers) that deserves a dedicated bilingual user guide so developers can discover and use them effectively.

## What Changes

1. **Owner-only localhost reverse-proxy preview sessions in `gtmux serve`** (`internal/server/preview.go`):
   - `POST /api/preview/sessions` (owner/paired-device only; guests receive `403 Forbidden`) validates an explicit loopback HTTP URL (`127.0.0.1`, `localhost`, or `[::1]` with explicit port `1..65535`), rejects `gtmux serve`'s own listening port(s) and non-loopback targets, verifies a local TCP listener is reachable, and mints a short-lived opaque preview session plus a single-use entry token.
   - `DELETE /api/preview/sessions?id=<id>` (owner-only) revokes a preview session on demand (called when the viewer closes).
   - `GET /_gtmux/preview/enter/<token>` exchanges the single-use entry token for an `HttpOnly; SameSite=Lax; Path=/` cookie (`gtmux_preview`) and redirects (`302`) to the target path.
   - A lightweight middleware proxies requests carrying a valid `gtmux_preview` cookie (and no gtmux Bearer token) to the bound loopback port — supporting root-relative assets (`/_astro/`, `/@vite/client`, `/_next/`, `/api/...`) and WebSocket upgrades (HMR) cleanly, rewriting `Host`, `Origin`, `Referer`, and loopback `Location` headers, stripping `gtmux_preview` from forwarded `Cookie` headers, and returning `410 Gone` (clearing the cookie) on expired/invalid sessions rather than falling through to gtmux Web UI.
2. **Modular mobile localhost URL detection & native preview viewers**:
   - New `mobileapp/src/preview/` module (`localhostUrl.ts`, `nativeWebPreview.ts`) parses loopback HTTP URLs with explicit ports from Markdown links, inline code spans, and bare text in chat prose.
   - `ChatView` and `MarkdownView` wire tappable preview links for owner connections (guest connections omit `openPreview` and are independently blocked by the server).
   - Dedicated native preview controllers isolated from document preview:
     - iOS (`mobileapp/ios/Preview/`): `WebPreviewController.swift`, `GtmuxWebPreview.swift`, `GtmuxWebPreview.m` using an ephemeral `WKWebView` (`WKWebsiteDataStore.nonPersistent()`), zero JS-to-app bridge, no gtmux Bearer token inside WebKit, with toolbar controls (host:port + path title, Back/Forward, Reload with automatic session refresh on expiry, Mobile/Desktop viewport toggle, Copy URL, Close).
     - Android (`mobileapp/android/.../WebPreviewActivity.kt` + `WebPreviewModule` in `GtmuxPackage.kt`): isolated `WebView` with matching controls and cookie cleanup on close.
3. **Bilingual user guide for in-app conversation previews**:
   - Add `docs/guides/in-app-previews.md` and `docs/guides/in-app-previews.zh.md` covering the full in-app preview suite: conversation documents (Markdown, HTML static/interactive, PDF, images, text, `gtmux artifact add`) and localhost web server live preview (Astro/Vite/Next.js/HMR, security boundaries, mobile workflows).

## Surfaces

- **Terminal (`terminal` / `终端`)**: No new CLI commands required; existing `gtmux serve` hosts the preview endpoints automatically and dev servers started in any tmux pane become previewable from paired devices.
- **Menu bar (`menubar` / `菜单栏`)**: No menu-bar UI changes required; the host menu-bar app continues running on the same Mac where `http://127.0.0.1:<port>` is already directly reachable in the desktop browser.
- **Phone (`phone` / `手机`, iPhone, iPhone Duo, Android)**: Tapping a loopback URL in chat (Markdown link, inline code span, or bare URL) opens the full-screen native localhost web preview modal with Back/Forward, Reload, Mobile/Desktop viewport toggle, Copy URL, and Close. Works over LAN and tunnels.
- **iPad (`iPad`)**: Opens the same native localhost web preview inside a generous `.formSheet` modal with full navigation and Mobile/Desktop viewport switching.
- **Web (`Web` / browser workspace)**: Localhost preview session cookies are intentionally restricted to isolated native WebViews so a `Path=/` preview cookie never collides with an open gtmux Web UI tab on the same origin. Local browsers on the host can open `127.0.0.1` URLs directly; remote browser proxying (for example via a dedicated preview origin) is deferred to a future change.
