# Design: Path-Prefixed Tunnel Local Web Preview

## Architecture

1. **Zero-overhead fast path for dedicated origins**:
   - When `base_path` is empty (`LAN` or dedicated subdomain like `https://mac.gtmux.ccy.dev`), `preview.go` behaves identically to before: `Path=/`, unmodified response streaming, no HTML/CSS/JS rewriting, and no runtime shim.
2. **Tenant-isolated cookie & redirect scoping (`base_path != ""`)**:
   - `normalizePreviewBasePath` accepts only clean rooted paths (e.g. `/p35047`, no `..`, `//`, `\\`, query, fragment, quotes, or control chars; max 256 bytes).
   - `POST /api/preview/sessions` returns `entry_url: "<base_path>/_gtmux/preview/enter/<token>"`.
   - `handlePreviewEnter` sets `gtmux_preview=<id>; Path=<base_path>; HttpOnly; SameSite=Lax; Secure` and redirects to `<base_path><initialPath>`.
   - `previewStore` retains a bounded map of deleted/expired session IDs to their `basePath` so `writePreviewExpired` keeps the `410 Gone` sentinel strictly on `Path=<base_path>` and never writes a `Path=/` cookie onto a shared tunnel domain.
3. **Bounded text rewriting in `internal/server/preview_rewrite.go`**:
   - For `sess.basePath != ""`, upstream requests omit `Accept-Encoding` (fast loopback) and strip `basePath` from `Referer`.
   - Response `Location` headers (after loopback rewrite) prefix relative `/...` paths with `basePath` (idempotently).
   - Text bodies up to 8 MiB are rewritten by MIME type:
     - `text/html`: attribute URLs (`href`, `src`, `action`, `poster`, `data`, `srcset`), inline `<style>` CSS URLs, and a `<head>` runtime shim wrapping `fetch`, `XMLHttpRequest.open`, `WebSocket`, `history.pushState`, and `history.replaceState` to prefix root-relative and same-port loopback URLs.
     - `text/css`: `url(/...)` and `@import "/..."`.
     - JavaScript (`javascript`, `ecmascript`): static/dynamic ESM specifiers (`from "/..."`, `import "/..."`, `import("/...")`).
   - Non-text or oversized bodies stream unmodified.
4. **Native iOS & Android preview controllers**:
   - Send `base_path` when non-empty.
   - Verify returned `entry_url` is under `basePath + "/"` so older servers that ignore `base_path` fail fast with an upgrade hint rather than silently misrouting to `/`.
   - Enforce `sameOrigin` + `basePath` prefix on main-frame navigations: if an anchor or script navigates to the same origin without `basePath`, automatically rewrite to `basePath + path` before loading.
   - Strip `basePath` when rendering `subtitleLabel` / copying `http://127.0.0.1:<port><path>`.
