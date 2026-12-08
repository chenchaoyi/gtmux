# Tasks: web-ui-craft-and-all-panes

- [x] Validate OpenSpec proposal, design, and delta spec (`openspec validate web-ui-craft-and-all-panes --strict`)
- [x] Seal reviewed test design record (`docs/test/designs/web-ui-craft-all-panes.json`) before writing test code
- [x] Author bilingual `docs/design/UI-CRAFT.md` / `UI-CRAFT.zh.md`, link in `AGENTS.md`, and add automated craft checks to `scripts/check-design.sh`
- [x] Redesign Web All Panes (`index.html`, `app.js`, `style.css`) with SVG fold chevrons, consolidated sticky `.pb-session`, centered desktop column, quick filters, and crisp `@N`/`%N` pills
- [x] Fix HQ Hub `.hq-hub-tabs` symmetric vertical padding, KPI grid containment, Workbench sidebar `.tree-win` SVG chevron, and `.settings-body` top spacing
- [x] Add unit tests (`UIC-001`–`UIC-003`) in `internal/server/web/app.test.cjs` and verify Web, Go, and `check-design.sh` gates
- [x] Archive OpenSpec change (`openspec archive web-ui-craft-and-all-panes --yes`) and verify PR commit history
