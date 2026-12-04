# Change: Preserve parallel subagent background state, upgrade idle-bg status badges, and surface parallel items in session views

## Why
When an Antigravity (`agy`) session launches parallel subagents and yields its main composer turn (`Stop` with `fullyIdle: false`), two UX bugs combine to mislead the user into thinking the session is completely finished:
1. `internal/radar/agy_bg.go`'s `parseAgyScreenBackground` only recognizes `N task(s) · /tasks` and `● [HH:MM:SS] ... running`, ignoring Antigravity's `N subagent(s)` footer and `● Agent(...)` live rows. Seeing `? for shortcuts` without `task(s) · /tasks`, `reconcileAgyBackground` marks `settledZero = true` and actively calls `state.ClearBackground(paneID)`, wiping out the valid `bg` state written by the `Stop` hook.
2. Even when `bg: true` is preserved on an `idle` session, `StatusBadge` across Mobile, macOS menubar, and Web unconditionally renders a green checkmark (`✓`), visually saying "done", while `hook` / server completion alerts still fire premature `"done"` notifications. In addition, `/api/agents` only exposes a single scalar `bg_text`, so the session Chat view cannot list the parallel subagents or background commands currently in flight.

## What Changes
- **State & Hook (`internal/state`, `internal/hook`)**:
  - Add `state.BackgroundItem` (`kind`: `"subagent"` | `"task"`, `label`, `detail`) and `WriteBackgroundItems` / `ReadBackgroundDetail`, while preserving 100% backward compatibility with legacy `<count>\t<label>` markers and `WriteBackground` / `ReadBackground`.
  - Populate all in-flight subagents and background commands in `summarizeAgyBackground` and `summarizeBackground`.
  - Suppress premature desktop `"done"` notifications on `Stop` when `bgCount > 0` (`act.notify.suppressed`, reason `background_running`).
- **Radar & Server (`internal/radar`, `internal/server`, `internal/app`)**:
  - Update `parseAgyScreenBackground` and `reconcileAgyBackground` to recognize `N subagent(s)` (including narrow-viewport soft wraps such as `3 subage\nnt(s)`) and `● Agent(...) · <detail>` lines alongside `N task(s) · /tasks` and `● [HH:MM:SS]` lines, merging live screen items with hook items and only clearing on `settledZero` when neither tasks nor subagents are present.
  - Expose additive `bg_items` (`[]state.BackgroundItem`, `omitempty`) on `agentJSON` and propagate a comparable `BgSig` on `server.AgentStatus` so SSE updates whenever parallel items change.
  - Suppress premature server `"done"` completion alerts in `hub.completionReady` while `a.Bg` is true, keeping `pendingDone` armed until background work actually settles.
- **Cross-Platform Status Badge & Session Views (`mobileapp`, `macapp`, `internal/server/web`)**:
  - Upgrade `StatusBadge` (Mobile SVG, macOS SwiftUI, Web SVG) so `idle && bg && !error` renders an amber hourglass/in-progress badge instead of a green checkmark (`✓`), clearly separating "truly finished" from "composer free, background work running".
  - Decode `bg_items` across Mobile, Web, and macOS, and render structured parallel running lists inside Mobile `ChatView` (`bgCard`) and Web Chat live panel (`.chat-live`), with subagent-aware counts/copy (`⧗ 3 subagents running` / `⧗ 3 个子代理并行运行中`) and backward-compatible fallback to `bg_text`.

## Surfaces
- **Terminal / CLI**: `gtmux agents --json` emits additive `bg_items` when present; `gtmux hook` preserves multi-item background markers and suppresses premature `done` desktop alerts when `bgCount > 0`.
- **macOS Menu-bar App**: `AgentAvatar` / `StatusBadge` renders an amber hourglass badge for `idle + bg` instead of green checkmark; `AgentStore` decodes `bg_items` and surfaces concise multi-item tooltips/copy.
- **Phone (iOS / Android)**: `AgentRow` and `DetailScreen` `StatusBadge` show the amber background-running badge instead of green checkmark; `ChatView` renders the structured list of parallel subagents/background tasks inside the amber background card; `detailHeaderBg` shows subagent-aware labels and full multi-item alert details.
- **iPad**: Inherits the upgraded `StatusBadge`, header subtitle, and structured `ChatView` parallel-running card inside `SplitShell`.
- **Web**: `badgeSVG` renders the amber hourglass badge for `idle + bg`; Focus/Workbench Chat live panel renders the structured parallel items list with subagent-aware copy and fallback to `bg_text`.
