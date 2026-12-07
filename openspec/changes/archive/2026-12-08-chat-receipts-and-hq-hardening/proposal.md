# Proposal: Chat Command Receipts and HQ Pipeline Hardening

## Why

A post-merge deep audit of Chat Slash-Command Receipts (PR #2100) and the HQ Wake / Rotation / Event Consumption pipeline uncovered 8 real P0/P1/P2 defects:

1. **Claude prompt-expanding slash commands/skills misclassified as `Kind: "command"`**: Once an assistant replies with prose or tool steps, keeping `Kind: "command"` hides all tool steps/Markdown on Mobile and Web and breaks `resumeowner.go` conversation detection.
2. **Claude same-message stdout & empty-stdout + stderr extraction**: `claudeStep` returns before parsing `<local-command-stdout>` in the same message as `<command-name>`, and `extractClaudeLocalCommandOutput` drops `<local-command-stderr>` when paired with empty `<local-command-stdout>`.
3. **`extractCommandOutput` suffix leak & Chat-mode scrollback dump**: Diffing without stripping common trailing status-bar lines leaks footer chrome into command output, and client fallback on empty `beforeText` dumps ancient scrollback when no command echo is found.
4. **Interactive TUI command affordances**: Mobile and Web hide `"Terminal ›"` on interactive `tui` receipts (where keyboard/arrow control is needed), Mobile `"Live view ›"` toggles Live View closed instead of opening idempotently, and Web Workbench tiles omit `onTerminal`.
5. **Web unconfirmed command receipt recovery & count-based dedup**: Late `/api/send/status` confirmation leaves failed command receipts red on Web, and unsynchronized 5s client/server timestamp comparison breaks deduplication under clock skew or rapid repeats.
6. **Parked `.legacy-uncertain` disables `unread` net & spins `hqinput`**: Exhausted or wrong-target `.legacy-uncertain` files keep `Pending()` and `hasActiveRecoveryState()` true for 24h, suppressing `unread` completeness wakes and hammering the 3s drain loop.
7. **Cross-agent HQ rotation (`--rotate --agent codex|dsh`) refuses startup briefing**: `hqinput/rotation.go` ignores `TargetAgent` and `rotate_pending.go` keys `ReserveBrief` and `RotationIO` on the retiring `r.Agent` instead of `effectiveTargetAgent()`.
8. **Symlinked `insideHQHome()` and `stampHQPull()` asymmetry**: `insideHQHome()` lacks symlink normalization and `stampHQPull()` uses `fromHQHome()` instead of `isHQRead()`.

## What Changes

- Promote Claude `Kind: "command"` turns to regular conversational turns when assistant text or tool steps arrive; extract same-message stdout and combine non-empty stdout+stderr.
- Strip matching trailing suffix lines and require echoed command anchor on unanchored/empty-before captures in Go, Web, and Mobile command output extractors; skip client fallback when server already returned `delivery.command` or `before` is empty.
- Expose `"Terminal ›"` alongside `"Live view ›"` on interactive TUI command receipts on Mobile and Web, wire Web Workbench tile `onTerminal`, make Mobile `"Live view ›"` idempotent, update Web command receipts on late `checkSendStatus` confirmation, and deduplicate live receipts using persisted matching command turn counts recorded at send time.
- Scope `hqnudge` pending/recovery checks so terminal, exhausted, or wrong-target `.legacy-uncertain` files never suppress `unread` or spin `hqinput`.
- Thread `effectiveTargetAgent()` through `hqinput.RotationWindow`, `hqinput.MatchesRotationBrief`, and `rotate_pending.go`.
- Normalize symlinks in `insideHQHome()` and call `isHQRead()` in `stampHQPull()`.

## Surfaces

- **Terminal / CLI**: `gtmux events` pull stamp & symlinked HQ home tree consumption; `gtmux hq --rotate --agent <target>` cross-agent handoff; `hqnudge` drain & `unread` sensor; `transcript` Claude local command parsing; `serve` command output extraction.
- **macOS menu-bar**: Unaffected directly; benefits automatically from accurate server-side Claude transcript classification and HQ wake/unread health.
- **Phone / iPad**: `ChatView` / `DetailScreen` / `commandReceipt.ts` clean command output extraction, interactive TUI `"Terminal ›"` + idempotent `"Live view ›"`, and count-based receipt deduplication.
- **Web**: `app.js` clean command output extraction, interactive TUI `"Terminal ›"`, Workbench tile `onTerminal`, late confirmation receipt recovery, and count-based receipt deduplication.
