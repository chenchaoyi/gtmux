# Proposal: Transient Command Receipt Lifecycle & Accurate Interactive TUI Classification

## Why
When executing non-Claude slash commands (such as `/rename objectionable website` on Codex, Antigravity, or OpenCode) from Chat on Mobile or Web, the completed command receipt card stayed pinned permanently at the very bottom of the conversation below subsequent user prompts and agent responses, because non-Claude harnesses do not persist `kind: "command"` turns into disk transcripts. In addition, `internal/panecommands` stamped `interactive_tui: true` on all `kind: "tui"` built-ins (including one-shot and prompt-bearing commands like `/rename`, `/status`, `/cost`, `/plan`, `/goal`), and Web/Mobile treated every `kind === "tui"` command as an interactive picker—causing `/rename <title>` to pop open Live view and display `Live view ›  Terminal ›` links.

## What Changes
- **Accurate interactive TUI picker classification (`internal/panecommands` + Mobile + Web)**:
  - Restrict `InteractiveTUI: true` in `internal/panecommands` to genuine interactive terminal pickers (`/model`, `/models`, `/resume`, `/rewind`, `/permissions`, `/approvals`, `/sessions`) while keeping `Kind: "tui"` for TUI keystroke execution.
  - Update Mobile `isInteractiveCommand` and Web `isInteractiveSlashCommand` so one-shot or argument-bearing slash commands (such as `/rename <name>`, `/status`, `/cost`, `/plan`) do not open Live view or attach `Live view ›` / `Terminal ›` picker chrome, even against older servers.
- **Transient completed command receipt lifecycle (Mobile + Web Chat)**:
  - Automatically retire `status === "done"` live command receipts after an 8-second reading window (`COMMAND_RECEIPT_DONE_TTL_MS = 8000`), pausing expiry while a multi-line receipt output is expanded (`Show all`).
  - Immediately retire `status === "done"` live command receipts when newer conversational turns arrive, when the user sends a new chat prompt, or when the user executes a subsequent slash command, so completed command cards never stack or float below newer messages.
  - Expose an explicit `>= 14px` stroke vector close (`×`) button on settled (`done` / `failed`) live command receipts (`chat-command-dismiss`) for immediate one-tap dismissal while keeping historical persisted `kind: "command"` transcript rows untouched.

## Surfaces
- **terminal**: Unaffected; `gtmux` CLI and `POST /api/command` continue routing `kind: "tui"` slash commands via TUI keystrokes.
- **menubar**: Unaffected; macOS menu-bar popover and Command Deck do not render Chat slash-command receipt cards.
- **phone**: Mobile `DetailScreen` / `ChatView` retires completed transient command receipts on TTL, newer turns, or next prompt/command, exposes a one-tap vector dismiss control on settled live receipts, and no longer treats one-shot commands like `/rename <name>` as interactive TUI pickers.
- **iPad**: Shares the Mobile `DetailScreen` / `ChatView` implementation (including Duo workbench split mode) with identical receipt retirement, dismiss button, and TUI classification behavior.
- **Web**: Focus Chat and Multi-Session Workbench tiles mirror Mobile's exact 8-second TTL (paused while expanded), turn/prompt/command supersede retirement, `uiIcon('close')` dismiss button, empty-state reconciliation, and interactive TUI picker classification.
