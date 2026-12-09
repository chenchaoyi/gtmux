## ADDED Requirements

### Requirement: Persisted local slash-command turns in Claude transcripts
The transcript parser SHALL emit Claude local slash command invocations (`<command-name>` with optional `<command-args>`) as turns with `kind: "command"` and attach paired `<local-command-stdout>` or `<local-command-stderr>` text (ANSI-stripped) as the turn's response, while keeping `CleanUserPrompt` and `ClassifyUserPrompt` unchanged.

#### Scenario: Claude /rename and stdout parse as a command turn
- **WHEN** a Claude JSONL log contains a user `<command-name>/rename</command-name>` record followed by `<local-command-stdout>Conversation renamed to: demo</local-command-stdout>`
- **THEN** `transcript.Load` returns a `Turn` with `kind: "command"`, `prompt: "/rename"`, and `response: "Conversation renamed to: demo"`, while `CleanUserPrompt` still returns `("", false)`.

### Requirement: Server command execution receipts include command and extracted pane output
`POST /api/command` SHALL return additive `command` and `output` fields on `delivery` for non-skill slash commands by diffing pre-command and post-command pane text, stripping ANSI escapes and TUI chrome, and bounding output size.

#### Scenario: Running /rename returns command and extracted output
- **WHEN** a client sends `POST /api/command` for `/rename gtmux general dev` and the pane prints `└ Conversation renamed to: gtmux general dev`
- **THEN** `delivery.command` equals `/rename gtmux general dev` and `delivery.output` contains `Conversation renamed to: gtmux general dev`.

### Requirement: Mobile and Web Chat display lightweight command rows and TUI live handoff
Mobile and Web Chat views SHALL render persisted `kind: "command"` turns and live `POST /api/command` receipts as calm, lightweight command rows distinct from normal conversation bubbles, deduplicate live receipts once persisted in transcript, and open the inline live terminal view for interactive `tui` commands.

#### Scenario: Running a local command in Chat shows immediate receipt and output
- **WHEN** a user runs `/rename demo` from Chat in Mobile or Web
- **THEN** Chat immediately shows a lightweight command row for `/rename demo` and updates it with the returned output (or error on refusal) without requiring a manual switch to Terminal.

#### Scenario: Running an interactive TUI command opens inline live view
- **WHEN** a user executes an interactive `tui` command such as `/model` from Chat
- **THEN** Chat records the command receipt and opens the inline live terminal disclosure so the picker is immediately visible.
