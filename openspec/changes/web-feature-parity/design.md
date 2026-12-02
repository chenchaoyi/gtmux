# Design: Web Browser Feature Parity

## 1. Web HQ Hub Tabs (`internal/server/web/hq-hub.js` + `app.js`)
- Keep `openHQMatters(initialMatterID, initialTab)` as the single owner-only (`SHARE.all`) entry point so existing call sites (radar HQ section, Workbench rail HQ section, HQ speaker profile) continue working seamlessly.
- Mount a `<div class="hq-hub-tabs" role="tablist">` inside the `.hq-matters-dialog` sheet header/top area with four tabs:
  - `matters` (`Matters` / `事项`) — existing `GtmuxHQMatter.renderMatterList` / `renderMatterDetail`.
  - `board` (`Board` / `态势板`) — fetches `GET /api/hq/board`, shows updated timestamp + Refresh button, and renders Markdown via `mdRender` (DOM-only, zero raw HTML injection).
  - `knowledge` (`Knowledge` / `知识库`) — fetches `GET /api/hq/knowledge` (supporting `?q=` and `?topic=`), supports search input, topic chips, sort toggle (`Recent` / `Most used`), collapsible pending captures (`candidate_items`), bilingual title/body resolution (`kb-bilingual` rule), and in-tab entry detail view (`GET /api/hq/knowledge/entry?id=...`) rendered with `mdRender`.
  - `events` (`Events` / `事件流`) — fetches `GET /api/hq/events?limit=60` with severity filters (`All`, `Notable+`, `Important`) and `HQ actions` (`acts=1`) toggle, displaying newest-first event items with severity badge, pane/agent metadata, timestamp, and plain-text summary.
- Keep pure DOM rendering helpers in a standalone UMD module `internal/server/web/hq-hub.js` (loaded before `app.js` in `index.html`) so Node unit tests can assert Board/Knowledge/Events rendering, XSS safety, bilingual fallback, and filtering without a full browser.
- Every async tab read tracks a monotonic `requestSeq` and `credential === token` guard so switching tabs quickly, closing the dialog, or losing auth never renders stale data; `401` closes the dialog and invokes `gate('expired')`.

## 2. Desktop Workbench All-Panes Switcher
- Add `#wb-panes` button in `#wb-bar` using the shared split-window `uiIcon('layout')` and translated label (`All panes` / `所有窗格`), matching `pane-browser`'s separate-surface rule (plain panes never dilute the agent rail).
- Track `panesFromWB` when `openPanes()` is entered while `WB.on` is true:
  - `#panes-back` returns to `startWorkbench()` when `panesFromWB && isWide()`, else `startRadar()`.
  - Clicking a pane row in `#panes` while `panesFromWB && isWide()` returns to Workbench and opens/focuses that pane via `addTile(live || a)` + `flashTile(t)`, allowing plain shell panes (`tier: "plain"`) to appear directly on the Workbench board in Terminal mode.
  - Resizing across the 900px boundary while `#panes` is open continues to keep `#panes` as the sole view on screen.

## 3. Web Settings "Disconnect / Forget this browser"
- Keep the existing 3 category navigation buttons (`Appearance`, `Chat`, `Terminal`) intact to preserve compact Settings height (`<= 480px`) and existing layout contracts.
- Add a clean bottom action section inside `.settings-body` below `#settings-reset` containing:
  - `#settings-disconnect` (`Disconnect this browser` / `断开此浏览器`), hidden when no token is active (`!token`).
  - Inline two-step confirmation bar (`#settings-disconnect-confirm`) with explanation, `Confirm disconnect` / `确认断开`, and `Cancel` / `取消` buttons to prevent accidental clicks.
- Confirming invokes `disconnectBrowser()`: closes Settings, removes `gtmux.token` from `localStorage`, clears `gtmux.compose:*` saved drafts (`clearSavedComposeData()`), clears `token`, and invokes `gate('unpaired')` (which retires open dialogs, cancels timers/reads, disposes Workbench tiles, and resets `SHARE`).

## 4. In-App Layout Preset Save Modal
- Replace `window.prompt(...)` in `renderPresetMenu()` with `openSavePresetDialog(defaultName, onSave)` built on `browserDialog(T('Save layout', '保存布局'))`.
- Dialog form includes:
  - Accessible `<label>` and `<input class="wb-preset-input" maxlength="64">` prefilled and selected with the default preset name.
  - Inline validation error (`role="alert"`) when submitted empty/whitespace.
  - `Cancel` / `取消` and `Save` / `保存` buttons in the dialog footer; `Enter` submits, `Escape` / Cancel / backdrop closes without saving.
- Zero `window.prompt` calls remain in `internal/server/web/app.js`.
