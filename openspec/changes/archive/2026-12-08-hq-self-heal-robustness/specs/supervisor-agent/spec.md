## ADDED Requirements

### Requirement: Bounded single-shot HQ recovery wake on transient turn errors

When the live supervisor pane is idle and errored with a transient API or network failure (excluding quota, billing, auth, permission, and context-length errors), its composer is confirmed empty, and unfinished work exists, the slow tick SHALL enqueue at most one `hq-recover` wake for the first error episode and journal `gtmux:audit:hq-self-heal-retry`.

#### Scenario: First transient 404 on HQ triggers exactly one recovery wake

- **WHEN** HQ is idle with `NOT_FOUND (code 404)`, an empty composer, and unfinished work on its first error episode in the session
- **THEN** gtmux enqueues one `hq-recover` wake, records `gtmux:audit:hq-self-heal-retry`, and does not repeat the wake for the same episode

#### Scenario: Non-transient billing or auth errors are never retried

- **WHEN** HQ is idle with a quota, billing, 401, 403, or invalid API key error
- **THEN** gtmux enqueues no recovery wake and triggers no automatic rotation

### Requirement: Bounded HQ auto-rotation on consecutive broken-session errors

When HQ encounters a second consecutive transient error episode on the same session with no clean non-errored turn in between, gtmux SHALL trigger guarded HQ rotation (`SelfHeal: true`) subject to a 15-minute cooldown and empty-composer check, journal `gtmux:audit:hq-self-heal-rotate`, and reset consecutive counts after a clean turn or session change.

#### Scenario: Second consecutive 404 triggers guarded HQ rotation with cooldown

- **WHEN** HQ's recovery turn fails again with a new `NOT_FOUND (code 404)` episode on the same session
- **THEN** gtmux queues guarded HQ rotation, records `gtmux:audit:hq-self-heal-rotate`, enforces a 15-minute cooldown against repeat rotations, and resets consecutive error counts once the session ID changes or a clean turn finishes
