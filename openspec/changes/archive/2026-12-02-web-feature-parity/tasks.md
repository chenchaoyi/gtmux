# Tasks: Web Browser Feature Parity

- [x] 1. Create `internal/server/web/hq-hub.js` with pure DOM renderers for HQ Board, Knowledge Base (index, search/topic/sort controls, pending candidates, entry detail), and Events feed, plus EN/ZH helpers and safe Markdown hook.
- [x] 2. Wire the 4-tab HQ Hub (`Matters` / `Board` / `Knowledge` / `Events`) into `openHQMatters` in `internal/server/web/app.js`, load `hq-hub.js` in `internal/server/web/index.html`, and add responsive light/dark styles in `internal/server/web/style.css`.
- [x] 3. Add `#wb-panes` to `#wb-bar` in `index.html` / `app.js` (`CHROME` + `panesFromWB` return/tile-open handling) and style it in `style.css`.
- [x] 4. Add confirmation-gated Disconnect / Forget browser action (`#settings-disconnect`, `#settings-disconnect-confirm`) inside `#settings` in `index.html` / `app.js` / `style.css`, clearing `TOKEN_KEY` and `gtmux.compose:*` drafts and calling `gate('unpaired')`.
- [x] 5. Replace `window.prompt()` in `renderPresetMenu()` with an accessible in-app `browserDialog` modal (`openSavePresetDialog`) with validation, keyboard submit/cancel, and light/dark styling.
- [x] 6. Add unit tests (`internal/server/web/hq-hub.test.cjs` and `internal/server/web/app.test.cjs`) and Playwright rendered browser tests (`tests/web/web-feature-parity.test.cjs`), update `tests/web/fixture.cjs` with synthetic `/api/hq/board`, `/api/hq/knowledge`, `/api/hq/knowledge/entry`, and `/api/hq/events` routes, map selectors in `docs/test/implementations.json`, and refresh test design.
- [x] 7. Archive OpenSpec change `web-feature-parity`, run Web unit tests, Playwright tests, Go server tests, and `./scripts/check-design.sh`.
