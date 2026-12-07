# Change: Chat Slash-Command Execution Receipts & Display

## Why
When a user runs a local slash command (such as `/rename`, `/status`, `/cost`, `/context`, `/compact`, or `/model`) from Chat view in the mobile app or Web browser, the input clears and nothing appears in the Chat timeline. For agents that do not write local commands to `transcript.jsonl` (such as Antigravity) or whose `<command-name>` / `<local-command-stdout>` wrappers are dropped by the transcript reader (Claude Code), users have to switch to Terminal view just to see whether the command ran or what it printed.

## What Changes
- **Persisted local command turns (`internal/transcript`)**: Add an additive `kind` field (`"command"`) on `transcript.Turn` and preserve Claude local slash command invocations (`<command-name>` + `<command-args>`) paired with their `<local-command-stdout>` / `<local-command-stderr>` output as lightweight command turns, without changing `CleanUserPrompt` or `ClassifyUserPrompt` used by hooks, HQ goals, and mining.
- **Server-side command output extraction (`internal/app`, `internal/server`)**: Extend `InputReceipt` with additive `command` and `output` fields populated on `POST /api/command` by diffing pre-command vs post-command pane text (stripping ANSI escapes, TUI chrome, and tree-prefix markers, bounded in lines/bytes).
- **Mobile & Web Chat command event rows + TUI live handoff**: Render both persisted `kind: "command"` turns and live session command receipts as calm, lightweight command rows (`> /cmd` + indented output, collapsible when long) distinct from conversation bubbles; fall back to client-side pane diff when talking to older servers; auto-open Live View / live disclosure when executing interactive `tui` commands (`/model`, `/resume`, `/permissions`, `/approvals`).

## Capabilities
### Modified Capabilities
- `chat-transcript`: Local slash commands and execution receipts render in Chat timelines across Mobile and Web.

## Surfaces
- **Terminal / CLI**: Unchanged TUI execution; `gtmux transcript` JSON gains additive `kind: "command"` on parsed local command turns while preserving `CleanUserPrompt` / `ClassifyUserPrompt`.
- **macOS Menubar**: Continues reading `transcript.Turn` safely (additive `kind` field is backward-compatible).
- **Phone (iOS / Android)**: Chat view displays lightweight command execution rows (pending → done with output / failed) and auto-opens Live View for interactive `tui` commands.
- **iPad**: Same Chat command receipt rows and interactive TUI live handoff in the regular shell.
- **Web**: Single-pane Chat and workbench tile Chat render persisted `kind: "command"` turns, live command receipts from `POST /api/command`, and auto-expand live disclosure for interactive `tui` commands.

## Impact
- `internal/transcript/transcript.go`, `internal/transcript/claude.go`
- `internal/server/server.go`, `internal/server/commands.go`, `internal/app/serve.go`
- `mobileapp/src/api/client.ts`, `mobileapp/src/screens/DetailScreen.tsx`, `mobileapp/src/ui/ChatView.tsx`, `mobileapp/src/ui/commandReceipt.ts`
- `internal/server/web/app.js`, `internal/server/web/style.css`
