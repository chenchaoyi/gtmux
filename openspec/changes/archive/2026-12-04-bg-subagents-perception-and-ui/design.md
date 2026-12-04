# Design: Parallel Subagent & Background-Work Perception and UI

## 1. Backward-Compatible Multi-Item Background Marker (`internal/state`)
- `BackgroundItem{Kind string, Label string, Detail string}` represents one in-flight item (`Kind`: `"subagent"` or `"task"`).
- `WriteBackgroundItems(pane, count, label, items)` writes JSON `{"count":N,"label":"...","items":[...]}` when `len(items) > 0`, else falls back to legacy `<count>\t<label>`.
- `ReadBackgroundDetail(pane)` accepts both JSON and legacy TSV markers; `ReadBackground(pane)` delegates to `ReadBackgroundDetail(pane)` so all existing callers and tests stay unchanged.

## 2. Antigravity Screen Parser & Reconciliation (`internal/radar/agy_bg.go`)
- `reAgyTasksFooter = (\d+)\s*task\(s\)\s*·\s*/tasks`
- `reAgySubagentsFooter = (\d+)\s*subagent\(s\)`
- In `parseAgyScreenBackground(frame)`:
  - Sum both counts (`taskCount + subagentCount`) from soft-wrap-joined tail lines.
  - Extract live items from the captured screen:
    - `● Agent(<kind>: <role>) · <detail>` (tolerate multi-line soft wrapping until next `● `, rule line, `? for shortcuts`, `>`, or blank line). Parse `kind="subagent"`, concise `label` (role name), and `detail` (activity/elapsed tail).
    - `● [HH:MM:SS] <cmd> running` → `kind="task"`, `label=<cmd>`.
  - `settledZero` is true ONLY when `totalCount == 0 && len(screenItems) == 0 && hasShortcuts && !turnActive`.
- In `reconcileAgyBackground`:
  - When `screenCount > 0` or `len(screenItems) > 0`, return `bg=true`, `count=max(screenCount, len(screenItems))`, merged items (preferring live screen items when available, otherwise hook items), and non-empty `bgText`.
  - When `bg && settledZero`, clear the stale disk marker.

## 3. Premature "Done" Notification Suppression (`internal/hook`, `internal/server`)
- In `internal/hook/hook.go`: on `event == "Stop"`, when `bgCount > 0`, suppress desktop `"done"` notifications (`act.notify.suppressed`, reason `background_running`).
- In `internal/server/completion.go`: in `hub.completionReady`, when `a.Bg` is true, return `false` without clearing `h.pendingDone[key]` or advancing `h.lastDone[key]`, so the push `"done"` alert waits until background work completes.

## 4. Cross-Platform `StatusBadge` & Parallel Items Presentation
- Triple-encoded badge for `status == "idle" && bg && !error`:
  - **Color**: Amber (`#F59E0B` / `ERRORED_COLOR` / `Theme.Status.errored`), never red (`waiting`) and never green (`idle` done).
  - **Shape**: Circle.
  - **Glyph**: Crisp white hourglass (`⧗` geometry in SVG on Mobile & Web; SF Symbol `hourglass` on macOS).
- Parallel items list in Mobile `ChatView` (`bgCard`) and Web Chat (`.chat-live`):
  - When `bg_items` has entries, render a compact vertical list of each item (`label` + optional `detail`), keeping tap-to-inspect live view intact.
  - When all `bg_items` have `kind === "subagent"`, use subagent-specific title (`⧗ N subagents running` / `⧗ N 个子代理并行运行中`); otherwise preserve existing background task wording (`⧗ N background tasks running` / `⧗ N 个后台任务运行中`).
