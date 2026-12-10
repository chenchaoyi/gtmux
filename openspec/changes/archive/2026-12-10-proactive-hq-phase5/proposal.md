# Proactive HQ Phase 5: SilentEvo Self-Evolution (Omission Audit, Harm Tiers, Dual-Window Hold & VoI)

## Why
Phases 1–4 delivered preference storage, first-class Proposals, presence/breakpoint gating, HQ-synthesized pushes, offline git/PR probes, condition-driven `GoalHold`, and acceptance-rate calibration. Four structural failure modes identified by proactive-agent decision theory (*SilentEvo*, Nov 2026) remain:

1. **Selective-labels permanent blindness**: Once `advice.StatsByAbout` flags a category `ShouldThrottle`, HQ stops surfacing it, producing zero future feedback and making throttling permanent even when the category later matters.
2. **Flat error weighting**: Routine low-impact chatter and high-impact risks currently share equal weight in advice calibration, Proposal ordering, and the hourly push budget.
3. **Single-window policy thrashing**: Switching `ShouldThrottle` or `EligibleForL3` from one aggregate window without comparing short- vs. long-horizon agreement causes premature flips on transient bursts.
4. **Uncalibrated check/notify ranking**: HQ lacks a deterministic Value-of-Information (`h_i = L(let go) - L(act)`) check that certifies zero preventable harm when the commander is already focused or mitigating.

## What Changes
- **Silent Omission Audit & Harm-Weighted Dual-Window Calibration (`internal/advice`, `internal/app/advicecmd.go`, `internal/hq/distill.go`)**:
  - Add additive `HarmTier` (`low=1`, `medium=3`, `high=10`) and `OutcomeOmission = "omission"` (`advice.GiveWithHarm`, `advice.RecordOmission`) to the append-only advice ledger.
  - Extend `advice.AboutStats` with `Omissions`, `HighHarmOmissions`, `HarmPrevented`, `HarmMissed`, `HarmWeightedRate`, `ShortTakenRate`, `LongTakenRate`, `HoldState`, `HoldReason`, and `ThrottleRecovered`.
  - Add a **Dual-Window Hold Gate** (`StatsByAboutAt` comparing recent 7d short window against long window) that holds policy transitions (`HoldState = "hold"`, `HoldReason = "short-long-disagree"`) when windows disagree, enforces conservative throttling on high-harm categories, blocks L3 graduation while recent omissions exist, and automatically un-throttles (`ThrottleRecovered = true`, `HoldState = "recover_omission"`) on confirmed omissions.
  - Add `gtmux advice --omission` and `--harm low|medium|high`, render omission/hold/recovery state in `gtmux advice --tally [--json]`, and surface `recovered:` / `hold:` hints in `distillCalibrationHint` without breaking the zero-change gate.
- **Harm-Ranked Proposals & Notification Budget Reservation (`internal/hqworkspace/proposals.go`, `internal/server/hq_proactive.go`, `internal/app/hq_proactive.go`)**:
  - Add optional `HarmTier` (`harm_tier`) to `hqworkspace.Proposal` and `ProposalInput`; rank `OpenProposals` by `HarmTierWeight` descending before recency so high-impact proposals stay at the top.
  - Add optional `HarmTier` (`harm_tier`) to `server.HQNotifyRequest` and `gtmux hq notify --harm`; reserve the final hourly notification slot (`maxPerHour >= 2`) against `low`-harm pushes (`Reason = "harm-budget-reserved"`) so routine chatter cannot starve high-impact alerts.
- **Deterministic VoI Ranking, Daily Silent Spot-Check & Passive Omission Detection (`internal/hq/silentevo.go`, `internal/hq/selfcheck.go`)**:
  - Add `EvaluateVoI` (`certify_act` / `unresolved_inspect` / `certify_skip`) enforcing zero preventable harm when actively focused (`FocusedIdleSec < 60`) or already mitigating.
  - Add deterministic day-seeded `SelectSilentSpotChecks` (1–2/day budget prioritizing throttled categories and silently idle panes `>= 24h`, strictly silent) wired into due `selfCheckSensor` hints.
  - Add `DetectPassiveOmissions` to flag silent misses when the commander manually intervenes on a pane shortly after HQ suppressed/skipped an alert.
- **Cross-Surface High-Impact Proposal Badge, Playbook v84 & Docs**:
  - Render a calm `High impact` / `高影响` pill only when `harm_tier == "high"` in Web, Mobile (iPhone/iPad), and macOS Proposal cards.
  - Bump `hqPlaybookVersion` to `84` (en + zh + fingerprint) teaching harm tiers, omission recording, silent spot-checks, dual-window hold discipline, and VoI ranking.
  - Update `docs/design/PROACTIVE-HQ.{md,zh.md}` and document `PBT-030` in `docs/test/PBT.{md,zh.md}`.

## Surfaces
- **Terminal / CLI**: `gtmux advice` supports `--harm` and `--omission`, and `gtmux advice --tally [--json]` displays omission counts, harm-weighted metrics, and `[throttle]` / `[recovered]` / `[hold]` / `[L3-ready]` states; `gtmux hq proposals create` and `gtmux hq notify` accept `--harm low|medium|high`; `gtmux hq proposals list` highlights `high` harm proposals at the top.
- **macOS Menu-Bar App**: `HQProposal` decodes optional `harm_tier` and displays a calm `High impact` / `高影响` pill on high-harm cards in the Workspace Proposal Tray (already ordered high-harm first by core).
- **iOS / Android Phone**: `HQProposal` includes optional `harm_tier` and displays a calm `High impact` / `高影响` pill on high-harm cards in `HQOverview` Proposal Tray.
- **iPad**: Shared mobile client renders the same high-harm Proposal badge and receives harm-ranked Proposals and budget-protected `hq-highlight` pushes.
- **Web**: `hq-hub.js` renders a calm `High impact` / `高影响` pill (`data-proposal-harm="high"`) on high-harm Proposal cards in the HQ Overview Proposal Tray.

## Impact
- Pure cgo-free Go core + lightweight additive UI badges + Playbook v84 + bilingual docs.
- Strictly backward-compatible JSON schemas and existing CLI/API signatures (`StatsByAbout`, `CalibrationSummary`, `EvaluateHQNotifyGate`, `OpenProposals`).
