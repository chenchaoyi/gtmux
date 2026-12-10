# Proactive HQ Runtime Wiring, CLI Help Polish & Full Documentation Sync

## Why
A full end-to-end self-test and HQ documentation audit after Proactive HQ Phase 5 (`10a35aa1a`) surfaced three gaps:
1. **Unwired runtime primitives**: `CheckCommanderYield` (plus `gtmux:audit:yielded`), `EvaluateVoI`, and `DetectPassiveOmissions` are verified library primitives not yet wired into live `gtmux send --l2` / `gtmux reap --l2`, `POST /api/hq/notify`, and `selfCheckSensor`.
2. **CLI help polish**: `gtmux hq proposals --help` falls through to `proposals list` with exit 1, `gtmux hq notify --help` exits 1, and `internal/hq/help.go` omits `proposals` and `notify`.
3. **Documentation, contract & cross-spec drift**: `api/contract.md` misses 7 live `/api/hq/*` routes and 4 `/knowledge/act` ops; `PROACTIVE-HQ.zh.md` header and body drifted; `hq-supervisor.{md,zh.md}`, `docs/cli.{md,zh.md}`, `docs/knowledge.{md,zh.md}`, `AGENTS.md`, `playbook/*/workspace.md` (Phase 3 conditional `GoalHold`), and `hq-attention-system/spec.md` need full Phase 1–5 reconciliation plus explicit citation of the *SilentEvo* paper.

## What Changes
- **Live Runtime Wiring**:
  - Add `hq.EnforceCommanderYield` + `hq.AuditEventYielded = "gtmux:audit:yielded"` (`yielded-to-user`) and wire `--l2 [--observed-seq N] [--planned-at N]` into `gtmux send` and `gtmux reap` so L2 autonomous actions abort cleanly with zero side effects and write `gtmux:audit:yielded` when any yield hazard or repo/branch action lease collides.
  - Wire `hq.EvaluateVoI` into live `POST /api/hq/notify` via `server.Deps.HQNotifyVoI` (`internal/app/hq_proactive.go`, `internal/app/serve.go`) so non-critical highlights targeting a pane the commander actively focuses (`<60s` idle) or with low VoI utility are suppressed (`Reason: "voi-*"`) without consuming hourly push budget.
  - Wire `hq.ExtractSuppressedAlerts` + `hq.DetectPassiveOmissions` into due `selfCheckSensor` passes (`internal/hq/selfcheck.go`) and enrich `hqNotifyAudit` summaries with `harm=<tier>`, surfacing `passive-omission:` hints strictly after the existing due gate.
- **CLI Help & Playbook v85**:
  - Fix `gtmux hq proposals --help` (subcommand overview, exit 0) and `gtmux hq notify --help` (exit 0); add `proposals --help` and `notify --help` to `internal/hq/help.go`.
  - Update `internal/hq/playbook/{en,zh}/{workspace,dispatch,maintenance,startup}.md` (teach conditional `GoalHold` triggers, `--l2` yield guard, `passive-omission:` hints, `[hold:<reason>]`, and `hqSchedule`), bump `hqPlaybookVersion` to `85`, and file fingerprint `85`.
- **Documentation, API Contract, OpenSpec & Paper Citation Sync**:
  - Explicitly cite Xin Heng (Tote AI), *"SilentEvo: How Proactive Agents Learn What to Check, Keep, and Change"* (Nov 2026) in `docs/design/PROACTIVE-HQ.{md,zh.md}` and reconcile all status/schema/tense drifts.
  - Document all 7 missing `/api/hq/*` routes and missing fields/ops in `api/contract.md`.
  - Sync `docs/guides/hq-supervisor.{md,zh.md}`, `docs/guides/phone-and-web.{md,zh.md}`, `docs/cli.{md,zh.md}`, `docs/knowledge.{md,zh.md}`, `AGENTS.md`, `openspec/specs/hq-attention-system/spec.md`, and `openspec/specs/hq-workspace/spec.md`.

## Surfaces
- **Terminal / CLI**: `gtmux send --l2` and `gtmux reap --l2` enforce live Yield-to-Commander with `gtmux:audit:yielded`; `gtmux hq --help`, `gtmux hq proposals --help`, and `gtmux hq notify --help` print complete help and exit 0; `gtmux serve` enforces `EvaluateVoI` on `/api/hq/notify` and surfaces `passive-omission:` hints on due `self-check` passes.
- **macOS Menu-Bar App**: No UI chrome changes; benefits from VoI-filtered `hq-highlight` pushes and complete `api/contract.md` documentation.
- **iOS / Android Phone**: No mobile code changes; receives VoI-gated `hq-highlight` pushes that never interrupt a pane the commander is actively using on desktop.
- **iPad**: Same shared mobile behavior as Phone; receives VoI-gated `hq-highlight` pushes.
- **Web**: No frontend code changes; `/api/hq/*` endpoints consumed by Web HQ Hub are now fully specified in `api/contract.md`.

## Impact
- Pure cgo-free Go runtime wiring + CLI help polish + Playbook v85 + comprehensive bilingual documentation and OpenSpec reconciliation.
- Zero breaking changes to existing CLI flags, JSON payloads, or non-`--l2` `send`/`reap` paths.
