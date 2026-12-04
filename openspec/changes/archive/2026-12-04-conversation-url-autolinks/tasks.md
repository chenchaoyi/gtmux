## 1. Test Design & Specification

- [x] 1.1 Seal and commit `docs/test/designs/conversation-url-autolinks.json` before modifying any test files
- [x] 1.2 Validate `conversation-url-autolinks` OpenSpec change with `--strict`

## 2. Implementation & Verification

- [x] 2.1 Add CommonMark `<http(s)://...>` / `<mailto:...>` autolinks, bare prose `http(s)://` URL parsing, host validation, and `allowAutolinks: false` label guard to `mobileapp/src/ui/markdown.ts` and wire `MarkdownView.tsx`
- [x] 2.2 Add matching autolink, bare URL, host validation, `inLink` guard, and `mdPreview` token-boundary handling to `internal/server/web/app.js`
- [x] 2.3 Add unit/component/DOM tests (`CUA-001`..`CUA-003`), update `docs/test/implementations.json`, refresh test catalogue, archive OpenSpec change, and pass `npm run check`, Web tests, and `./scripts/check-design.sh`
