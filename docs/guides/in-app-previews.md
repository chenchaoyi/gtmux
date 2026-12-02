---
title: In-app conversation previews
description: Preview local files, HTML reports, Markdown docs, PDFs, images, and live localhost dev servers right inside gtmux chat on iPhone, iPad, and Android.
order: 9
category: remote
---

**English** · [中文](in-app-previews.zh.md)

When a coding agent builds a webpage, writes a Markdown report, saves a chart, or starts a local dev server on your Mac, you do not need to walk back to your desk or set up ad-hoc port forwarding to inspect the result. gtmux turns both local file links and localhost web server URLs in chat into one-tap, sandboxed in-app previews on your paired phone or tablet.

## What you can preview in chat

| What the agent shares | Example in chat | How gtmux opens it |
|---|---|---|
| **Localhost dev server** | `` `http://127.0.0.1:4321/writing/post` `` or `[Preview](http://localhost:5173/)` | Live, isolated in-app browser proxied through `gtmux serve` (supports root-relative assets, cookies, redirects, and WebSocket HMR) |
| **Markdown document** | `[Design doc](/path/to/plan.md)` | Formatted reader with tables, local images, related links, and a **Show source** toggle |
| **HTML report** | `[Coverage report](/tmp/report.html)` | Static, script-disabled preview by default; opt-in **Enable interaction** per file hash |
| **PDF & images** | `[Diagram](/tmp/arch.png)` or `[Spec](/tmp/spec.pdf)` | Native Quick Look (iOS) or native PDF/zoomable image viewer (Android) |
| **Plain text & code** | `[Log](/tmp/build.log)` | Selectable monospace viewer (first 512 KiB displayed; **Share** exports the full file) |
| **Pinned snapshot** | `gtmux-file:<32-hex-id>` | Immutable revision registered with `gtmux artifact add` |

All in-app previews are **owner-only** (paired devices and the host). Guest share links never receive file or localhost preview access.

## Previewing a localhost web dev server

During web development, agents routinely run commands such as `npx astro dev --host 127.0.0.1 --port 4321`, `npm run dev` (Vite / Next.js / Nuxt), or `python3 -m http.server 8000` and reply with a loopback address. On a remote phone, opening `127.0.0.1` in Safari or Chrome fails because loopback points to the phone itself.

### What gtmux recognizes automatically

In Chat (and in Trace replies) on a paired owner device, gtmux turns explicit-port loopback HTTP URLs into tappable preview links across all three common agent formats:

- **Markdown links**: `[Local preview](http://127.0.0.1:4321/writing/my-post)`
- **Inline code spans**: `` `http://127.0.0.1:4321/writing/my-post` ``
- **Bare URLs in prose**: `Server is up at http://localhost:5173/dashboard.`

Supported loopback hosts are `127.0.0.1`, `localhost`, and `[::1]`, with an explicit port (`1`–`65535`). Ordinary external `https://` links still open in the system browser, and non-URL code spans like `` `npm run dev` `` stay plain code.

### How it works with modern frameworks

Tapping a loopback URL opens a dedicated native preview sheet without leaving gtmux:

1. The app asks your paired host (`POST /api/preview/sessions`) to verify the local port is listening and mint a short-lived, isolated preview session.
2. `gtmux serve` proxies traffic from the ephemeral in-app WebView to the local dev server on your host — over LAN or your existing gtmux tunnel, with no extra ports to expose.
3. Because the proxy handles root-relative paths, `Host`/`Origin` rewriting, server redirects, app cookies, and WebSocket upgrades, frameworks such as **Astro** (`/_astro/...`), **Vite** (`/@vite/client` + HMR WebSocket), **Next.js** (`/_next/...`), **React**, and local API routes (`/api/...`) work out of the box.

### Viewer controls

- **Address header**: Displays the target `host:port` (for example `127.0.0.1:4321`) and updates the current path live as you navigate.
- **Back / Forward / Reload**: Standard navigation controls in the bottom bar. If a preview session expires after 30 minutes of inactivity, reloading automatically establishes a fresh session.
- **Mobile / Desktop viewport toggle**: Switch between mobile and desktop layouts right inside the preview to check responsive breakpoints on your phone or iPad.
- **Copy URL**: Copies the normalized `http://<host>:<port><current-path>` so you can paste a specific route back into chat for the agent.
- **Close**: Dismisses the viewer and immediately revokes the preview session on the host.

### Security boundaries for localhost preview

