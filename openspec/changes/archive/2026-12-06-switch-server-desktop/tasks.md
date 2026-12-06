# Tasks: Switch Server on Web, macOS Menubar, and CLI

- [x] 1. Seal test design `docs/test/designs/switch-server-desktop.json` and commit first.
- [x] 2. Extend `internal/connect/remotes.go` & `client.go` (`ID`, `Name`, `ListRemotes`, `FindRemote`, `SaveRemote`, `RemoveRemote`, `RenameRemote`, `serverName` capture) with unit tests.
- [x] 3. Add `gtmux remotes [list|add|remove|rename]` CLI subcommand and wire `internal/app/remotescmd.go` + command docs/help.
- [x] 4. Add owner-only `/api/remotes` CRUD+probe endpoints and `/api/remote/<id>/api/*` HTTP+SSE reverse proxy in `internal/server/remotes.go` + `access.go` + tests.
- [x] 5. Add Web Server Switcher pill, `?server=<id>` deep-link, Settings Connected Servers management, and `/api/remote/<id>` routing in `internal/server/web/app.js` + `style.css` + `app.test.cjs`.
- [x] 6. Add macOS Menubar `RemoteServersStore.swift`, conditional popover switcher strip, remote radar polling, honest remote click routing (`/?server=<id>#pane=%N` + `gtmux attach`), and Swift tests.
- [x] 7. Update `docs/test/implementations.json`, refresh `test_design.py`, run Go/Web/Swift/`check-design.sh` gates, archive OpenSpec change `switch-server-desktop`, and open PR.
