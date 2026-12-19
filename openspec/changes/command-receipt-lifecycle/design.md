# Design: Transient Command Receipt Lifecycle & Accurate Interactive TUI Classification

## Context
Live slash-command receipts (`ChatCommandReceipt` on Mobile, `commandReceipts[paneId]` on Web) were originally designed assuming the transcript would soon emit a matching `kind: "command"` turn and deduplicate the live card. While Claude Code logs `<command-name>` tags to JSONL, Codex, Antigravity, Kimi, Gemini, and OpenCode execute local TUI commands (`/rename`, `/status`, `/model`, `/approvals`) purely in memory without writing a `command` turn. As a result, completed receipts remained appended below all future conversation turns for the lifetime of the view.

At the same time, `BuiltinCommands` in `internal/panecommands/panecommands.go` used a single `addTUI` helper that set both `Kind: "tui"` (needed so `POST /api/command` types the slash command via TUI keystrokes rather than wrapping it as a chat prompt) and `InteractiveTUI: true` (intended only for full-screen/inline terminal pickers). Clients also checked `kind === 'tui'` directly, treating `/rename <title>` as an interactive picker.

## Decisions

### 1. Decouple `Kind: "tui"` delivery routing from `InteractiveTUI` picker UI
- `Kind: "tui"` continues to mean "deliver via TUI keystroke command execution".
- `InteractiveTUI` (`interactive_tui`) is `true` only for built-in commands that open an interactive terminal selector requiring arrow-key/Enter interaction: `/model`, `/models`, `/resume`, `/rewind`, `/permissions`, `/approvals`, `/sessions`.
- Client helpers (`isInteractiveCommand` in `mobileapp/src/ui/commandReceipt.ts` and `isInteractiveSlashCommand` in `internal/server/web/app.js`) treat any command invoked with inline arguments as non-interactive, recognize the canonical picker set, and reject known non-picker built-ins (`/rename`, `/status`, `/cost`, `/context`, `/diff`, `/plan`, `/review`, `/goal`, `/boost`, etc.) even if connected to an older `gtmux serve` binary that still stamps `interactive_tui: true`.

### 2. Multi-trigger lifecycle for live command receipts
Live `chat-command-receipt` rows follow clear state transitions:
- **`running`**: Always visible while `POST /api/command` is in flight.
- **`done`**:
  1. **Persisted deduplication**: Hidden immediately once a matching `kind: "command"` turn appears in `turns` (count-aware via `priorPersisted`).
  2. **Conversation advance**: Records `priorConversationalTurns` (count of turns with `kind !== "command"`) when created and `completedAt` when settled; hidden and pruned as soon as newer conversational turns arrive (`conversationalTurnCount(turns) > priorConversationalTurns` or a non-command turn timestamp exceeds `completedAt + 1000ms`), or when the user submits a new prompt or slash command in the pane.
  3. **Reading-window TTL (`8s`)**: Auto-expires `COMMAND_RECEIPT_DONE_TTL_MS = 8000` after `completedAt` via a single scoped `setTimeout` when unpinned. Toggling `Show all` on multi-line output sets `pinned = expanded` so a receipt never vanishes mid-read while expanded, and resumes TTL cleanup once collapsed.
  4. **Manual dismiss**: Settled live receipts (`done` or `failed`) render a `>= 14px` stroke vector close icon (`testID="chat-command-dismiss"` / `data-testid="chat-command-dismiss"`) in the header row for immediate removal.
- **`failed`**: Never auto-dismissed by TTL so delivery refusals (e.g. unsubmitted draft guard) remain legible until explicitly dismissed via `×`, superseded by a retry/late `send-status` confirmation, or cleared on pane switch.
- **Historical `kind: "command"` turns**: Rendered chronologically inside `turns` without `onDismiss` or TTL because they belong to the permanent transcript at their historical position rather than floating below new turns.
