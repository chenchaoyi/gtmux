## Tasks

- [x] Create OpenSpec proposal, design, delta specs, and task checklist
- [x] Seal test design (`PCS-001`–`PCS-006`) and commit before implementation
- [x] Implement `internal/panecommands` discovery (built-ins, custom commands, `SKILL.md` frontmatter, invocation formatter)
- [x] Implement `GET /api/pane/commands`, `POST /api/command`, `POST /api/send` `mode`, and keystroke TUI command executor in `internal/server` and `internal/app`
- [x] Implement Web Commands & Skills palette, confirmation dialog, multi-skill chips, and `mode: "terminal"`
- [x] Implement Mobile/iPad API client, `CommandPaletteSheet`, multi-skill chips in `Composer`, and wiring in `DetailScreen` / `HQScreen`
- [x] Document new endpoints in `api/contract.md` and implement unit tests `PCS-001`–`PCS-006`
- [x] Refresh test catalogue, archive OpenSpec change, pass all Go/Web/Mobile/design gates, open PR, and merge on green CI
