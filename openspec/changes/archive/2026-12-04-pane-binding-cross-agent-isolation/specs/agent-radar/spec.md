## ADDED Requirements

### Requirement: Isolate pane conversation bindings, markers, and titles across agent switches
Live pane read endpoints, hook ownership rules, and radar classification SHALL verify that stored `resume` records, launchers, per-pane markers (`usagewarn`, `bg`, `turn-error`), and leftover `pane_title` glyphs belong to the pane's current live agent. Switching agents on a reused tmux locator SHALL never serve the prior agent's transcript, participant profile, launcher, or idle glyph classification.

#### Scenario: Newly started Antigravity pane in a locator previously used by Claude Code
- **WHEN** `Diting:0.0` holds a stale `resume` record with `agent: "claude"` and a fresh `agy` process starts in that pane
- **THEN** `/api/transcript` and `/api/participant-profile` refuse the mismatched Claude record (`ErrConversationUnassociated` / `ErrUnverified`) instead of leaking Claude's conversation
- **AND** `ownsPane` allows Antigravity to displace the Claude record without inheriting Claude's launcher

#### Scenario: Stale Claude title does not override a newly launched agent in radar
- **WHEN** a pane has leftover `pane_title: "✳ Old Claude task"` or `"⠋ Claude Code"` while running `agy` or `codex`
- **THEN** radar identifies the live agent from the process command/subtree and does not apply Claude's `✳` idle marker to a non-Claude agent
