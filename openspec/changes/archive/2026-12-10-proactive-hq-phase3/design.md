# Design: Proactive HQ Phase 3

## 1. Proactive Config (`internal/hqsurface/config.go`)
- `ProactiveConfig` loaded from top-level `"hqProactive"` in `~/.config/gtmux/config.json`:
  - `GitWatch *bool` (nil -> `true`), `GitIntervalMinutes` (default `20`), `GitUnpushedHours` (default `24`), `PRWatch bool` (default `false`), `PRIntervalMinutes` (default `15`).

## 2. Offline Git Hygiene & Dual-Pane Conflict Sensor (`internal/hq/gitwatch.go`)
- Pure classifier `AnalyzeGitHygiene(panes []GitPaneState, cfg GitHygieneConfig, now int64) []GitHygieneFinding`:
  - Detects `branch-collision` (2+ distinct panes sharing canonical repo root + non-empty non-detached branch), `unpushed-commits` (unpushed count > 0 and oldest unpushed commit age >= threshold), `reclaimable-worktree` (linked worktree, clean, merged into local base), and `dirty-idle` (dirty worktree whose panes are idle >= threshold).
- Local-only git inspection using bounded `context.WithTimeout` (`git status --porcelain`, `git rev-list --count @{u}..HEAD`, `git log -1 --format=%ct @{u}..HEAD`, `git merge-base --is-ancestor`); NEVER calls `gh` or remote fetches.
- Emits coalesced `hqwake.ClassGitHygiene` (`"git·hygiene"`) with 24h per-finding dedup markers under `state.StorePath("gitwatch", ...)`.

## 3. Opt-In `gh` PR/CI Cache Probe (`internal/hq/prwatch.go`)
- Disabled unless `LoadProactive().PRWatch == true`.
- Uses `toolpath.Look("gh")` with 10s timeout; persists `PRCache` at `state.StorePath("prwatch", "cache.json")`.
- Pure classifier `AnalyzePRSnapshots(prs []PRSnapshot, activeBranches map[string]bool, now int64) []PRFinding`:
  - `ci-green-unmerged`: `CheckState == "SUCCESS"`, `Mergeable != "CONFLICTING"`, updated >= 3600s ago.
  - `ci-failed-orphan`: `CheckState == "FAILURE"`, `!activeBranches[branch]`.
  - `review-pending`: `ReviewDecision == "CHANGES_REQUESTED"`, `!activeBranches[branch]`.
- Emits `hqwake.ClassPRWatch` (`"pr·watch"`) with 24h per-finding dedup.

## 4. Event-Driven Conditional `GoalHold` (`internal/hqworkspace/followup.go` + `internal/hq/holdwatch.go`)
- Additive fields on `GoalHold`: `TriggerKind`, `TriggerTarget`, `TriggeredAt`, `TriggerEvidence`.
- Allowed `TriggerKind` values (on `Kind == "external"` only): `on_pane_done`, `on_pr_ci`, `on_user_return`, `on_resource_ok`.
- `GoalResponsibility`: when `h.TriggeredAt > 0`, transitions immediately from `"held"` to `"owes-hq"` with trigger reason.
- `Store.EvaluateHoldTriggers(now, eval)`: inspects `s.readCached()` first; if zero holds fire, performs 0 writes (strictly preserving `WSP-002`). When any fires, marks `TriggeredAt = now` + `TriggerEvidence`, updates `GoalCheckStamp`, and wakes HQ reconciliation.
- `holdTriggerSweep` in `SlowTickEval` evaluates predicates from cached agents, `LoadPRCache()`, `LoadPresence()`, and `radar.CurrentResource()`.
