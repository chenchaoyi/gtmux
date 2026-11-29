## ADDED Requirements

### Requirement: Antigravity background-running idle modifier

When an Antigravity (`agy`) turn settles to `idle` while background tasks or subagents remain running (`Stop` hook `fullyIdle: false` or live `N task(s) · /tasks` TUI indicator), `gtmux` SHALL populate `bg`, `bg_count`, and `bg_text` on the idle row and clear the modifier once `fullyIdle: true` arrives or the idle `agy` TUI shows zero running tasks.

#### Scenario: Antigravity finishes a turn with a background command still running

- **WHEN** `agy` emits `Stop` with `fullyIdle: false` (or displays `1 task(s) · /tasks` with a `● [HH:MM:SS] … running` banner at its idle prompt)
- **THEN** `GatherAgents` marks the idle `agy` row with `bg: true`, `bg_count: 1`, and the command summary in `bg_text`, and clears `bg` once all tasks complete
