# Proposal: Antigravity (`agy`) Background-Running Task Indicator

## Why

When an Antigravity (`agy`) turn finishes while background commands (`run_command`, `schedule`, `run_workflow`) or subagents remain running, `agy` transitions to `idle` even though background work is still in flight. Unlike Claude Code (`background_tasks` → amber `⧗` modifier + command summary), `gtmux` previously cleared `bg/<pane>` on every `agy` `Stop` hook, leaving list rows and the mobile session header showing plain `idle` with no indication that background processes are running.

## What Changes

- Parse `fullyIdle` and `transcriptPath` from Antigravity's `Stop` hook payload (`StopHookArgs`): clear `bg/<pane>` when `fullyIdle: true`, and stamp `bg/<pane>` with active task count and command/role summary from the latest turn's `transcript.jsonl` entries when `fullyIdle: false` (or when unclosed turn tasks remain).
- Reconcile idle `agy` panes in `internal/radar` against `agy`'s live TUI task footer (`N task(s) · /tasks`) and `● [HH:MM:SS] … running` rows so already-idle sessions surface live counts/commands and clear stale markers automatically when tasks finish without starting a new turn.
- Surface the `⧗ in the background` / `⧗ 后台运行中` modifier and command detail in the mobile `DetailScreen` header subtitle alongside existing CLI, Mobile, iPad, macOS Menu-Bar, and Web list rows.

## Surfaces

- **Terminal**: `gtmux agents` and `gtmux digest` display `⧗ background running` / `⧗ 后台运行中` and the background command for idle `agy` panes with in-flight tasks.
- **Menu-Bar App**: `Gtmux.app` popover rows show the amber `⧗` modifier and background task label on idle `agy` sessions.
- **Phone**: `AgentRow`, `RowSheet`, and `DetailScreen` header subtitle display `⧗ in the background` / `⧗ 后台运行中` and the running command.
- **iPad**: Split-view sidebar `AgentRow` and `DetailView` header subtitle display the `⧗` background-running state and command.
- **Web**: Radar and Workbench tree rows render the `⧗` modifier and `bg_text` summary for idle `agy` sessions.
