# Design: Antigravity (`agy`) Background-Running Task Indicator

## Architecture

1. **Hook Fast-Path (`internal/hook/agy.go` + `internal/hook/hook.go`)**
   - Antigravity's `Stop` hook payload (`StopHookArgs`) carries `fullyIdle` (`true` when all background tasks and subagents are done) plus `transcriptPath` / `conversationId`.
   - When `fullyIdle` is `true`, `summarizeAgyBackground` returns `(0, "")`, clearing `state.WriteBackground(pane, 0, "")`.
   - When `fullyIdle` is explicitly `false` (or omitted while the latest turn in `transcript.jsonl` launched background tasks/subagents not yet closed in that turn), `summarizeAgyBackground` scans the bounded tail (last 64 KiB) of `transcript.jsonl` from the most recent `USER_INPUT` onward, tracking `Tool is running as a background task with task id:` / `Created the following subagent:` minus `SYSTEM_MESSAGE` completions and `manage_task`/`manage_subagents` kills, formatting the command/role with `firstMeaningfulCommand`.

2. **Radar Live-Screen Backstop (`internal/radar/agy_bg.go` + `internal/radar/agents.go`)**
   - `GatherAgents` already captures the pane frame for `agy` approval-menu detection (`capture(id)`), so checking the live `agy` TUI adds zero `tmux` subprocess calls.
   - `parseAgyScreenBackground(frame)` extracts the live count from `agy`'s status footer (`<N> task(s) · /tasks`, tolerant of soft line wraps across narrow panes) and reconstructs the `● [HH:MM:SS] <cmd> running` summary above the composer.
   - When the screen reports `N > 0`, `radar` sets `Bg = true`, `BgCount = N`, and prefers a non-empty hook `BgText` (unwrapped command) before falling back to the screen-parsed command.
   - When `bg/<pane>` had a marker (`n > 0`) but the captured `agy` TUI positively shows an idle composer/footer with zero `task(s) · /tasks`, `radar` clears `state.ClearBackground(id)` so finished or `/tasks`-killed background jobs never leave a stuck `⧗` badge.

3. **Mobile Detail Header Parity (`mobileapp/src/screens/DetailScreen.tsx`)**
   - `AgentRow`, `MenuView.swift`, Web `app.js`, and `gtmux agents` already consume `bg`, `bg_count`, and `bg_text`. `DetailScreen` now formats its header status segment with `detailHeaderStatusText(live, lang)` (`⧗ in the background` / `⧗ 后台运行中` when `live.bg && !live.error`) and appends `⧗ ${live.bg_text}` to the tap-to-expand title alert.
