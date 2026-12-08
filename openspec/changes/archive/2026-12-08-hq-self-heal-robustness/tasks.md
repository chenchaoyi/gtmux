# Tasks: hq-self-heal-robustness

- [x] Add `prompt.FeedbackSurveyDismissOption` and `dispatch.ReachFeedbackSurvey`, keeping `BoxEmpty` false and `Deliver` refusal intact
- [x] Add `gtmux:audit:hq-survey-dismissed`, `gtmux:audit:hq-self-heal-retry`, and `gtmux:audit:hq-self-heal-rotate` audit helpers in `internal/events`
- [x] Implement bounded HQ optional feedback survey auto-dismiss in `internal/hqnudge` and wire into `drain`, `ProcessPendingHQRotation`, and `SlowTickEval`
- [x] Update `wakeHeldCause`, `wakeNotifyMessage`, `wakeHeldCauseDisplay`, and `gtmux doctor` (`reachSentence`) for `ReachFeedbackSurvey`
- [x] Register `hqwake.ClassHQRecover`, document in EN/ZH CLI docs and playbooks, and bump `hqPlaybookVersion` + fingerprint
- [x] Implement `internal/hq/selfheal.go` (transient error classifier, bounded 1x recovery wake, consecutive-error guarded auto-rotation with 15m cooldown, and `SelfHeal` turn-finished handling in `rotate_pending.go`)
- [x] Add unit tests and `rapid` PBT state machine covering all layers and verify all design/test/build gates
