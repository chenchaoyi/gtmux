## Tasks

- [ ] Finalize open design decisions with user (unidirectional vs bidirectional, remote-host mismatch handling, macOS publishing scope)
- [ ] Author `design.md` and delta specs under `specs/` and validate with `openspec validate apple-handoff-pane --strict`
- [ ] Seal test design in `docs/test/designs/apple-handoff-pane.json` before test code
- [ ] Add native iOS/iPadOS `NSUserActivity` bridge and `Info.plist` activity type registration
- [ ] Add macOS `Gtmux.app` Handoff receiver (and optional publisher) with `serverId` matching and `gtmux focus` jump
- [ ] Verify real-device iPhone ↔ Mac Continuity handoff and unit tests
