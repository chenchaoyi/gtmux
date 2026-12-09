# Tasks: Direct Remote-Link Subcommand and Service Rename

- [x] Add `remote-link` primary hidden subcommand with `tunnel-client` alias in `internal/app/app.go`, `scripts/check-design.sh`, and `internal/app/help_test.go`.
- [x] Rename Direct user-service label to `com.gtmux.remotelink` with legacy `com.gtmux.selftunnel` compatibility across install, teardown, status, server move, doctor, `internal/state/storage_service_profiles.go`, and `internal/userservice/storage_launchd.go`.
- [x] Update `macapp/Sources/GtmuxBar/RemoteAccess.swift` to detect both `com.gtmux.remotelink.plist` and `com.gtmux.selftunnel.plist`, with unit tests.
- [x] Implement safe automatic Direct service migration in `internal/app/update.go` (`restartServeAgents`) with full unit test coverage for launchd and systemd.
- [x] Update remote-access design, troubleshooting, and storage maintenance docs (EN + ZH).
- [x] Run Go tests, Swift tests, build checks, test-design verification, and archive OpenSpec change.
