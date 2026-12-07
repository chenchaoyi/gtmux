# chat-transcript Specification

## ADDED Requirements

### Requirement: Claude prompt-expanding slash commands promote to full turns and preserve local output
When a Claude transcript entry opens a `Kind: "command"` turn from `<command-name>`, the parser MUST preserve any `<local-command-stdout>` and `<local-command-stderr>` carried in the same message (joining both non-empty outputs when paired), and MUST clear `Kind` to a normal conversational turn as soon as an assistant message emits text or tool steps.

#### Scenario: Prompt-expanding slash skill becomes a conversational turn
- **WHEN** a Claude user entry carries `<command-name>/review</command-name>` followed by an assistant message with tool steps and Markdown prose
- **THEN** the parsed turn clears `Kind` so tool steps and Markdown prose render normally and conversation ownership checks recognize it as a conversation turn

#### Scenario: Local command stdout and stderr in same message are preserved
- **WHEN** a Claude user entry carries `<command-name>/cost</command-name>` with `<local-command-stdout></local-command-stdout>` and `<local-command-stderr>Quota warning</local-command-stderr>`
- **THEN** the parsed turn keeps `Kind: "command"` and includes `Quota warning` as its output

### Requirement: Command output extraction strips unchanged footers and interactive TUI receipts expose Terminal access
Command output extractors MUST strip unchanged trailing status-bar lines and MUST NOT dump ancient scrollback without a pre-command anchor or command echo. Interactive TUI receipts on Web and Mobile MUST expose `"Terminal ›"` alongside an idempotent `"Live view ›"`, Web late send-status confirmation MUST settle failed receipts, and deduplication MUST track persisted command counts.

#### Scenario: Persistent status bar is excluded from extracted command output
- **WHEN** `before` and `after` pane captures share an identical trailing status footer with new command output inserted above it
- **THEN** the extracted output contains only the new command output and omits the unchanged status footer

#### Scenario: Interactive TUI receipt offers both Live view and Terminal
- **WHEN** a user runs an interactive TUI slash command such as `/model` from Chat on Mobile or Web (including a Workbench tile)
- **THEN** the command receipt offers an idempotent `"Live view ›"` button and a `"Terminal ›"` button to switch into interactive terminal control
