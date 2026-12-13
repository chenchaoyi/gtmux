# Session Review Flag — Design

## Architecture & State Storage
- Register `"review-flags": "panes"` in `internal/state/layout.go`'s `groupedStores` and add `ReviewFlagsDir()` / `ReviewFlagPath(pane)` in `internal/state/state.go`.
- Include `"review-flags"` in `panePlainDirs` and `ReapOrphanTurnMarkers` so dead tmux panes have their review flags automatically pruned.
- Implement `internal/radar/reviewflag.go`:
  - Per-pane private JSON file (`0600`, atomic via `state.WritePrivateFile`):
    ```json
    {"source":"auto"|"manual","marked_at":1700000000}
    ```
  - Validate pane IDs strictly with `state.IsPaneID` (`^%[0-9]+$`).
  - `MarkReviewFlag(pane, source, now)`: if `source == "auto"` and an existing flag has `source == "manual"`, preserve `"manual"` (never downgrade).
  - `AutoClearReviewFlag(pane)`: removes the file only if `source == "auto"`; returns `(changed bool, err error)`.
  - `ClearReviewFlag(pane)`: removes the file regardless of source.
  - `ClearAllReviewFlags()`: removes all pane flag files in `ReviewFlagsDir()`.
  - `ReadReviewFlags(livePanes)`: loads all valid pane flags; when `livePanes != nil && len(livePanes) > 0`, prunes entries not in `livePanes`.
  - `RecordTurnCompletion(pane, isSupervisor, attended, workedSec, now)`: sets `"auto"` only when `!isSupervisor && !attended && workedSec >= 3`.
- Extend `radar.Pane` and `radar.agentJSON` with:
  - `NeedsReview bool` (`needs_review,omitempty`)
  - `ReviewSource string` (`review_source,omitempty`)
  - `ReviewAt int64` (`review_at,omitempty`)
- Populate these fields in `gatherAgentsScoped` (passing `livePanes` on full scans and `nil` on single-pane scans so partial scans never prune other panes).

## Automatic Lifecycle Triggers (Zero HQ / Push Side Effects)
- **Hook (`internal/hook/hook.go`)**:
  - On `Stop`: using the pre-cleared `ActivePath(pane)` mtime (`turnStartTime`), if `activePresent`, determine `isSupervisor` (`_, isHQ := hqpane.FindOther(pane)`), `attended := tmux.Attended(pane)`, and `workedSec := now.Sub(turnStartTime).Seconds()`, and call `radar.RecordTurnCompletion(pane, isHQ, attended, workedSec, now)`.
  - On `UserPromptSubmit`: call `radar.AutoClearReviewFlag(pane)`.
  - Never emits HQ wake events, journal alarms, or push notifications.
- **Serve Sampler (`internal/app/serve.go`)**:
  - Track per-pane previous status and `workingSince` in a lightweight mutex-guarded tracker invoked from `serveAgentStatuses()`:
    - On `working → idle` (non-supervisor, worked duration `>= 3s`, `!tmux.Attended(pane)`), call `radar.RecordTurnCompletion(...)` (covers hookless agents).
    - On entering `working`, call `radar.AutoClearReviewFlag(pane)`.
    - When a pane currently carries `NeedsReview && ReviewSource == "auto"` and `tmux.Attended(pane)` is true, call `radar.AutoClearReviewFlag(pane)` so local tmux focus clears auto-unread immediately.
- **Focus & Send (`internal/app/focus.go`, `internal/app/send.go`, `internal/app/serve.go`)**:
  - `gtmux focus %pane` (and `serve` Focus handler) calls `radar.AutoClearReviewFlag(pane)`.
  - `gtmux send` and `POST /api/send` call `radar.AutoClearReviewFlag(pane)`.

## HTTP API & Guest Isolation
- Add `POST /api/review-flag` in `internal/server/server.go` and classify it as `"review_flag"` in `internal/server/access.go` + `internal/diag/access.go`.
- Request JSON: `{"pane":"%12","action":"mark"|"clear"|"auto_clear"|"clear_all"}`.
- Reject `scopeGuest` with `403 Forbidden`; reject non-POST with `405 Method Not Allowed`; validate `action` and `pane` (`state.IsPaneID` for non-`clear_all` actions) with `400 Bad Request`.
- On success, bump the SSE `agents` revision (`s.hub.bumpAgents()`) and return `200 {"ok":true}`.
- Include `NeedsReview`, `ReviewSource`, `ReviewAt` on `server.AgentStatus` so CLI/hook mutations also trigger SSE `agents` refreshes without triggering any push/alert transitions.
- Strip `needs_review`, `review_source`, and `review_at` in `filterAgentsForGuest`.
- Owner-only `/api/remote/<id>/api/review-flag` works automatically via `handleRemoteProxy`.

## Cross-Surface UI Placement & Craft
- **Grouping invariant (all UI surfaces)**:
  - Section order: `Waiting` → `Needs review` (dynamic, hidden when empty) → `Working` → `Idle` → `Running` (plus existing `Errored`/`Native`/`Watched` slots preserved).
  - Non-waiting, non-working panes (`idle` / `running`, and non-errored or errored depending on surface — specifically lifting `idle`/`running` panes with `needs_review == true`, excluding `waiting`/`working`/supervisor) move into `Needs review` sorted by `review_at` descending so no pane appears in two sections.
  - `waiting` and `working` panes remain in their real-time liveness sections and display a subtle badge (`auto` accent dot or `manual` bookmark icon) when `needs_review` is set.
- **Visual distinction**:
  - `"auto"`: crisp teal/blue accent dot (e.g. `#06B6D4` / `#0EA5E9` / accent token — never red or amber).
  - `"manual"`: crisp vector bookmark icon (`bookmark.fill` SF Symbol >= 12pt on macOS; `>= 14px` SVG stroke icon on Web and Mobile).
- **UI Craft**:
  - All fold chevrons, bookmark buttons, and badges use vector icons (`>= 14px` on Web/Mobile, `>= 12pt` SF Symbols on macOS), symmetric 4px-scale padding, and visible hover/focus/active states across dark and light themes.