- **Owner devices only**: `POST /api/preview/sessions` rejects guest share links with HTTP `403`. Revoking a paired device immediately invalidates any active preview sessions it created.
- **Loopback-only, no SSRF**: Only `http://` targets on `127.0.0.1`, `localhost`, or `[::1]` with an explicit port are accepted. LAN IPs, cloud metadata addresses, external hosts, and `gtmux serve`'s own listening port are refused.
- **No credential exposure**: gtmux Bearer tokens stay in native requests outside WebKit/WebView and are never handed to the previewed page. The WebView uses ephemeral storage (`WKWebsiteDataStore.nonPersistent()` on iOS; cookie cleanup on Android) and exposes no JavaScript bridge to gtmux.
- **No fallthrough to gtmux**: Once a preview session expires or is closed, requests carrying its cookie receive HTTP `410` rather than falling through to gtmux's own Web UI.
- **External links stay outside**: Tapping an external `https://` link inside a previewed site opens it in an in-app Safari view (iOS) or the system browser (Android). Camera, microphone, geolocation, and file downloads are denied.

### Troubleshooting localhost preview

- **“No local web server is listening on …”**: Confirm the background dev server is still running in its pane and bound to `127.0.0.1` or `localhost` on that exact port.
- **“Update gtmux on the host …”**: The paired Mac/Linux host is running an older `gtmux serve` without `/api/preview/sessions`. Run `gtmux update` on the host.
- **Preview on Web workspace**: Because a browser tab shares the same origin as gtmux's Web UI, the `Path=/` preview session cookie is intentionally limited to isolated mobile WebViews. On the host machine itself, open `127.0.0.1` links directly in a browser tab.

## Previewing conversation documents and local files

Agents often produce files on disk — Markdown plans, HTML test reports, architecture diagrams, screenshots, PDFs, or log files.

### Zero-setup Markdown links

When an agent includes a standard Markdown link to a local file in its reply (for example `[Release checklist](/path/to/checklist.md)` or `[Report](file:///tmp/report.html)`), tapping it on a paired iPhone, iPad, or Android device opens the native document viewer immediately.

- The server verifies that the exact destination appeared in a public Markdown link in that conversation and snapshots the file internally.
- Relative links work when the conversation has a verified working directory.
- Opening a verified source path reads its current contents on disk.
- Inline code, fenced code blocks, tool arguments, and raw HTML never grant file access — only explicit Markdown links do.

### How each file type opens

- **Markdown (`.md`, `.markdown`)**: Renders formatted headings, tables, code blocks, and local images within the file's directory tree, and lets you follow links to related local files. Use **Show source / Show preview** to inspect raw Markdown, or **Share** to export the full file.
- **HTML (`.html`, `.htm`)**: Opens in **static preview** by default — scripts, frames, forms, and external network requests are blocked, while local `img src` / `srcset` images in the same directory still load. If a report has interactive charts or tabs you trust, tap **Enable interaction** and confirm the native prompt (consent applies only to that file's SHA-256 in the current viewer).
- **PDF & Images (`.pdf`, `.png`, `.jpg`, `.jpeg`)**: Opens in Quick Look on iOS or the native PDF / zoomable image viewer on Android, with image dimension and size limits checked before decoding.
- **Text & Code**: Renders selectable monospace text (up to the first 512 KiB for display; **Share** always exports the complete original).

### Pinning a specific revision with `gtmux artifact add`

If you want to hand a paired device an immutable snapshot (for example a temporary build report that may be overwritten later, or a file not linked in Markdown), register it from the host:

```sh
gtmux artifact add /absolute/path/report.html --session-id SESSION_ID [--home-id HOME_ID]
```

This prints a `gtmux-file:<32-hex-id>` link (and, when the local workspace is running, a local browser link). Useful management commands:

- `gtmux artifact show <id> --json` — inspect metadata and verify SHA-256
- `gtmux artifact open <id>` — open the same snapshot in the local browser workspace
- `gtmux artifact list` — list stored snapshots (bounded to 256 copies / 240 MiB, 30 MiB per file)
- `gtmux artifact remove <id>` — revoke a snapshot so remote devices can no longer download it

For full document security and verification details, see [Conversation documents](../design/conversation-documents.md).

## Mobile web development workflow

A typical loop from your phone, iPad, or unfolded iPhone Duo:

1. Ask your agent to implement a page or UI tweak and start the local dev server (for example `npx astro dev --host 127.0.0.1 --port 4321`).
2. Tap the `127.0.0.1:4321/...` link right inside the agent's reply.
3. Inspect the live page, tap the **Desktop / Mobile** toggle to check responsive breakpoints, and navigate across routes.
4. Close the preview (or switch back to chat), tell the agent what to adjust, and tap the link again — Vite/Astro HMR updates immediately.
5. For static reports, screenshots, or design notes the agent writes along the way, tap their Markdown file links directly in the same thread.

See also: [Use your phone, iPad and browser](phone-and-web.md) · [Screenshots for local agents](agent-screenshots.md)
