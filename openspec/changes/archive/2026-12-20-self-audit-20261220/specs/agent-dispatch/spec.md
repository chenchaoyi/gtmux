## ADDED Requirements

### Requirement: Codex dispatch verification re-resolves live binding after prompt submission
`dispatchbridge.DispatchIO` SHALL lazily re-query `resume.LoadLive` when a Codex pane had no bound `codexSession` prior to `Deliver` so that a freshly spawned Codex session that binds on its first prompt submission is confirmed by its hook event rather than falling back to screen-only failure.

#### Scenario: Freshly spawned Codex pane binds during delivery
- **WHEN** `gtmux spawn --agent codex` delivers the initial task carrying `[gtmux session binding]` to a pane whose `resume.LoadLive` was empty before submission, and the Codex hook writes the live binding and `UserPromptSubmit` event
- **THEN** `DispatchIO.Events` re-resolves the newly bound Codex session ID and returns the matching hook event so delivery settles as confirmed

### Requirement: Literal tmux text delivery preserves semicolons and leading dashes
`tmux.SendText` SHALL pass `--` before literal text arguments and escape trailing `;` tokens so payloads starting with `-` or ending with `;` are delivered verbatim without `tmux` command-separator truncation or flag misparsing.

#### Scenario: Sending literal text beginning with a dash or ending with a semicolon
- **WHEN** `tmux.SendText` delivers `-n` or `echo ok;` to a target pane
- **THEN** `tmux send-keys -l` receives `--` before the escaped literal argument and types the exact characters into the pane
