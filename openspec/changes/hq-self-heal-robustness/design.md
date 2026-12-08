# Design: HQ Self-Heal Robustness

## Layer 1 — Feedback Survey Distinction & Bounded HQ Auto-Dismiss

- `prompt.FeedbackSurveyDismissOption(text)` returns `(Option, true)` only when `WaitingOptions(text)` is non-empty, `IsFeedbackSurvey(text)` is true, and an option has label `"skip"` or `"dismiss"` (case-insensitive, single digit `0..9`). Real permission/approval/question/trust menus always return `false`.
- `dispatch.ReachReason` adds `ReachFeedbackSurvey = "feedback-survey"`. `reachFrame` checks `prompt.WaitingOptions(stripped)`: if `prompt.IsFeedbackSurvey(stripped)` is true it returns `(ReachFeedbackSurvey, false)`, else `(ReachWaiting, false)`. `BoxEmpty` stays `false` and `Deliver` keeps refusing normal text while allowing option digits.
- `hqnudge.DismissFeedbackSurvey(pane)` (and internal `dismissFeedbackSurvey` inside `drain`) runs under the `hqinput` lease, refuses shells, active/waiting markers, and copy-mode, confirms two identical survey frames separated by `twoFrameGap`, enforces a persisted per-pane bound (1 attempt / 30s, max 3 attempts / 5m in `hqwake/hq-survey-dismiss.json`), sends the literal digit via `tmux.SendText(pane, digit, false)` (through `hqnudge.go`'s already-declared pane writer), sleeps `twoFrameGap`, sends `Enter` ONLY if the survey is still visible, re-verifies `BoxEmpty`, and audits `gtmux:audit:hq-survey-dismissed`.
- Invoked immediately in `hqnudge.drain` when `ReachFeedbackSurvey` blocks pending wakes, in `ProcessPendingHQRotation` when a rotation is pending, and paced on the 20s `SlowTickEval` when HQ is idle (0 extra captures on quiet 3s fast ticks).
- `wakeHeldCause`, `wakeNotifyMessage`, `wakeHeldCauseDisplay`, and `gtmux doctor` (`reachSentence`) render honest EN/ZH messages for `ReachFeedbackSurvey`.

## Layer 2 — Bounded 1x Auto-Resume on Transient HQ Errors

- New wake class `hqwake.ClassHQRecover = "hq-recover"` (`PriorityOutcome`, `GradeAttention`), taught in EN/ZH playbooks (`hqPlaybookVersion = 78`) and `docs/cli.md` / `docs/cli.zh.md`.
- `internal/hq/selfheal.go` exposes a pure state machine `selfHealDecide(in, st)` backed by `state.WorkflowPath("hqwake", "hq-selfheal.json")` and wired into `SlowTickEval` using `radar.CachedAgents` (no extra radar scan).
- `isTransientHQError` matches transient API/network errors using word-boundary checks for HTTP status codes (`404`, `429`, `500`, `502`, `503`, `504`) and `eof` plus phrases (`not_found`, `not found`, `timeout`, `timed out`, `connection lost`, `connection reset`, `transport error`, `temporarily unavailable`, `overloaded`, `service unavailable`), while strictly excluding `quota`, `billing`, `credit`, `unauthorized`, `401`, `403`, `forbidden`, `invalid api key`, `api_key`, `authentication`, `permission denied`, `account suspended`, and `context length`.
- On the first transient error episode (`ConsecutiveErrors == 1`) with idle errored HQ, empty composer, no active/waiting/copy-mode/pending-rotation block, and unfinished work (unread events, pending workspace messages, queued wakes, or error within 30m), enqueue one `hq-recover` wake and journal `gtmux:audit:hq-self-heal-retry`.

## Layer 3 — Bounded Auto-Rotation on Persistent Broken-Session Errors

- When a second distinct transient error episode occurs on the same HQ session with no intervening clean non-errored turn (`ConsecutiveErrors >= 2`), and the agent supports safe rotation (`rotateInput(agent) != ""` and known session ID), and the 15-minute rotation cooldown has elapsed, trigger `RequestHQRotationWithOptions(RotationOptions{SelfHeal: true, Reason: ...})` and journal `gtmux:audit:hq-self-heal-rotate`.
- `rotationTurnFinished` accepts `r.SelfHeal` when neither `ActivePath` nor `WaitingPath` exists (and for Codex also `turn_aborted` past `rotationReadyDelay`), preserving the mandatory two-frame `BoxEmpty` guard before pasting `/clear` or `/new`.
- A clean idle non-errored turn or a new HQ session ID resets `ConsecutiveErrors` and episode tracking (while retaining `LastRotateAt` across session changes to prevent rotation storms).

## Layer 4 — Audit Namespace & Design Gates

- `events.AuditHQSurveyDismissed`, `events.AuditHQSelfHealRetry`, and `events.AuditHQSelfHealRotate` all use `AuditPrefix` (`gtmux:audit:`), so `events.IsAudit` and `events.IsControl` automatically exclude them from HQ unread debt and fleet movement deltas.
- No new file directly calls `tmux.Paste`/`tmux.SendText`/`tmux.SendKey` outside declared pane writers.
