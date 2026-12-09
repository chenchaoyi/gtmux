# Design: Proactive HQ Phase 2

## 1. Presence / Flow / Breakpoint Estimator

- Pure deterministic model in `internal/hq/presence.go`:
  - States: `PresenceDeepFocus` (`"deep_focus"`), `PresenceBreakpoint` (`"breakpoint"`), `PresenceAvailable` (`"available"`), `PresenceAway` (`"away"`).
  - Inputs (`PresenceSample`): `Now`, `HIDIdleSec` + `HasHID`, `TmuxMinIdleSec` + `HasTmux`, `ActiveWindowKey` (`session:window:pane`), `RecentPaneFinished`.
  - Transitions:
    1. If `HasHID && HIDIdleSec >= AwaySec` (default 300s) and `(!HasTmux || TmuxMinIdleSec >= AwaySec)`: transition to `Away`.
    2. If previously `Away` for `>= ReturnBreakpointSec` (default 1200s / 20m) and now active: transition to `Breakpoint` for `BreakpointWindowSec` (default 120s).
    3. If active and `ActiveWindowKey` changed or `RecentPaneFinished`: transition to `Breakpoint` for `BreakpointWindowSec`.
    4. If active (`minIdle < DeepFocusIdleSec`, default 90s) in the same `ActiveWindowKey` continuously for `>= DeepFocusHoldSec` (default 180s): transition to `DeepFocus`.
    5. Otherwise `Available`.
- Platform adapters:
  - `internal/hq/presence_darwin.go` (`//go:build darwin`): runs `ioreg -c IOHIDSystem -d 4` with a 1.5s timeout and parses `"HIDIdleTime" = <ns>`.
  - `internal/hq/presence_other.go` (`//go:build !darwin`): returns `(0, false)`.
- Storage: lightweight JSON snapshot at `state.StorePath("presence.json")`, written by `SlowTickEval` only on state change or >=60s heartbeat to preserve zero disk-write storms.

## 2. Repo/Branch Single-Flight Action Lease

- `internal/hq/actionlock.go`:
  - Canonicalizes `repoRoot` (`EvalSymlinks` fallback `Clean`), `branch` (trimmed), and `actionKind` (trimmed lowercase) into a deterministic key `action-<sha256[:16]>`.
  - Acquires kernel `flock` via `state.TryLeaseIn(state.StorePath("action-leases"), key)` and writes JSON lease metadata (`owner`, `repo_root`, `branch`, `action_kind`, `acquired_at`, `expires_at`).
  - `IsActionLeaseHeld` probes non-blocking lock acquisition and immediately releases if unheld, returning `true` iff currently held by another active process.
  - Wired into `YieldSnapshot.ActionLeaseHeld` so `CheckCommanderYield` fails closed with reason `"action-lease-held"`.

## 3. Dynamic HQ Summary Push (`gtmux hq notify`)

- Endpoint: `POST /api/hq/notify` (master-only, `callerScope == scopeMaster`).
- Gate pipeline (`EvaluateHQNotifyGate`, deterministic & pure for PBT):
  1. Empty title/body rejected (`400`).
  2. Quiet hours / manual quiet (`ResolveThresholdAt(now) == SurfaceCritical`): suppressed (`"quiet-hours"`) unless `Urgency == "critical"`.
  3. Presence gate: `DeepFocus` suppresses non-critical highlights (`"deep-focus"`). By default, highlights send in `Away`, `Breakpoint`, or `Available` (when `AwayOnly` is true, only `Away` sends).
  4. Sliding-window hourly rate cap (default 3/hour) persisted in `state.StorePath("hq-notify-ledger.json")`: suppresses with `"rate-limited"`.
  5. Dedup cooldown (default 7200s per `dedupKey` = `matter_id` or normalized `pane+title`): suppresses with `"dedup-cooldown"`.
- Delivery: `PushManager.PushHQHighlight` sends `PushIntent{Kind: "hq-highlight", Title, Body, Pane, SessionID, HomeID, CollapseID, ThreadID: "hq-highlight", InterruptionLevel: "active"}` to all devices whose `wants("hq-highlight")` is true (empty `Kinds`, or contains `"hq-highlight"` or `"waiting"`).
- Audit: records `gtmux:audit:hq-notify` via `events.Append`.
- Mobile deep link: `mobileapp/src/push/index.ts`, `index.android.ts`, and `App.tsx` accept `kind === 'hq-highlight'` and route to the target pane/session or open the HQ screen when no specific pane is attached.

## 4. First-Class Proposal Store, Feedback Loop & Multi-Surface UI

- `internal/hqworkspace/proposals.go`:
  - `Database.Proposals map[string]Proposal` (`json:"proposals,omitempty"`), initialized in `Empty()` and `decodeRecords()`.
  - `Overview.Proposals []Proposal` (`json:"proposals,omitempty"`): sorted newest-first open proposals (excluding expired `ExpiresAt > 0 && ExpiresAt <= now` and currently snoozed `DeferUntil > now`).
  - Actions (`ActProposal`):
    - `approve`: `open|deferred` -> `approved`.
    - `defer`: `open|deferred` -> `deferred` with `DeferUntil = now + deferSec` (default 4h).
    - `dismiss`: `open|deferred` -> `dismissed` with optional `DecisionReason`.
    - `always`: allowed ONLY when `Reversibility == "reversible"` and `AutonomyLevel ∈ {"L1", "L2"}`; refuses irreversible or L3/L4 proposals with error; transitions to `always_allowed`.
- Feedback loop (executed in `internal/app/hq_proactive.go` / `serve.go`):
  - `CreateProposal` calls `advice.Give(summary, whyNow, category, now)` and stores `AdviceID`.
  - `ActProposal` marks `advice.Taken` on `approve`/`always`, `advice.Declined` on `dismiss`.
  - On `always`: writes a `KindPreference` standing autonomy rule via `knowledge.RecordPreference(...)`.
  - On `dismiss` with non-empty reason: calls `knowledge.KnowledgeCapture("preferences", ...)` so `distill` absorbs the preference signal.
- UI parity (Web, Mobile, macOS):
  - All three surfaces display a non-blocking **Proposals** section separate from **Needs Input**, showing category badge, summary, `why_now`, autonomy level, and 4 action buttons (`Approve`, `Snooze`, `Dismiss`, plus `Always allow` only for reversible L1/L2 proposals).
