# Tasks

- [ ] 1. Add pure `CommandPaletteKeyRouter`, `PaletteLayout`, `PaletteCommand`, and relevance-ranked search scoring in `AgentStore.swift` / `CommandPalette.swift`.
- [ ] 2. Update `PaletteModel`, `CommandPaletteController`, `CommandPaletteView`, `WaitingReplyView`, and `AppDelegate.swift` for IME safety, re-focus, top-anchored pointer-screen sizing, independent `SurfaceVisibility`, safe `1–9` replies, HQ/watched/external coverage, row status parity, calibrated light/dark styling, and built-in quick commands.
- [ ] 3. Add unit tests in `macapp/Tests/GtmuxBarTests/CommandPaletteTests.swift`, map selectors in `docs/test/implementations.json`, and verify `swift test`, `swift build -c release`, `go test ./internal/docs/...`, `./scripts/check-design.sh`, and `test_design.py --pr-history`.
- [ ] 4. Archive OpenSpec change `mac-command-palette-polish`, open PR, merge on green CI, and ship `v1.0.219` to local macOS installation.
