# Design: Conversation Background Task Indicator

## Architecture & Data Flow

1. **Radar (`internal/radar/agents.go`)**:
   - Move the background-work block (`state.ReadBackground(id)` + `reconcileAgyBackground(id, capture(id), ...)`) out of `case "idle":` to run after the `switch status` block for `status == "idle" || status == "working" || status == "waiting"` (inside `if !nativeLifecycle`).
   - Primary `status` is never mutated by background metadata.
   - `parseAgyScreenBackground` already requires `hasShortcuts && !turnActive` (`!strings.Contains(joinedTail, "esc to cancel")`) for `settledZero`, so active turns never prematurely clear on-disk markers.
   - Hook behavior (`TestRunNextTurnClearsBackgroundMarker`) remains unchanged: `UserPromptSubmit` still clears stale on-disk markers from a prior turn, while live TUI inspection (such as Antigravity's `N task(s) · /tasks` footer and `● [HH:MM:SS] ... running` banner) immediately reports active background tasks during `working` and `waiting`.

2. **Mobile (`mobileapp/src/ui/ChatView.tsx`)**:
   - Add `TestIds.detail.chatBackground = 'detail-chat-background'`.
   - Render a compact amber-accented row (`ERRORED_COLOR` `#F59E0B`, never `waiting` red) directly after `{turnsTree}` whenever `agent.bg && !liveOverlay`.
   - Display:
     - Header: `⧗ 后台任务运行中` / `⧗ N 个后台任务运行中` (`en`: `⧗ Background task running` / `⧗ N background tasks running`).
     - Detail line (when `agent.bg_text` is non-empty): monospace/muted `bg_text` clamped to 2 lines with tail ellipsis so the running command or subagent description is legible without crowding the reading canvas.
     - Action cue: when `inspectAvailable` is true, make the row pressable to invoke `toggleLiveOverlay()` and show a compact `查看实时画面` / `Live view` disclosure cue when `status !== 'working'` (avoiding duplicate cues when `LiveProgress` is directly underneath during `working`).
   - When `LiveProgress` opens while `status !== 'working' && agent.bg`, pass the background-running label instead of plain `idle` so the expanded overlay reflects why live output is being inspected.

3. **Web (`internal/server/web/app.js`, `internal/server/web/style.css`)**:
   - Update `syncChatLive(host, agent, valid)` so the `.chat-live` strip stays mounted whenever `working || !!agent.bg || state.open`.
   - Add a `panel.bgBadge` / `panel.bgDetail` slot inside `.live-summary` and toggle `panel.dataset.bg = '1'` when `agent.bg` is true.
   - When `status !== 'working' && agent.bg`, render the amber `⧗` dot and background-running status label plus truncated `bg_text`, and keep the collapsed strip mounted after collapsing Live View until `agent.bg` clears.
   - When `status === 'working' && agent.bg`, keep the cyan working label + clock and show a compact amber `⧗` background summary inline in `.live-summary`.
