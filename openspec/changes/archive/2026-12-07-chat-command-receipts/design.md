# Design: Chat Slash-Command Execution Receipts & Display

## Architecture
Two complementary paths ensure users always see immediate, truthful feedback in Chat when running slash commands:

1. **Persisted transcript command turns (Claude Code logs)**:
   - `transcript.Turn` gains `Kind string \`json:"kind,omitempty"\``. Normal turns keep `Kind == ""`.
   - `claudeStep` detects `<command-name>` (plus optional `<command-args>`) in non-meta `user` records and opens a `Turn{Kind: "command", Prompt: cmdLine, Time: ts}`.
   - Subsequent `<local-command-stdout>` / `<local-command-stderr>` records strip ANSI escapes and attach to the active `Kind == "command"` turn as `Response` (and single text `Segment`).
   - `CleanUserPrompt` and `ClassifyUserPrompt` remain untouched so hooks, HQ wake goals, and transcript mining preserve their exact semantics.

2. **Real-time command receipts (`POST /api/command`)**:
   - `server.InputReceipt` gains additive `Command string \`json:"command,omitempty"\`` and `Output string \`json:"output,omitempty"\``.
   - In `runPaneCommand` / `runSlashCommandForPane`, gtmux snapshots plain pane text before typing the command, executes the command, settles briefly (gated by `sendSettle` so tests stay fast), captures post-command pane text, and extracts new non-chrome output lines via a pure helper `extractCommandOutput(before, after, slashLine)`.
   - `extractCommandOutput` strips ANSI codes, ignores TUI dividers/prompt chrome, locates the newly echoed command or delta suffix, removes decorative tree prefixes (`└ `, `╰ `, `⎿ `), and bounds output to 6 lines / 600 runes.
   - Skill invocations (`kind: "skill"`) continue to use normal optimistic prompt handoff without emitting a command receipt.

3. **Mobile & Web Chat presentation**:
   - Both persisted `turn.kind === 'command'` turns and in-session `ChatCommandReceipt` items render as a calm, monochrome lightweight system/command row (`> /command` + indented output, collapsible above 3 lines) rather than a full user/agent chat bubble.
   - Live receipts deduplicate against persisted `turn.kind === 'command'` turns with matching normalized command line once the transcript catches up.
   - When `kind === 'tui'` (or an interactive picker command like `/model`, `/resume`, `/permissions`, `/approvals`), Mobile opens `chatLiveOpen` and Web opens the live disclosure panel so users can immediately interact with the TUI menu without manually switching tabs.
