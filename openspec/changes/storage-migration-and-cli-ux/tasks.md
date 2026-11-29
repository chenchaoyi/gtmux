# Tasks: Storage Migration Resilience, Zero-Reboot Doctor UX, and CLI Polish

- [ ] 1. Seal test design `docs/test/designs/storage-migration-and-cli-ux-20261129.json` (`STM-001`..`STM-003`, `CLX-001`..`CLX-002`) before writing test code.
- [ ] 2. Implement APFS reboot-resilient `st_dev` containment checks across `internal/state`, `internal/agentclient`, `macapp/Sources/GtmuxBar/Paths.swift`, and `internal/app/dsh_terminal_plugin.mjs`.
- [ ] 3. Implement `servermode` `sleepguard` watched-path verification, legacy-aware `Revoke()`, and `doctorPurposeFix` server-mode pause/re-enable + automatic `Gtmux.app` pause/relaunch + auto DSH refresh + zero-reboot guidance.
- [ ] 4. Harden CLI flag parsing, `[y/N]` confirmation safety, `--lang` space/`=` handling, `gtmux limits --agent` + wallet display, subcommand `--help` exit `0` behavior, and `--lang=zh` copy localization.
- [ ] 5. Map test selectors in `docs/test/implementations.json`, refresh test designs, verify all gates (`make check`, `./scripts/check-design.sh`, `swift build -c release`, `swift test`), and archive the OpenSpec change.
