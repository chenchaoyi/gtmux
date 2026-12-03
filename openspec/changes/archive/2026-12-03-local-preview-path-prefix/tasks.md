# Tasks

- [x] Create OpenSpec change `local-preview-path-prefix` and seal test design (`docs/test/designs/local-preview-path-prefix.json`)
- [x] Add `base_path` validation, tenant-scoped cookies, and `internal/server/preview_rewrite.go` for path-prefixed tunnels + Go unit tests
- [x] Enable `basePath` in `mobileapp/src/api/client.ts` and `mobileapp/src/preview/nativeWebPreview.ts` + Jest tests
- [x] Support `basePath` in iOS `WebPreviewController.swift` and Android `WebPreviewActivity.kt` (compile-check Swift with `swiftc`)
- [x] Run Go, Mobile, Swift compile, and design conformance gates and archive OpenSpec change
