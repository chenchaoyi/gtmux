# Design: In-App Localhost Web Server Preview

## Context

gtmux already supports secure in-app preview of static conversation documents (`DocumentPreviewController` on iOS, `DocumentActivity` on Android) via `POST /api/artifacts/resolve` + `/api/artifacts/content`. Those viewers intentionally block all network requests and disable scripts by default because they render immutable file snapshots.

A local web dev server (`http://127.0.0.1:4321`, `http://localhost:5173`, `http://[::1]:3000`) has fundamentally different requirements:
1. Modern frameworks (Astro, Vite, Next.js, Nuxt, React) emit root-relative URLs (`/_astro/...`, `/@vite/client`, `/_next/...`, `/api/...`) and open WebSockets for Hot Module Replacement (HMR).
2. A path-prefixed proxy (`/preview/<id>/...`) breaks root-relative asset paths, SPA history routing, and HMR WebSocket URLs unless every HTML/JS/CSS payload is rewritten — which is fragile and breaks ESM imports.
3. The previewed page MUST NOT receive gtmux's owner Bearer token and MUST NOT be able to reach gtmux's control APIs (`/api/send`, `/api/attach`, etc.).

## Decisions

### 1. Ephemeral Cookie-Scoped Reverse Proxy (`internal/server/preview.go`)

- **Session creation**: `POST /api/preview/sessions` (authenticated by `s.auth`, owner/paired-device scope only; `scopeGuest` gets `403`).
  - Input: `{"url": "http://127.0.0.1:4321/writing/post?draft=1"}`.
  - Validation:
    - Scheme MUST be `http`.
    - No userinfo (`u.User == nil`).
    - Hostname MUST be literal `127.0.0.1`, `localhost` (case-insensitive), or `::1`.
    - Port MUST be explicit and within `1..65535`.
    - Port MUST NOT match `gtmux serve`'s own listening port(s) (recorded from `listener.Addr()` in `Serve()` and parsed from `s.cfg.Addr`, plus loopback `r.Host` port as defense in depth).
  - Reachability check: short TCP dial (`1.5s`) to `127.0.0.1:<port>` (or `[::1]:<port>`; for `localhost`, try `127.0.0.1` then `[::1]`). If refused/unreachable, return `502 Bad Gateway` with `{"error": "...", "code": "unreachable"}`.
  - Session state: bounded in-memory store (max 32 active sessions, LRU eviction, 30-minute sliding idle TTL). Each session stores:
    - `id` (64-hex random session cookie value)
    - `enterToken` (64-hex single-use entry token, 30s TTL, burned on first `GET /_gtmux/preview/enter/<token>`)
    - `dialAddr` (`127.0.0.1:<port>` or `[::1]:<port>`)
    - `hostHeader` (`<requestedHost>:<port>`, e.g. `127.0.0.1:4321` or `localhost:5173`)
    - `initialPath` (normalized path + optional query, starting with `/`)
    - `deviceID` (if created by a paired device, checked against `Enroll` on every request so revoking the device immediately kills its preview sessions)
- **Entry exchange**: `GET /_gtmux/preview/enter/<token>`
  - Consumes the single-use `enterToken` (returns `410 Gone` if missing/used/expired).
  - Sets `Cookie: gtmux_preview=<id>; Path=/; HttpOnly; SameSite=Lax` (plus `Secure` when TLS / `X-Forwarded-Proto: https`).
  - Redirects `302 Found` to `initialPath` (with `Cache-Control: no-store`).
- **Reverse proxy middleware (`previewMiddleware`)**:
  - Runs at the outermost handler layer around `mux`.
  - If path starts with `/_gtmux/preview/enter/`: dispatch to entry handler.
  - Else inspect `gtmux_preview` cookie. If absent: pass straight to `mux` (zero overhead on normal gtmux traffic).
  - If `Authorization: Bearer <token>` matches a valid gtmux token: pass straight to `mux` so authenticated API calls are never hijacked.
  - If `gtmux_preview` cookie is present and session is valid (and device not revoked):
    - Proxy via `httputil.ReverseProxy` (`FlushInterval: -1` for SSE/streaming; Go 1.26 natively tunnels `Upgrade: websocket` for HMR!).
    - Rewrite outgoing request:
      - Target URL scheme `http`, host `dialAddr`.
      - `req.Host = session.hostHeader` (critical so Vite 6 / Astro `allowedHosts` accepts the request!).
      - Strip `gtmux_preview` from `Cookie` header while preserving the dev app's own cookies.
      - Rewrite `Origin` and `Referer` headers when they match the incoming gtmux host so framework CSRF/WebSocket origin checks see `http://<hostHeader>`.
    - Rewrite response `Location` header when it points to `http://(127.0.0.1|localhost|[::1]):<samePort>/...` back to the relative path `/...` so server redirects stay inside the preview proxy.
  - If `gtmux_preview` cookie is present but invalid/expired/revoked:
    - Clear the cookie (`Max-Age=-1`) and return `410 Gone` with `X-Gtmux-Preview-Status: expired` and a short HTML notice — NEVER fall through to gtmux's Web UI.
