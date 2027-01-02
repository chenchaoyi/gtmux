# Terminal drivers and macOS verification

- **Terminal coupling** goes through the `internal/terminal.Terminal` interface
  (`FocusTab`/`IsViewing`/`OpenWindow`/`SpawnTabs`); `internal/ghostty.Driver`,
  `terminal.iterm2`, `terminal.cmux`, and `terminal.warp` are the impls (cmux
  uses its AppleScript dictionary for exact panel focus and workspace creation
  (its CLI socket can reject menu-bar callers); detect `CMUX_WORKSPACE_ID`
  before its `TERM_PROGRAM=ghostty`;
  Warp is BEST-EFFORT: no
  AppleScript dictionary — focus = `warp://session/<uuid>` when gtmux's own
  attach recorded the uuid into the tmux session env, else app-activate;
  restore/new via launch configs; its macOS process name is `stable`). `terminal.Active()` resolves the host
  driver via `detect.go` (`GTMUX_TERMINAL` override → `$TERM_PROGRAM` → tmux
  client process ancestry → Ghostty fallback). Callers
  (`focus`/`restore`/`new`/`hook`) use `terminal.Active()`, never a terminal
  package directly (except the still-deferred native `ghostty.FocusTerminalTab`).
  The radar side (`agents`/`overview`/notify) is tmux-only and terminal-agnostic.
- **Ghostty focus**: resolve pane and window IDs in one snapshot. Chain both
  selection commands with an active-pane readback. Compare the complete session
  name or its exact window separator by code point. A decorated-only match needs
  the Go fallback and an exact live title recheck. Select a tab reference, never
  its former index. To benchmark lookup without moving the desktop, remove the
  select and activate lines from a disposable script and verify against the same
  title set. Keep actual foreground activation as a separate check.
- **iTerm2 gotchas (verified on real iTerm2):** the AppleScript target is
  `"iTerm"` (NOT `"iTerm2"` — that loads no scripting dictionary), the macOS
  *process* name is `"iTerm2"`, and the iTerm session `name` carries the tmux
  title (often suffixed `" (tmux)"` → drivers prefix-match). iTerm2's AX window
  title is empty, so `IsViewing` asks iTerm directly (`frontmost` + current
  session `name`) instead of System Events. Add new terminals as drivers
  (kitty/WezTerm/Apple Terminal feasible; Alacritty not — no tabs/scripting) — see
  `docs/design/multi-agent-multi-terminal.md`.
- **Verifying the status item / popover on macOS** (screen capture is
  permission-blocked): query the accessibility tree, e.g. `osascript -e 'tell
  application "System Events" to get count of menu bar items of menu bar 1 of
  (first process whose name is "GtmuxBar")'`; or run the binary directly with
  `GTMUXBAR_DEBUG=1` (logs to stderr).
