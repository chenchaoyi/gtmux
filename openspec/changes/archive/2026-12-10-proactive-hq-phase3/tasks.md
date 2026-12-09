# Tasks: Proactive HQ Phase 3

- [x] Author OpenSpec proposal, design, delta specs, and tasks (`openspec validate proactive-hq-phase3 --strict`)
- [x] Seal test design `docs/test/designs/proactive-hq-phase3.json` before test code
- [x] Add `ProactiveConfig` in `internal/hqsurface/config.go`
- [x] Add `ClassGitHygiene` and `ClassPRWatch` to `internal/hqwake` (`wake.go`, `grade.go`)
- [x] Implement offline `internal/hq/gitwatch.go` and opt-in `internal/hq/prwatch.go`
- [x] Upgrade `hqworkspace.GoalHold` with condition triggers + zero-write-when-idle `EvaluateHoldTriggers` and wire `internal/hq/holdwatch.go` into `SlowTickEval`
- [x] Bump HQ Playbook to v82 (`en` + `zh`), document `git·hygiene` / `pr·watch` in `docs/cli.{md,zh.md}`, and update `docs/design/PROACTIVE-HQ.{md,zh.md}`
- [x] Implement unit tests + `PBT-026`, update `docs/test/PBT.{md,zh.md}` and `implementations.json`, refresh catalogue, and archive OpenSpec change
