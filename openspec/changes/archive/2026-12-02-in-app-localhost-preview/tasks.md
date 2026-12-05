## 1. OpenSpec & Test Design

- [x] 1.1 Validate OpenSpec change `in-app-localhost-preview` with `--strict`
- [x] 1.2 Author and seal test design in `docs/test/designs/in-app-localhost-preview.json` and commit sealed design first

## 2. Go Server Localhost Preview Proxy

- [x] 2.1 Implement `internal/server/preview.go` (`POST /api/preview/sessions`, `DELETE /api/preview/sessions`, `GET /_gtmux/preview/enter/<token>`, `previewMiddleware`, loopback/self-port validation, HTTP + WebSocket reverse proxy, device revocation check)
- [x] 2.2 Wire preview manager, listen-port capture, and routes in `internal/server/server.go`
- [x] 2.3 Add comprehensive Go unit and security tests in `internal/server/preview_test.go` (guest 403, SSRF/self-port refusal, unreachable 502, single-use enter token, root-relative asset & cookie isolation, Host/Location rewriting, WebSocket HMR tunneling, expiry/delete 410, Bearer precedence)

## 3. Shared Mobile Preview Logic & Chat Wiring

- [x] 3.1 Add `mobileapp/src/preview/localhostUrl.ts` and `mobileapp/src/preview/nativeWebPreview.ts`
- [x] 3.2 Add `webPreviewRequest` on `GtmuxClient` (`mobileapp/src/api/client.ts`) and `demoClient.ts`
- [x] 3.3 Wire `openPreview` through `MarkdownView.tsx`, `ChatView.tsx`, and `TraceModal.tsx` (owner-only)
- [x] 3.4 Add Jest unit and component tests in `mobileapp/src/preview/localhostUrl.test.ts` and `mobileapp/src/ui/MarkdownView.previewLinks.test.tsx`

## 4. Native iOS & Android Preview Viewers

- [x] 4.1 Implement isolated iOS preview viewer under `mobileapp/ios/Preview/` (`WebPreviewController.swift`, `GtmuxWebPreview.swift`, `GtmuxWebPreview.m`) and register in `project.pbxproj`
- [x] 4.2 Implement isolated Android preview viewer (`WebPreviewActivity.kt`), register `WebPreviewModule` in `GtmuxPackage.kt` and `<activity>` in `AndroidManifest.xml`

## 5. Documentation & Verification

- [x] 5.1 Write bilingual user guide `docs/guides/in-app-previews.md` and `docs/guides/in-app-previews.zh.md`, link from `docs/guides/phone-and-web.{md,zh.md}` and `api/contract.md`
- [x] 5.2 Refresh test design mappings (`python3 scripts/test_design.py --refresh`), run `make check`, `cd mobileapp && npm run check`, `./scripts/check-design.sh`, and verify iOS compilation
- [x] 5.3 Archive OpenSpec change `in-app-localhost-preview`
