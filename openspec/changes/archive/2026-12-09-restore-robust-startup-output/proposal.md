# Change: Robust Restore Startup Verification and Structured Terminal Output

## Why

After a reboot, `gtmux restore` currently reports `启动等待已超时 · 请检查窗格，不会自动重发` (`Startup wait timed out · inspect pane; no automatic replay`) for virtually every restored agent pane even when all agents actually launched cleanly:

1. **Premature timeout during serial launch**: The fleet-wide 1.5s serial pacing budget is divided across all panes (e.g. 125ms per pane for 12 agents). Because no real coding agent boots in 125ms, every pane immediately prints a scary `startup-timeout` line during launch, before the post-launch `settle()` pass even starts.
2. **Hook-only confirmation misses non-hook agents and cold-boot contention**: Antigravity (`agy`) and similar agents do not emit a `SessionStart` hook on `--resume` until the user's first turn, so hook-only confirmation can never confirm them even though their process is visibly running inside the exact tmux pane. Meanwhile, cold-booting Codex/Claude under 12-agent reboot contention routinely exceeds the 3s settle window.
3. **Unstructured, noisy terminal output**: Flat prose, unaligned streaming walls of timeout text, contradicting post-settle confirmations, redundant summary headers (`Agent: started N` right above `Conversation startup`), and inconsistent log hints make it hard to scan what succeeded vs what actually needs attention.

## What Changes

- **Two-phase startup lifecycle with live-process verification**:
  - During Phase 1 (serial launch), cleanly accepted sends (`IssueState == "pending"`) that have not yet finished booting within their short pacing slot transition to `launching` (when a post-launch settle pass will run) instead of prematurely reporting `startup-timeout`. Uncertain sends (`unknown` / `send-failed`) still report timeout + delivery uncertainty immediately before the next pane begins preparation.
  - During Phase 2 (post-launch `settle`, extended to a bounded 8s window with smart early exit), only accepted (`IssueState == "pending"`) submissions are checked:
    1. Exact conversation confirmation (`resume.LoadLive` / native & managed Codex verification) promotes to `confirmed`.
    2. Batched live-process verification (`radar.LivePaneAgents`, one `tmux list-panes` + one `ps` snapshot per poll tick) verifies whether the exact pane at the exact locator is no longer at a shell and is running the expected agent binary (`agy`, `claude`, `codex`, etc.).
       - Agents that do not emit startup hooks on resume (e.g. `agy`) transition to `process-running` as soon as their expected process is observed and exit waiting early.
       - Hook-reporting agents (`claude`, `codex`) continue polling for `confirmed` until confirmed or the settle window ends; at budget expiry, if their expected agent process is visibly alive in the pane they report `process-running` rather than a false timeout.
       - Only panes still at a shell or without the expected agent process finalize as `startup-timeout` (`inspect pane; no automatic replay`).
  - Safety invariants remain strict: never auto-replay a command; never confirm or mark `process-running` any `unknown` or `send-failed` delivery; never count `process-running` as exact conversation `confirmed`.
- **Strongly structured `gtmux restore` CLI output**:
  - Clear horizontal section headers separating Plan, Workspace Restore, Agent Recovery, and Completion.
  - Pane-ID receipt retains every `backup → current` mapping per spec while highlighting status counts and prefixing anomalous windows (`⚠`) so layout drifts stand out immediately.
  - Aligned streaming progress rows with status glyph, locator, pane ID, agent name, and calm Phase 1 status.
  - Structured, priority-ordered post-settle summary (problems first: `⚠ Timed out / check` and `✕ Skipped / failed`, then `✓ Confirmed`, then `● Process running`) with 4-bucket counts, eliminating duplicate headers and inconsistent log hints.
- **Cross-surface state labels**:
  - Update Mobile/Web `RestoreSessionsSheet` state label map to render `launching` and `process-running` clearly in English and Chinese while keeping remote job `partial` semantics intact whenever exact conversation confirmation is pending.

## Surfaces

- **Terminal (`cmd/gtmux` / `internal/app` / `internal/radar`)**: Primary change — two-phase `launching` → `confirmed` / `process-running` / `startup-timeout` startup verification, batched live-process snapshot helper in `internal/radar`, and structured bilingual terminal output across `restore`, `restorecheck`, `restore_paneids`, `restore_plan`, and `restore_results`.
- **macOS menu bar (`macapp/`)**: Consumes `gtmux restore --pending --json` (unchanged contract) and triggers `gtmux restore --from-app`; no menubar UI or JSON schema changes required.
- **Phone (`mobileapp/`)**: `RestoreSessionsSheet.tsx` renders remote restore job agent states (`launching`, `process-running`, `confirmed`, `startup-timeout`, etc.) with clear bilingual labels; remote job wire schema stays backward-compatible (`state` string <= 40 chars).
- **iPad (`mobileapp/`)**: Shared React Native `RestoreSessionsSheet.tsx` inherits the exact same updated labels automatically.
- **Web (`mobileapp/` Web target)**: Shared `RestoreSessionsSheet.tsx` inherits the exact same updated labels automatically; no extra web-only changes required.

## Impact

- Affected specs: `session-restore`
- Affected code: `internal/radar/driverkey.go`, `internal/app/restore_serial.go`, `internal/app/restore_results.go`, `internal/app/agent_resume.go`, `internal/app/restore.go`, `internal/app/restore_paneids.go`, `internal/app/restorecheck.go`, `internal/app/restore_plan.go`, `mobileapp/src/screens/RestoreSessionsSheet.tsx`
