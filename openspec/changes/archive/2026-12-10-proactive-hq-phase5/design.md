# Design: Proactive HQ Phase 5 (SilentEvo Self-Evolution)

## Context
Proactive HQ Phases 1–4 built deterministic zero-token sensors, `hqworkspace` Proposals, presence/breakpoint gating, HQ-synthesized pushes (`hq-highlight`), offline git/PR probes, conditional `GoalHold`, positive-approval mining, and category acceptance calibration (`<30%` throttle, `>=85%` L3-ready). Phase 5 integrates four high-value mechanisms from *SilentEvo* (Nov 2026) while staying strictly faithful to gtmux's zero-LLM-in-sensor-loop, cgo-free, leaf-layered architecture.

## Key Design Decisions

### 1. Backward-Compatible Harm Tiers & Omission Ledger (`internal/advice`)
- **Harm tiers**: `HarmLow = "low"` (weight `1`), `HarmMedium = "medium"` (weight `3`, default when omitted), `HarmHigh = "high"` (weight `10`).
- **Omission records**: `OutcomeOmission = "omission"` is recorded via `RecordOmission(what, why, about, harmTier, now)` using the existing append-only `opGive` + `opMark` JSONL record types. Old readers ignore unknown `harmTier` fields and treat `omission` as a non-open outcome.
- **Dual-Window Hold Gate (`StatsByAboutAt(live, now, since)`)**:
  - `StatsByAbout(live, since)` delegates to `StatsByAboutAt(live, 0, since)`. When `now <= 0`, reference time `refNow` is the latest timestamp in `live` so ledgers whose entries all fall inside the 7-day short window produce identical short and long rates (100% preserving Phase 4 & `PBT-027` behavior).
  - Short window = `[refNow - 7d, refNow]`; Long window = `[since, refNow]`.
  - When `shortDecided >= 3` and short vs. long disagree on policy direction (`long < 0.30` while `short >= 0.45`, or `long >= 0.85` while `short < 0.70`), emit `HoldState = "hold"`, `HoldReason = "short-long-disagree"`, keeping both `ShouldThrottle = false` and `EligibleForL3 = false`.
  - Predominantly high-harm categories (`>= 50%` of decided entries have `HarmHigh`) require `decided >= 8` and `rate < 0.20` before throttling; otherwise `HoldState = "hold"`, `HoldReason = "high-harm-conservative-floor"`.
  - **Selective-labels recovery**: Any verified omission inside the 14-day recovery window (at least 1 `high`-harm omission, or `>= 2` omissions, or an omission newer than the latest `declined`) overrides `ShouldThrottle` → `ShouldThrottle = false`, `ThrottleRecovered = true`, `HoldState = "recover_omission"`, and blocks `EligibleForL3 = false`.

### 2. Harm-Ranked Proposals & Final-Slot Push Reservation (`internal/hqworkspace`, `internal/server`)
- `Proposal` and `ProposalInput` gain optional `HarmTier string` (`json:"harm_tier,omitempty"`). Unset values carry effective weight `3` (`medium`).
- `OpenProposals` sorts by `HarmTierWeight(p.HarmTier)` descending, then `CreatedAt` descending, then `ID` ascending.
- `server.HQNotifyRequest` gains optional `HarmTier string` (`json:"harm_tier,omitempty"`). In `EvaluateHQNotifyGate`, when `!isCritical && maxPerHour >= 2`, a `low`-harm push is suppressed with `Reason = "harm-budget-reserved"` whenever `len(next.SentAt) >= maxPerHour - 1`, guaranteeing the final hourly slot stays available for `medium`/`high` impact alerts.

### 3. Deterministic VoI Ranking, Silent Spot-Checks & Passive Omission Detection (`internal/hq/silentevo.go`)
- `EvaluateVoI(VoIInput) VoIVerdict`: pure function computing preventable harm `h_i = L(let go) - L(act)` and `NetUtility = PreventableHarm - InterruptCost`.
  - Actively focused (`UserFocusedOnTarget && FocusedIdleSec >= 0 && FocusedIdleSec < 60`) or `AlreadyMitigating` strictly yields `PreventableHarm = 0`, `Band = "certify_skip"`.
  - Otherwise scales `HarmWeight(HarmTier)` by clamped confidence `[0.1, 1.0]` and bounded staleness escalation `[1.0, 1.5]`, returning `certify_act`, `unresolved_inspect`, or `certify_skip`.
- `SelectSilentSpotChecks(stats, agents, now, budget)`: deterministic UTC-day-seeded selection (`budget` clamped to `[0, 3]`, default `2`) prioritizing `ShouldThrottle` categories first, then silently idle non-HQ worker panes (`>= 24h` idle, non-waiting/non-error). Every returned target sets `Silent = true`. Wired into `selfCheckSensor` only after the existing rate-limit and due gates pass.
- `DetectPassiveOmissions(recs, suppressed, windowSec)`: pure detector scanning human instructions (`Origin == "instruction"` or `Event == "UserPromptSubmit"`) landing within `windowSec` (default `1800s`) after a suppressed/skipped alert on the same pane, deduplicated per `(pane, category)`.

### 4. Calm Cross-Surface UI & Playbook v84
- Web (`hq-hub.js` / `style.css`), Mobile (`hqWorkspace.ts` / `HQOverview.tsx`), and macOS (`HQWorkspaceModels.swift` / `HQWorkspaceOverview.swift`) render a compact `High impact` / `高影响` pill only when `harm_tier == "high"`, keeping low/medium proposal cards uncluttered and adhering to `docs/design/UI-CRAFT.md`.
- Playbook v84 (`internal/hq/playbook/{en,zh}/{dispatch,maintenance}.md`) documents `--harm`, `--omission`, silent `spot-check:` audits, Dual-Window Hold discipline, and VoI check/notify rules.

## Risks & Trade-offs
- **Risk**: Changing `StatsByAbout` or `EvaluateHQNotifyGate` defaults could break existing Phase 2/4 tests.
  - **Mitigation**: Default empty `HarmTier` to `medium` (weight `3`) and anchor relative `now == 0` to `max(At)` so all existing Phase 2/4 unit and PBT tests behave identically while new Phase 5 behaviors activate cleanly on explicit `HarmTier`, omissions, and multi-week windows.
- **Risk**: Over-notifying during silent spot-checks.
  - **Mitigation**: Spot-checks attach only as hints on due `self-check` wakes (never waking independently) and explicitly instruct HQ to stay silent unless medium/high preventable harm is verified.
