# Design: Robust Restore Startup Verification and Structured Terminal Output

## Architecture

### 1. Batched Live-Process Snapshot (`internal/radar/driverkey.go`)

Add a read-only batched helper in `internal/radar`:

```go
type LivePaneAgent struct {
    Pane       string
    Loc        string
    Command    string
    DriverKey  string
}

func LivePaneAgents() map[string]LivePaneAgent
```

- Runs ONE `tmux list-panes -a -F "#{pane_id}\t#{session_name}:#{window_index}.#{pane_index}\t#{pane_pid}\t#{pane_current_command}"` and ONE `procSnapshot()`, then resolves each non-shell pane's agent driver key via the existing `driverKeyFromSubtree` + `driverKeyFromCommand` + `agentclient.ForPane` logic (with a clean `gtmux codex` fallback if the managed wrapper process itself is running and has not yet spawned its child).
- A pane matches an attempt `a` for `process-running` ONLY if:
  1. `a.IssueState == "pending"` (never `unknown` or `send-failed`),
  2. Live pane exists with exact `Pane == a.Pane` and `Loc == a.Loc`,
  3. `!radar.IsShellCommand(live.Command)`, and
  4. `agents.KeyForLabel(live.DriverKey) == agents.KeyForLabel(a.Record.Agent)` (or exact driver key match).

### 2. Two-Phase Serial Gate & Smart-Exit Settle (`internal/app/restore_serial.go`)

- `restoreSerialBudget = 1500 * time.Millisecond` remains bounded across the fleet so serial launch stays snappy.
- `restoreSettleBudget` becomes a package `var` defaulting to `8 * time.Second` (`restoreSettlePoll = 200 * time.Millisecond`, `restoreSettleMaxObservations = 50`).
- **Phase 1 (`g.run`)**:
  - Strictly serial: B cannot begin preparation until A's send, bounded pacing observation, and publication return.
  - When `confirmable` (`IssueState == "pending"`):
    - If `g.observe(pending)` succeeds → `State = "confirmed"`.
    - Else when `allowance` expires:
      - If `!agentConfirmsByHook(a.Record.Agent)` and `g.observeProcess(pending)` succeeds → `State = "process-running"`.
      - Else if `g.settleBudget > 0` → `State = "launching"` (calm progress, no premature timeout alarm).
      - Else → `State = "startup-timeout"`.
  - When NOT `confirmable` (`IssueState == "unknown"` or `"send-failed"`):
    - Never calls `g.observe` or `g.observeProcess`; finalizes `State = "startup-timeout"` immediately with `IssueState` intact and publishes before B starts.
- **Phase 2 (`g.settle`)**:
  - Selects only attempts where `a.IssueState == "pending"` and `(a.State == "launching" || a.State == "startup-timeout")`.
  - On each poll tick (refreshing the batched process snapshot at most once per tick):
    - If `g.observe(pending)` succeeds → `State = "confirmed"`, notify `onUpdate`, stop polling this pane.
    - Else if `!agentConfirmsByHook(a.Record.Agent)` and `g.observeProcess(pending)` succeeds → `State = "process-running"`, notify `onUpdate`, stop polling this pane.
  - Exits early as soon as `len(waiting) == 0` (all hook agents `confirmed` AND all non-hook agents `process-running`).
  - When the settle budget expires (or on cancellation):
    - For any remaining `waiting` pane:
      - If not cancelled and `g.observeProcess(pending)` succeeds → `State = "process-running"` (e.g. cold-booting Codex/Claude whose process is live and initializing), notify `onUpdate`.
      - Otherwise → finalize `State = "startup-timeout"`, notify `onUpdate`.

### 3. Hook-Reporting Classification

```go
func agentConfirmsByHook(agent string) bool {
    switch agents.KeyForLabel(agent) {
    case "claude", "codex":
        return true
    default:
        return false
    }
}
```

- Claude Code emits `SessionStart` hook on `--resume`; Codex publishes native process / managed frontend records on resume. Both benefit from waiting up to 8s for exact `confirmed`.
- Antigravity (`agy`), Kimi, Gemini, OpenCode, and custom wrappers do not emit a startup hook on resume until the first user turn; once their expected process is confirmed alive in the exact pane, `process-running` is the highest honest signal available without waiting idly for 8 seconds.

### 4. Structured CLI Output

- Shared section header helper `renderRestoreSection(title string, width int) string` producing `── <title> ────...` bounded to `min(width, 100)` with zero ANSI escape sequences.
- **Plan (`renderRestorePlan`)**: Section rule + header underline; preserves `--plan` detailed view and `--plan --json` contract unchanged.
- **Pane-ID receipt (`renderRestorePaneIDs`)**: Shows `(N ok · M diff)` summary when diffs exist, uses `"  "` / `"⚠ "` status gutter so drifted windows pop immediately, preserves every `%old → %new` mapping in <= 1 line per window.
- **Agent launch (`renderResumeProgress`)**: Aligned columns (`glyph + loc + pane + agent + label`) with calm `→` for `launching`, `✓` for `confirmed`, `●` for `process-running`, `⚠` for `startup-timeout` / uncertain, `✕` for skipped/deferred.
- **Post-settle summary (`renderResumeSummary` / `renderResumeAttempts`)**:
  - 4-bucket totals (`confirmed · running · pending · skipped/failed`, omitting redundant zero noise or showing clear counts).
  - Priority-grouped output:
    1. `⚠ Needs attention` (`startup-timeout` / uncertain sends)
    2. `✕ Skipped / deferred`
    3. `✓ Confirmed`
    4. `● Process running` (with concise binding note)
  - Single consistent restore log hint (`Restore log: gtmux logs --component restore --since 1d` / `恢复日志：gtmux logs --component restore --since 1d`).
  - Removes redundant `Agent: started N resume command(s)` duplicate header when the structured summary is printed (still sends desktop notification and still prints the 0-resumed notice when `n == 0`).

### 5. Remote Jobs & Mobile/Web Labels

- `restore_remote.go` keeps `partial = true` whenever any agent is not `confirmed` (so `process-running` never claims exact conversation confirmation).
- `mobileapp/src/screens/RestoreSessionsSheet.tsx` adds explicit bilingual labels for `launching` and `process-running`.
