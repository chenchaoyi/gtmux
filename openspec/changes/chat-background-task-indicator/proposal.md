# Change: Surface In-Flight Background Tasks in Conversation View

## Why

When an agent (such as Antigravity or Claude Code) has a long-running background task in flight (for example a CI watch command shown in Antigravity's TUI as `● [10:25:42] ... running` and `1 task(s) · /tasks`), users reading the conversation view on iPhone, iPad, or Web see nothing below the latest assistant bubble—leaving it unclear whether background work is still running. Investigation revealed two gaps:

1. `internal/radar/agents.go` only populated `bg`, `bg_count`, and `bg_text` inside `case "idle":`, omitting live background task metadata whenever the pane is `working` or `waiting`.
2. Neither Mobile (`ChatView.tsx`) nor Web (`internal/server/web/app.js`) renders an inline background-task indicator at the bottom of the conversation when `agent.bg` is true.

## What Changes

- **Radar backend (`internal/radar/agents.go`)**: Populate `bg`, `bg_count`, and `bg_text` across active pane states (`idle`, `working`, `waiting`) without altering the primary status or prematurely clearing markers during active turns.
- **Mobile conversation view (`mobileapp/src/ui/ChatView.tsx`, `mobileapp/src/constants/testIds.ts`)**: Render a compact amber-accented background-task bar (`⧗`) right below the latest turn whenever `agent.bg` is true (in both `idle` and `working`), showing the task count and `bg_text` summary, and opening Live View on tap when live pane inspection is available.
- **Web conversation view (`internal/server/web/app.js`, `internal/server/web/style.css`)**: Keep the bottom conversation live strip visible when `agent.bg` is true even while `idle`, show the amber `⧗` background-task label and `bg_text` summary in both `idle + bg` and `working + bg`, and let users toggle live terminal output directly from the strip.

## Surfaces

- **Terminal / CLI**: `gtmux agents --json` now carries `bg`, `bg_count`, and `bg_text` during `working` and `waiting` (in addition to `idle`) when live background tasks are detected; primary status remains unchanged.
- **macOS menu-bar**: Existing `AgentRowView` and `CommandPalette` already render the amber `⧗` pill and `bgText` independently of section status, so `working + bg` rows automatically surface background tasks while staying in the Working section.
- **Phone**: Conversation view shows a compact amber background-task bar below the latest turn whenever `agent.bg` is true; tapping opens Live View when inspectable.
- **iPad**: Same conversation background-task bar inside the split/full-screen reading column, keeping the amber modifier distinct from `waiting` red.
- **Web**: Conversation bottom live strip displays the amber background-task indicator and summary in both `idle + bg` and `working + bg`, expanding live terminal output on click.

## Impact

- Affected specs: `agent-radar`, `mobile-chat-view`, `browser-mirror`.
- Affected code: `internal/radar/agents.go`, `internal/radar/agy_bg_test.go`, `mobileapp/src/constants/testIds.ts`, `mobileapp/src/ui/ChatView.tsx`, `mobileapp/src/ui/ChatView.backgroundTask.test.tsx`, `internal/server/web/app.js`, `internal/server/web/style.css`, `internal/server/web/app.test.cjs`.
