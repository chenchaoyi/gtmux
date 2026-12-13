# Apple Handoff for Active Pane Continuity

## Why
Users frequently check an agent's progress or approve a step on iPhone/iPad while away from their desk, then sit back down at their Mac to inspect diffs or continue coding in the terminal. Today they have to manually locate and focus that tmux pane on macOS.

Rex demonstrates seamless Apple Handoff between iOS and macOS: while viewing a pane on iPhone/iPad, a Handoff icon appears in the macOS Dock and clicking it jumps directly to the exact same pane (and vice versa). gtmux already owns both `gtmux://pane?...` deep links and `gtmux focus %pane`, making native Handoff a high-delight, low-friction bridge.

## What Changes
- Advertise an `NSUserActivity` (`com.gtmux.app.view-pane`) carrying non-secret target metadata (`serverId`, `paneId`, optional display hint) whenever a user views a pane in iOS/iPadOS `DetailScreen` or focuses a pane in macOS `Gtmux.app`.
- Handle incoming Handoff activities on macOS `Gtmux.app` by verifying `serverId` matches this host (or routing to the paired remote web/desktop view) and jumping straight to the target pane via `gtmux focus`.
- Handle incoming Handoff activities on iOS/iPadOS by resolving the paired server matching `serverId` and navigating directly to `DetailScreen` for `paneId`.

## Open Design Questions
1. **Directions**: Start with **iPhone/iPad → Mac** first (highest daily value when returning to desk), or ship bidirectional **Mac ↔ iPhone/iPad** together?
2. **Remote host mismatch**: When Handoff arrives on Mac A for a pane living on remote Server B (paired in `remotes.json`), should Mac A open the remote pane in Web/Desktop view, open `gtmux attach` in terminal, or ignore?
3. **macOS foreground trigger**: Should macOS publish Handoff only when `Gtmux.app` desktop window is open, or also track the currently focused tmux pane while `Gtmux.app` runs in the menu bar?

## Surfaces
- **CLI / terminal**: No new CLI commands required; macOS Handoff receiver reuses existing `gtmux focus` pane jump.
- **macOS menubar**: Register `NSUserActivityTypes` in `Info.plist`, receive incoming Handoff via `NSApplicationDelegate`, verify `serverId`, and focus the target pane (plus optional outbound activity publishing).
- **phone (iOS / Android)**: iOS publishes `NSUserActivity` from `DetailScreen` and receives incoming Handoff to open the matching paired server/pane; Android is N/A (Apple Continuity protocol is iOS/macOS-only).
- **iPad**: Same iOS Continuity publishing and receiving inside SplitShell/DetailScreen.
- **Web**: N/A (browser tabs do not participate in native `NSUserActivity` Handoff without universal links; out of scope for v1).
