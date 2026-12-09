# Proposal: Proactive HQ Phase 3 — Off-Pane Git Hygiene, Opt-In PR/CI Probe, and Condition-Driven GoalHold

## Why

With Phase 1 guardrails and Phase 2 proposals/presence/push in place, HQ still has two blind spots: work happening outside managed panes (dirty worktrees, stale unpushed commits, dual-pane same-branch collisions, forgotten green/failed PRs) and `GoalHold` waits that rely solely on dumb `NextCheck` wall-clock timers instead of waking immediately when the real blocking condition clears.

## What Changes

- Add `hqProactive` configuration (`internal/hqsurface/config.go`) controlling default-on local Git hygiene (`gitWatch`, interval, unpushed threshold) and explicit opt-in PR/CI probing (`prWatch`, interval).
- Add single-flight, read-only, offline `internal/hq/gitwatch.go` detecting dual-pane same-branch collisions, stale unpushed commits, clean merged reclaimable worktrees, and long-idle dirty worktrees, emitting `git·hygiene` wakes with 24h dedup.
- Add opt-in `internal/hq/prwatch.go` (using `toolpath.Look("gh")` + bounded timeout + local cache) detecting green unmerged PRs, orphaned CI-failed PRs, and pending review changes, emitting `pr·watch` wakes with 24h dedup.
- Upgrade `hqworkspace.GoalHold` with validated optional condition triggers (`on_pane_done`, `on_pr_ci`, `on_user_return`, `on_resource_ok`), zero-write-when-idle `Store.EvaluateHoldTriggers`, and `SlowTickEval` evaluation (`internal/hq/holdwatch.go`).
- Bump HQ Playbook to v82 (`en` + `zh`), document `git·hygiene` and `pr·watch`, and add `PBT-026`.

## Surfaces

- **Terminal**: Slow-tick sensors (`gitwatch`, opt-in `prwatch`, conditional `GoalHold` evaluator), `gtmux hq workspace assess` trigger fields, wake classes `git·hygiene` / `pr·watch`, and Playbook v82.
- **Menubar**: Surfaces woken matters automatically through existing `HQWorkspaceOverview` projection when a conditional `GoalHold` fires.
- **Phone**: Surfaces woken matters automatically through existing `HQOverview` projection without extra client schema changes.
- **iPad**: Same shared RN `HQOverview` projection surfaces woken conditional holds.
- **Web**: HQ Hub automatically displays woken matters and triggered hold reasons through existing `HQWorkspace` JSON.

## Impact

- Zero network traffic added by default (`gitwatch` is 100% local read-only; `prwatch` is explicitly opt-in `false` by default).
- Backward-compatible additive `omitempty` fields on `hqworkspace.GoalHold`; `Schema = 3`, `WireSchema = 1`, and zero-write-when-idle (`WSP-002`) preserved.