- **Explicit close**: `DELETE /api/preview/sessions?id=<id>` (owner-only) deletes the session immediately.

### 2. Modular Mobile Client (`mobileapp/src/preview/`)

- `localhostUrl.ts`: pure, dependency-free URL parser and scanner:
  - `parseLocalhostPreviewURL(raw: string): LocalhostPreviewTarget | null`
    - Validates `http://(127.0.0.1|localhost|[::1]):<port>(/<path>)?(\?<query>)?(#<hash>)?` with explicit port `1..65535`, no userinfo, no control characters.
    - Returns `{url, host, port, hostPort, path}`.
  - `splitTextWithLocalhostURLs(text: string)` splits plain text spans into `{text}` and `{preview: LocalhostPreviewTarget}` segments while cleanly trimming trailing sentence punctuation (`.`, `,`, `;`, `)`, `]`, Chinese punctuation).
- `nativeWebPreview.ts`: thin adapter over `NativeModules.GtmuxWebPreview` (`open(request)`), matching the `nativeDocumentPreview` pattern.
- `MarkdownView.tsx`: accepts optional `openPreview?: (url: string) => void`.
  - Markdown links `[label](http://127.0.0.1:4321/...)` route to `openPreview` instead of `Linking.openURL`.
  - Inline code spans whose exact content is a loopback URL render as tappable link-styled code chips when `openPreview` is provided.
  - Plain text spans detect bare loopback URLs when `openPreview` is provided.
  - Non-loopback links and non-URL code spans keep identical existing behavior.
- `ChatView.tsx` & `TraceModal.tsx`: pass `openPreview` when `client` is present (note `DetailScreen` already passes `client={isGuest ? undefined : client}`).

### 3. Isolated Native Preview Viewers (iOS & Android)

- **iOS (`mobileapp/ios/Preview/`)**:
  - `WebPreviewController.swift`:
    - Uses `WKWebView` configured with `WKWebsiteDataStore.nonPersistent()` (completely isolated cookie jar, never touches Safari or gtmux Web UI) and NO `WKScriptMessageHandler` (zero JS bridge).
    - Calls `POST /api/preview/sessions` via `URLSession` with owner headers outside WebKit, then loads `<base><entry_url>` in `WKWebView`.
    - Automatically re-creates a session once if `410` (`X-Gtmux-Preview-Status: expired`) is encountered on Reload.
    - Toolbar: host:port + path title, Back, Forward, Reload, Mobile/Desktop viewport toggle (`preferredContentMode = .mobile` / `.desktop`), Copy URL (copies `http://<target><currentPath>`), Close (fires best-effort `DELETE /api/preview/sessions?id=<id>`).
    - Same-origin & same-port loopback `<a href>` navigations stay inside the WebView; external `http(s)` link taps open in `SFSafariViewController`; dangerous schemes and camera/mic/geolocation/downloads are blocked.
    - Uses only iOS 15+ public APIs so it compiles cleanly on both Xcode 26.3 (CI) and Xcode 27.2 (local).
  - `GtmuxWebPreview.swift` + `GtmuxWebPreview.m`: presents full-screen on iPhone / generous `.formSheet` on iPad.
- **Android (`mobileapp/android/app/src/main/java/com/gtmux/app/WebPreviewActivity.kt`)**:
  - `WebPreviewLaunches` in-memory request handoff (no credentials in `Intent` extras or saved state, matching `DocumentLaunches`).
  - `WebPreviewModule` registered in `GtmuxPackage.kt` under `"GtmuxWebPreview"`.
  - `WebPreviewActivity` registered in `AndroidManifest.xml` (`android:exported="false"`).
  - Matching top/bottom controls (Close, host:port title, Back, Forward, Reload, Mobile/Desktop viewport toggle, Copy URL), clears `gtmux_preview` cookie and sends best-effort `DELETE` on finish.

### 4. Bilingual Documentation (`docs/guides/in-app-previews.{md,zh.md}`)

- Dedicated scenario guide pair explaining all in-app conversation preview capabilities in one place:
  - Local file & document previews (Markdown, HTML static/interactive, PDF, images, plain text, `gtmux artifact add`)
  - Localhost web server live preview (how it works, supported frameworks/HMR, viewport switching, security boundaries, troubleshooting)
  - Cross-linked from `docs/guides/phone-and-web.{md,zh.md}` and `README.{md,zh.md}`.
