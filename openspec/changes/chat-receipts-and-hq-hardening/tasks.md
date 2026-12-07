# Tasks: Chat Command Receipts and HQ Pipeline Hardening

- [ ] 1. Fix Claude transcript command turn promotion on assistant output/steps and same-message stdout/stderr extraction (`CHQ-001`)
- [ ] 2. Fix Go `extractCommandOutput` common-suffix stripping and unanchored scrollback guard (`CHQ-002`)
- [ ] 3. Fix `hqnudge` exhausted/wrong-target `.legacy-uncertain` suppression of `unread` and busy-turn drain spin (`CHQ-003`)
- [ ] 4. Fix cross-agent HQ rotation target matching in `hqinput/rotation.go` and `hq/rotate_pending.go`, plus symlink-safe `insideHQHome()` and `stampHQPull()` in `hq/eventscmd.go` (`CHQ-004`)
- [ ] 5. Fix Mobile & Web command output extraction, client fallback guard, interactive TUI `"Terminal ›"` + idempotent `"Live view ›"`, Workbench `onTerminal`, Web late confirmation recovery, and count-based receipt deduplication (`CHQ-005`, `CHQ-006`)
- [ ] 6. Verify all Go, Web, Mobile, and design gates, refresh test design, and archive `chat-receipts-and-hq-hardening`
