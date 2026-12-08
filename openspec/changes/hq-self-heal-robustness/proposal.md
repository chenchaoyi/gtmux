# HQ Self-Heal Robustness (Feedback Survey Unblock + Transient/Persistent 404 Self-Recovery)

## Why

In live production (2026-12-08), an Antigravity (`agy`) HQ session hit `NOT_FOUND (code 404): Requested entity was not found.` followed by an optional inline CLI feedback survey (`[1] Good  [2] Fine  [3] Bad  [0] Skip`). Because `prompt.ActionableWaitingOptions` excludes feedback surveys (so the radar showed `idle`), while `dispatch.Reach` returned `ReachWaiting`, HQ sat silently paralyzed for 30+ minutes with 36 unconsumed events, every wake and rotation blocked, `gtmux doctor` misleadingly reported HQ waiting for user input, and HQ had no self-recovery when its own turn aborted on a transient or persistent 404 error.

## What Changes

1. **Optional CLI feedback survey classification and bounded HQ auto-dismiss**:
   - Add `prompt.FeedbackSurveyDismissOption` returning the verified dismiss option (`Skip` / `Dismiss`) strictly when `IsFeedbackSurvey` holds (never on permission, approval, question, or trust menus).
   - Distinguish `dispatch.ReachFeedbackSurvey` from `dispatch.ReachWaiting` while keeping `BoxEmpty` false and preserving normal-prompt refusal in `dispatch.Deliver`.
   - Auto-dismiss confirmed two-frame optional feedback surveys on the HQ pane with a strict 30s cooldown and 3-per-5m attempt bound, single-keypress then conditional Enter only if still visible, re-verifying empty composer and journaling `gtmux:audit:hq-survey-dismissed`.
   - Update `wakeHeldCause`, `wakeNotifyMessage`, `wakeHeldCauseDisplay`, and `gtmux doctor` to report optional feedback survey blocking accurately instead of claiming HQ is waiting for user approval.
2. **Bounded 1x auto-resume on transient HQ errors**:
   - Add `hq-recover` wake class (taught in EN/ZH playbooks and CLI docs) and an HQ self-heal sweep in `SlowTickEval` reusing the cached radar snapshot.
   - On the first transient error episode (`404`/`not_found`/`429`/`5xx`/`eof`/`timeout`/`connection lost`/`overloaded`, explicitly excluding quota/billing/401/403/auth/permission/context-length) while HQ is idle with an empty composer and unfinished work, enqueue one bounded `hq-recover` wake and journal `gtmux:audit:hq-self-heal-retry`.
3. **Bounded auto-rotation on consecutive broken-session errors**:
   - If HQ hits a second consecutive transient/404 error on the same session without an intervening clean turn, trigger HQ's existing guarded rotation (`RequestHQRotationWithOptions` with `SelfHeal: true`), enforce a 15-minute cooldown, journal `gtmux:audit:hq-self-heal-rotate`, and reset counters once the session ID changes or a clean turn finishes.
4. **Audit namespace exclusion**:
   - All new `gtmux:audit:*` records automatically satisfy `events.IsAudit` and are excluded from HQ unread consumption debt.

## Surfaces

- **terminal**: Core Go CLI/serve changes (`dispatch.ReachFeedbackSurvey`, HQ survey auto-dismiss, bounded HQ transient recovery wake, consecutive-error auto-rotation, accurate `gtmux doctor` wording, and EN/ZH CLI docs + HQ playbook v78).
- **menubar**: No Swift UI changes needed; receives accurate desktop notice wording from core `wakeHeldCause` / `wakeNotifyMessage` when a feedback survey persists past auto-dismiss cooldown.
- **phone**: Not applicable — no mobile UI or API schema changes; HQ recovers automatically on the host so phone stays in sync via existing radar/events streams.
- **iPad**: Not applicable — shares mobile client with phone; no client changes required.
- **Web**: Not applicable — web viewer consumes existing `/api/agents` and `/api/hq/events`; new `gtmux:audit:*` records follow the existing audit namespace.
