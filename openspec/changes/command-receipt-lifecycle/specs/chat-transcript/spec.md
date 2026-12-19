## MODIFIED Requirements

### Requirement: Mobile and Web Chat display lightweight command rows and TUI live handoff
Mobile and Web Chat views SHALL render persisted `kind: "command"` turns and live `POST /api/command` receipts as lightweight command rows distinct from chat bubbles, deduplicate persisted receipts, retire completed transient receipts after an 8s TTL (paused while expanded) or on newer conversation/prompt/command activity, expose a dismiss control on settled live receipts, and open inline live view only for interactive TUI pickers.

#### Scenario: Running a local command in Chat shows immediate receipt and output
- **WHEN** a user runs `/rename demo` from Chat in Mobile or Web
- **THEN** Chat immediately shows a lightweight command row for `/rename demo` and updates it with the returned output (or error on refusal) without opening inline live view or requiring a manual switch to Terminal.

#### Scenario: Running an interactive TUI command opens inline live view
- **WHEN** a user executes an interactive TUI picker command such as `/model` from Chat
- **THEN** Chat records the command receipt and opens the inline live terminal disclosure so the picker is immediately visible.

#### Scenario: Completed transient command receipts auto-retire and support manual dismiss
- **WHEN** a live slash-command receipt settles to `done` in Mobile or Web Chat without persisting a `kind: "command"` transcript turn
- **THEN** Chat retires the receipt automatically after 8 seconds (unless expanded) or immediately upon a newer conversation turn, user prompt submission, subsequent slash command, or tapping the receipt's dismiss button, while keeping `failed` receipts visible until dismissed.
