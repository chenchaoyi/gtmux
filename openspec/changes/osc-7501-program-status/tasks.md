## Tasks

- [ ] Prototype tmux 3.x OSC 7501 capture options (passthrough vs `pipe-pane` vs lightweight PTY bridge) and benchmark overhead
- [ ] Finalize open design decisions with user (capture path, hook precedence, non-agent CLI tool presentation in Radar)
- [ ] Author `design.md` and delta specs under `specs/` and validate with `openspec validate osc-7501-program-status --strict`
- [ ] Seal test design in `docs/test/designs/osc-7501-program-status.json` before test code
- [ ] Implement OSC 7501 parser, state merge rules, and optional outbound host-terminal emission in Go core
- [ ] Verify end-to-end status updates, notifications, and HQ event ingestion with synthetic OSC 7501 emitters
