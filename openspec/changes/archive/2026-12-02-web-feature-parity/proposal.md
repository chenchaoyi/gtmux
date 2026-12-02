# Proposal: Web Browser Feature Parity

## Why
The Web UI currently trails the Mobile and macOS surfaces on four practical owner workflows:
1. The Web HQ dialog only shows HQ Matters; owners cannot inspect the Situation Board (`/api/hq/board`), Knowledge Base (`/api/hq/knowledge`, `/api/hq/knowledge/entry`, including search and pending captures), or HQ Events feed (`/api/hq/events`) in the browser without switching to Mobile or CLI.
2. The narrow-screen Web radar offers an "All panes" browser (`#panes-btn`) to reach plain shell panes, whereas the desktop Workbench (`#workbench`) has no top-bar entry to open All panes or bring a plain pane onto the board.
3. The Web Settings panel lets users reset appearance/typography preferences, but provides no browser-facing "Disconnect / Forget this browser" action to clear the stored pairing token and return cleanly to the access gate.
4. Saving a Workbench layout preset relies on `window.prompt()`, which breaks dark-mode styling, blocks the browser main thread, and can be suppressed in embedded webviews or standalone PWAs.

## What Changes
- **Web HQ Hub tabs** (`internal/server/web/hq-hub.js`, `app.js`, `style.css`, `index.html`): Extend the owner-only Web HQ dialog (`openHQMatters`) with four accessible tabs — **Matters**, **Board**, **Knowledge**, and **Events** — backed by existing owner-only `/api/hq/*` endpoints, with safe DOM Markdown rendering, bilingual EN/ZH copy, search/topic/sort/candidate inspection in Knowledge, severity/acts filtering in Events, and strict revocation/stale-request guards.
- **Desktop Workbench All-Panes switcher** (`index.html`, `app.js`, `style.css`): Add a `#wb-panes` control in `#wb-bar` opening the separate All-Panes browser while preserving Workbench return navigation (`#panes-back`) and allowing desktop users to add/focus any selected pane (including plain shell panes) directly as a Workbench tile.
- **Web Settings Disconnect / Forget action** (`index.html`, `app.js`, `style.css`): Add a confirmation-gated "Disconnect this browser" action inside `#settings` (preserving the 3 existing settings category tabs) that clears `gtmux.token` and saved `gtmux.compose:*` drafts, cancels active reads/dialogs/tiles, and transitions cleanly to the `unpaired` access gate.
- **In-app Layout Preset save modal** (`app.js`, `style.css`): Replace `window.prompt()` in Workbench preset saving with a styled, theme-aware, keyboard-accessible `browserDialog` form with inline validation, `Enter` submit, and `Escape`/Cancel dismiss.

## Surfaces
- **terminal**: No change — CLI commands and flags remain unchanged.
- **menubar**: No change — macOS menu-bar app already exposes HQ workspace resources and All panes.
- **phone**: No change — Mobile phone app already exposes HQ Board/Knowledge/Events, All panes, and device disconnect.
- **iPad**: No change — iPad app shares the Mobile surface capabilities.
- **Web**: Primary target — adds HQ Hub tabs (Matters/Board/Knowledge/Events), Desktop Workbench All-Panes access, Settings Disconnect/Forget action, and in-app Layout Preset modal.

## Capabilities
### New Capabilities
- None (extends existing `browser-mirror` and `hq-workspace` capabilities).

### Modified Capabilities
- `hq-workspace`: Extend the owner-only Web HQ dialog into a tabbed HQ Hub covering Matters, Situation Board, Knowledge Base, and Events feed.
- `browser-mirror`: Add Desktop Workbench All-Panes access, Settings browser disconnect/forget control, and in-app Layout Preset save modal replacing `window.prompt()`.

## Impact
- Embedded Web assets only (`internal/server/web/index.html`, `app.js`, `hq-hub.js`, `style.css`), plus Web unit tests (`internal/server/web/*.test.cjs`) and Playwright rendered browser tests (`tests/web/`).
- Reuses existing Go server endpoints (`/api/hq/board`, `/api/hq/knowledge`, `/api/hq/knowledge/entry`, `/api/hq/events`, `/api/panes`); zero Go server or protocol changes required.
