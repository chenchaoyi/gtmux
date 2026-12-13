# agent-radar (delta)

## ADDED Requirements

### Requirement: Host-persisted per-pane review flag state and dual-track triggers

The radar core SHALL persist per-pane review flags in `review-flags/<pane>` (`source: "auto" | "manual"`, `marked_at` epoch) via atomic `0600` private writes and emit optional `needs_review`, `review_source`, and `review_at` fields in `gtmux agents --json`. Unattended non-supervisor turns (`working → idle`, duration `>= 3s`) SHALL set `"auto"` without downgrading `"manual"`, while focus, send, or re-entering `working` SHALL auto-clear `"auto"` only. Dead panes SHALL be pruned.

#### Scenario: Auto-unread on unattended turn completion and manual persistence

- **WHEN** a non-supervisor pane completes a turn of at least 3 seconds while unfocused (`!tmux.Attended(pane)`)
- **THEN** `needs_review: true`, `review_source: "auto"`, and `review_at` are persisted and emitted in `gtmux agents --json`
- **AND** focusing the pane (`gtmux focus %pane`), sending a prompt, or re-entering `working` clears `"auto"` while preserving `"manual"`
- **AND** turns shorter than 3 seconds, attended turns, and supervisor (`role: "supervisor"`) turns are not auto-marked, and review flag transitions never emit HQ wake events or push notifications

### Requirement: CLI filtering and manual review flag controls

`gtmux agents` SHALL support `--unread` to filter to flagged sessions, `--mark-unread %pane` to set a manual review flag, `--mark-read %pane` to clear any review flag on that pane, and `--clear-all-unread` to clear all host review flags, while displaying an unread indicator in text output.

#### Scenario: CLI filter and mark/clear verbs

- **WHEN** the user runs `gtmux agents --mark-unread %12`, `gtmux agents --unread`, and `gtmux agents --mark-read %12`
- **THEN** `%12` is marked with `source: "manual"`, listed by `--unread`, and cleared by `--mark-read`
