# Design: Proactive HQ Runtime Wiring, CLI Help Polish & Full Documentation Sync

## Context
Proactive HQ Phases 1–5 delivered deterministic Go primitives (`CheckCommanderYield`, `AcquireActionLease`, `EvaluateVoI`, `SelectSilentSpotChecks`, `DetectPassiveOmissions`) alongside Proposals, `hq-highlight` pushes, and Playbook v84. End-to-end self-testing and documentation review revealed three runtime wiring seams still open plus 20 verified documentation/contract/spec drifts.

## Key Design Decisions

### 1. Live L2 Yield-to-Commander Enforcement (`internal/hq/yieldguard.go`, `internal/app/{send,reap}.go`)
- Add `AuditEventYielded = "gtmux:audit:yielded"` (automatically matched by `events.IsAudit`, so it never creates unread debt for HQ).
- Add `EnforceCommanderYield(req YieldRequest, repoRoot, branch, actionKind string, snapFn func(pane, session string, observedSeq int64) YieldSnapshot) (YieldVerdict, func())`:
  - Gathers fresh `YieldSnapshot` via `snapFn` (default `GatherYieldSnapshot`).
  - Attempts `AcquireActionLease` when `repoRoot != ""` and `actionKind != ""`; sets `snap.ActionLeaseHeld = true` if already held.
  - Calls `CheckCommanderYield(req, snap)`; on `Yield == true`, releases any acquired lease, appends `events.Record{Event: AuditEventYielded, Pane: req.TargetPane, Session: req.TargetSession, Summary: fmt.Sprintf("yielded-to-user (%s · %s)", actionKind, verdict.Reason)}`, and returns `(verdict, noop)`.
- Wire `--l2`, `--observed-seq N`, and `--planned-at N` into `gtmux send` and `gtmux reap`. Non-`--l2` invocations remain 100% unchanged so human-invoked commands and existing tests keep identical semantics.

### 2. Live VoI Gating on `POST /api/hq/notify` (`internal/server/hq_proactive.go`, `internal/app/hq_proactive.go`, `internal/app/serve.go`)
- Add optional `HQNotifyVoI func(req HQNotifyRequest, presence string, now int64) (skip bool, reason string)` to `server.Deps` (preserving acyclic package layering: `internal/server` never imports `internal/hq`).
- `hq.PaneFocusIdle(paneID string, now int64) (focused bool, idleSec int64)` reuses `parseFocusedClientIdle` over `tmux list-clients`.
- In `handleHQNotify`, after `EvaluateHQNotifyGate` passes for a non-critical highlight, invoke `s.deps.HQNotifyVoI(req, presence, now)`; when `skip == true`, return `Suppressed: true, Reason: reason`, audit via `OnHQNotifyAudit`, and do not consume the hourly rate-limit ledger slot or call `Push`.

### 3. Passive Omission Detection in Due `selfCheckSensor` (`internal/hq/silentevo.go`, `internal/hq/selfcheck.go`)
- Include `harm=<tier>` in suppressed `gtmux:audit:hq-notify` summaries (`hqNotifyAudit`).
- Add `ExtractSuppressedAlerts(recs []events.Record) []SuppressedAlert` parsing recent `gtmux:audit:hq-notify` (`suppressed:...`) and `gtmux:audit:yielded` records.
- Inside `selfCheckSensor` (strictly after `if !fire { return }`), scan recent 2-hour events via `DetectPassiveOmissions` and append `passive-omission:` hints alongside `spot-check:` hints.

### 4. CLI Help, Playbook v85 & Documentation Parity
- Fix `gtmux hq proposals --help` / `notify --help` exit codes (`0`) and subcommand overview; add `proposals --help` and `notify --help` to `internal/hq/help.go`.
- Update `playbook/{en,zh}/{workspace,dispatch,maintenance,startup}.md`, bump `hqPlaybookVersion = 85`, and file fingerprint `85`.
- Reconcile all verified documentation, `api/contract.md`, `AGENTS.md`, and OpenSpec drifts, and add explicit bibliographic reference to Xin Heng (Tote AI), *"SilentEvo: How Proactive Agents Learn What to Check, Keep, and Change"* (Nov 2026) in `docs/design/PROACTIVE-HQ.{md,zh.md}`.
