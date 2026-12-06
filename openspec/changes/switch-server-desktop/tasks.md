# Tasks: Switch Server on Web, macOS Menubar, and CLI

- [ ] 1. Seal test design `docs/test/designs/switch-server-desktop.json` and commit first.
- [ ] 2. Extend `internal/connect/remotes.go` & `enroll.go` (`ID`, `Name`, `ListRemotes`, `FindRemote`, `SaveRemote`, `RemoveRemote`, `RenameRemote`, `serverName` capture) with unit tests.
- [ ] 3. Add `gtmux remotes [list|add|remove|rename]` CLI subcommand and wire `internal/app/remotescmd.go` + command docs/help.
- [ ] 4. Add owner-only `/api/remotes` CRUD+probe endpoints and `/api/remote/<id>/api/*` HTTP+SSE reverse proxy in `internal/server/remotes.go` + `access.go` + tests.
- [ ] 5. Add Web Server Switcher pill, `?server=<id>` deep-link, Settings Connected Servers management, and `/api/remote/<id>` routing in `internal/server/web/app.js` + `style.css` + `app.test.cjs`.
- [ ] 6. Add macOS Menubar `RemoteServersStore.swift`, conditional popover switcher strip, remote radar polling in `AgentStore.swift`, honest remote click routing (`/?server=<id>#pane=%N` + `gtmux attach`), and Swift tests.
- [ ] 7. Update `docs/test/implementations.json`, refresh `test_design.py`, run Go/Web/Swift/`check-design.sh` gates, archive OpenSpec change `switch-server-desktop`, and open PR.
