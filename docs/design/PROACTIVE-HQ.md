# Proactive HQ — Architecture & Phased Design Authority

> **Status**: Active design authority (Phases 1–5 + Unified Decisions & Calibration implemented)
> **Chinese twin**: [PROACTIVE-HQ.zh.md](PROACTIVE-HQ.zh.md)
> **Related authority**: [UNIFIED-DECISIONS-AND-CALIBRATION.md](UNIFIED-DECISIONS-AND-CALIBRATION.md)
> **Scope**: Terminal CLI, `gtmux serve` sensors, `internal/hq`, `internal/knowledge`, `internal/advice`, `internal/hqsurface`, `internal/hqwake`, `internal/hqworkspace`, macOS menu bar, iPhone/iPad, and Web.

---

## 1. Thesis & Guiding Principles

Making HQ behave like a genuine **Personal Assistant / Chief-of-Staff** does **not** mean waking HQ more often or pushing more notifications. Empirical benchmarks (2024–2026: *ProactiveBench*, *ProAgentBench*, *PROEVENT*) show that frontier LLMs have a strong **over-actuation bias**—intervening in >70% of situations where silence was expected.

True proactivity is:

$$\text{Proactive Value} = \text{Zero-Token Signal Quality} \times \text{Preference Alignment} \times \text{Interruption Timing} \times \text{Safe Follow-Through}$$

Grounded in HCI decision theory (Horvitz's *Mixed-Initiative Expected Utility*, $EU = P(\text{need}) \cdot V(\text{action}) - C(\text{interruption})$; Züger & Fritz's *FlowLight* developer interruptibility and cognitive breakpoints; CHI 2025 *Inner Thoughts* covert state tracking vs. overt interruption; *Collaborative Gym* shared workspace; tripartite Episodic/Semantic/Procedural memory with temporal conflict succession; and Xin Heng, Tote AI, *"SilentEvo: How Proactive Agents Learn What to Check, Keep, and Change"*, Nov 2026), gtmux's architecture builds on five strict invariants:

### Non-Negotiable gtmux Invariants
1. **Deterministic Sensors Before LLM Tokens (Zero-Change Gate)**: `gtmux serve` never calls an LLM and never wakes HQ when nothing material changed. High-frequency monitoring stays in single-goroutine deterministic Go sensors.
2. **Split Awareness from Surfacing**: Full awareness lives pull-side (`gtmux events --since-seq`, `gtmux digest`, `hqworkspace`); surfacing to the human is gated by HQ's judgment, user preferences, quiet schedule, and interruptibility.
3. **Hard HQ Role Boundary**: HQ coordinates via `gtmux` verbs, read-only `tmux capture-pane`, and HQ records. Project engineering—and project-side probes outside deterministic core sensors—belongs to workers.
4. **Never Fight the Commander ("Yield-to-Commander" & Draft Safety)**: HQ never clobbers an unsubmitted draft (`dispatch.BoxEmpty`), never answers another agent's permission/decision prompt as the user, and **always yields immediately** when a user has already stepped into a pane or repo.
5. **Honest Evidence & Reversible Autonomy**: Idle/`Stop`/queued send never proves goal completion. Destructive or irreversible actions remain hard human gates (L4).

---

## 2. System Architecture Overview

```mermaid
flowchart TB
    subgraph S1["1. Deterministic Zero-Token Sensors (gtmux serve)"]
        P1["Pane & Fleet Radar\n(waiting / stuck·working / crash)"]
        P2["Workspace & Loop Radar\n(matter·neglect / GoalHold / advice)"]
        P3["Off-Pane Read-Only Probes\n(Phase 3: local git default / opt-in gh PR+CI)"]
        P4["Presence & Rhythm Sensor\n(hqSchedule quiet hours / Phase 2: HID+tmux flow)"]
    end

    subgraph S2["2. Timing & Utility Gate (0-Token)"]
        G1["Quiet Schedule + Interruptibility Gate\n(Zero-change gate / Cooldown / Breakpoint batching)"]
    end

    subgraph S3["3. HQ Cognition & Preference Layer"]
        K1["KB Preference & Taste Engine\n(Kind: preference / advice feedback / consult)"]
        H1["HQ Chief-of-Staff\n(Evaluate neglect, momentum & timing)"]
        Y1["Yield-to-Commander Guard\n(Real-time anti-collision pre-flight check)"]
        A1["Calibrated Autonomy Ladder (L0–L4)"]
    end

    subgraph S4["4. Calm Multi-Surface Delivery & Closed Loop"]
        U0["L0 Silent Update\n(board / workspace / KB)"]
        U1["L1 Proposal Tray (Phase 2)\n(1-tap Approve / Defer / Dismiss / Always)"]
        U2["L2 Horizon & Breakpoint Brief\n(horizon·brief morning / EOD / return)"]
        U3["L3 HQ-Synthesized Mobile & Desktop Push (Phase 2)\n(Dynamic summary of attention-worthy sessions)"]
    end

    P1 & P2 & P3 --> G1
    P4 --> G1
    G1 -->|"Only on threshold crossing or due horizon"| H1
    K1 <-->|"Consult before acting · Learn from outcomes"| H1
    H1 --> A1
    A1 -->|"L2 autonomous action"| Y1
    Y1 -->|"Clear"| U0 & U2
    Y1 -.->|"User just acted → Abort & Yield"| U0
    A1 --> U0 & U1 & U2 & U3
    U1 & U2 & U3 -->|"Taken / Declined / Deferred feedback"| K1
```

---

## 3. The Four Pillars

### Pillar 1: KB-Native Preference & Taste Engine

Instead of bolting on a separate black-box memory service, user preferences live inside `internal/knowledge` (append-only, local, cgo-free, human-auditable, dream-reviewable):

- **First-class `KindPreference = "preference"`** (`internal/knowledge/axes.go`): Distinct from `facts`, `howto`, `pitfalls`, `judgment`, and `decisions`. Rendered with dedicated bilingual labels across CLI, macOS, Mobile, and Web (`User preference` / `用户偏好`).
- **Five preference sub-domains** (carried via tags/structure):
  1. `communication`: briefing verbosity, format (tables vs. prose), escalation phrasing.
  2. `priority`: project/repo ranking, what deserves immediate interruption vs. end-of-day bundling.
  3. `autonomy`: per-repo and per-action-class standing permissions (L0–L4 overrides).
  4. `rhythm`: working hours, preferred briefing windows, focus-protection preferences.
  5. `workflow`: preferred agents/models/effort presets, testing/review rituals before PR/release.
- **Role-scoped consultation (`internal/knowledge/consult.go`)**:
  - New HQ decision actions: `communicate`, `prioritize`, `propose`, `escalate`.
  - `KindPreference` entries are directly consultable by `role == "hq"` (and kept out of generic worker dispatch echo unless explicitly `machine`/`repo` scoped).
- **Closed feedback loop from `internal/advice`**:
  - `advice.StatsByAboutAt(live, now, since)` (and `StatsByAbout`) computes per-category `Given / Taken / Declined / Moot / Open / Omissions`, harm weights (`low=1`, `medium=3`, `high=10`), and `TakenRate` across both a 7-day short window and the long window.
  - **Acceptance-rate circuit breaker, Dual-Window Hold Gate & Omission Recovery**: standard categories with `Taken + Declined >= 5` and `TakenRate < 30%` flag `ShouldThrottle = true` (high-harm categories require `>= 8` decided and `< 20%`); `>= 85%` over `>= 5` decided with zero recent omissions flags `EligibleForL3 = true` (for an explicit `autonomy_upgrade` proposal, never silent promotion). When short and long windows disagree, `HoldState = "hold"` (`short-long-disagree`) prevents policy thrashing; any verified recent omission (`gtmux advice --omission` or `POST /api/hq/calibration/omission`) clears throttling (`ThrottleRecovered = true`) and blocks L3 graduation to break Selective Labels blindness.
  - **7-day stale-advice auto-expiry & user calibration overrides**: `advice.ExpireStale` (default TTL 7 days, triggered on due self-checks, calibration reads, and `gtmux advice --expire-stale`) marks obsolete open standalone advices `moot`, and expired proposals sync their linked `advice_id` to `moot`. Users can inspect the 30-day scorecard and override any category (`auto` / `normal` / `quiet`, stored in `<HQHome>/calibration-overrides.json`) via `gtmux hq calibration [status|override|omission]` or owner-only `/api/hq/calibration*` endpoints; `normal` keeps a category active regardless of low-rate throttling while `quiet` forces suppression (`shouldThrottle = true`, `eligibleForL3 = false`). See [UNIFIED-DECISIONS-AND-CALIBRATION.md](UNIFIED-DECISIONS-AND-CALIBRATION.md).
  - Phase 4 extended `internal/mine` beyond negativity-only pushback to capture positive approvals (`KindApproval`), per-project focus heatmaps (`TopProjects`), and temporal conflict succession (`preference drift`) in `knowledge dream`.

### Pillar 2: Interruptibility, Timing & HQ-Synthesized Push Engine

- **Machine-enforced schedule (`internal/hqsurface/config.go`, Phase 1)**:
  - `hqSchedule` in `~/.config/gtmux/config.json`:
    ```json
    {
      "hqSchedule": {
        "quietStart": "23:00",
        "quietEnd": "08:30",
        "morningBrief": "09:30",
        "eodBrief": "18:30",
        "weekendQuiet": false
      }
    }
    ```
  - `ResolveThresholdAt(now)` enforces `SurfaceCritical` during configured quiet hours (supporting overnight ranges like `23:00`–`08:30` and optional weekend quiet), overriding soft `LOCAL.md` prose across terminal, desktop, and mobile surfaces. Manual `gtmux quiet on` and `GTMUX_QUIET`/`GTMUX_SURFACE_TIER` retain override precedence; critical perception degradations are never silenced.
- **User presence & cognitive breakpoints (Phase 2)**:
  - Deterministic `UserAttentionState` combining macOS HID idle time and tmux client input burstiness: `DeepFocus` (hold non-urgent), `Breakpoint` (window switch / task finish / return from AFK > 20–30m — optimal delivery window), `Available`, and `Away` (HID idle > 5m / locked).
- **HQ-Synthesized Dynamic Mobile Push (Phase 2)**:
  - Unlike raw worker alerts (`waiting`/`error`/`done`) or rigid predefined notification strings, HQ gains a dedicated, rate-limited push verb (`gtmux hq notify` → `channel: "hq-highlight"`):
    - **Content**: HQ's own concise 1–2 sentence synthesis of *why* a session, matter, or decision deserves the user's attention right now (with exact deep-link to the target session or workspace matter).
    - **Gating**: Machine-enforced quiet-hours gate, `deep_focus` suppression, opt-in `--away-only` (default `false`), Value-of-Information focus skip (`EvaluateVoI` suppresses non-critical pushes when the commander is actively focused `<60s` on the target pane without consuming hourly quota), rolling per-hour cap (default `3/h`) with final-slot reservation against `low`-harm chatter (`harm-budget-reserved`), and content/matter deduplication (`2h`).

### Pillar 3: Neglect & Blind-Spot Radar

All continuous monitoring runs in `gtmux serve`'s single-goroutine slow tick with zero LLM tokens and strict zero-change gating:

1. **Stale Matter & Closure-Audit Trigger (`matter·neglect`, Phase 1 — `internal/hq/matterwatch.go`)**:
   - Evaluates `hqworkspace` open matters (`Health == "stale"` at 24h/48h or `ClosureAudit == true` at ≥2 hold extensions / ≥7d).
   - Emits a single coalesced `matter·neglect` wake (standing priority, attention grade) with 24h per-matter dedup cooldown, turning passive UI badges into proactive follow-up.
2. **Spinning / Stalled-Working Worker Detector (`stuck·working`, Phase 1 — `internal/hq/spinwatch.go`)**:
   - Complements `stuck·waiting` by tracking panes continuously in `working` status past a bounded threshold (default 25m) without leaving `working` or completing a turn.
   - Fires once per working episode (never on HQ itself), enabling HQ to inspect and intervene (e.g., cascade to `deep` or suggest splitting the task) before the worker burns through its context window.
3. **Scheduled Horizon Brief Trigger (`horizon·brief`, Phase 1 — `internal/hq/horizon.go`)**:
   - Fires once per configured `morningBrief` / `eodBrief` daily slot, **strictly zero-change gated**: skips completely (0 tokens) if there are no stale/open matters needing attention, no waiting/spinning panes, no open overdue advice, and no unconsumed fleet changes. Suppressed during quiet hours.
4. **Off-Pane Read-Only Repo & PR/CI Probes (Phase 3)**:
   - **Local Git Hygiene (default on for active non-supervisor tmux panes)**: single-flight, bounded (default `20m` via `hqProactive.gitIntervalMinutes`), strictly read-only inspection of dirty worktrees (including user-direct non-spawn worktrees), unpushed commits > `24h` (`gitUnpushedHours`), clean merged worktrees eligible for reap, and **cross-pane same-repo/branch edit conflicts**.
   - **Open PR & CI Cache Probe (explicit opt-in via `hqProactive.prWatch: true` when `gh` is authenticated)**: cached read-only checks for green-CI unmerged PRs (after 1h grace window), failing CI with idle/exited workers, and `CHANGES_REQUESTED` reviews with no active worker on that branch.
   - **Condition-Driven `GoalHold` (Phase 3)**: upgrades `GoalHold` from wall-clock polling to deterministic condition triggers (`on_pane_done`, `on_pr_ci`, `on_user_return`, `on_resource_ok`).

### Pillar 4: Calibrated Autonomy (L0–L4), Proposals & Yield-to-Commander Guard

#### Autonomy Ladder
| Level | Mode | Policy & Examples |
|---|---|---|
| **L0** | Observe only | Silent update to board / workspace / KB. |
| **L1** | Prepare & Propose | HQ verifies read-only state and files a structured Proposal card for 1-tap approval. |
| **L2** | Act & Notify (Reversible — enabled by default for configured safe actions) | Clean merged worktree reap, read-only PR/code-review scout dispatch, 1x transient crash resume, optional survey dismissal. **Every L2 action MUST pass the Yield-to-Commander Guard immediately before execution.** |
| **L3** | Graduated Standing Permission | Explicitly granted by the user (`Always allow`) or promoted with user confirmation after repeated approvals for a specific `(action, project)`. |
| **L4** | Hard Human Gate (Never Auto) | Production/store releases, `git push --force`, deleting unmerged work, answering another agent's permission/credential prompt, modifying access/security policies. |

#### Yield-to-Commander Real-Time Anti-Collision Protocol (`internal/hq/yieldguard.go`, Phase 1+)
Enabling L2 autonomous actions introduces a real hazard: **if the user just typed an instruction in a window and HQ acts on slightly older state, HQ and the user collide in the same pane or repo.**

Every L2 autonomous action MUST pass a deterministic, synchronous pre-flight interlock (`CheckCommanderYield`) right at execution time:

1. **Freshness TTL Fence**: Each L2 plan carries `PlannedAt` and `ObservedSeq`. If `Now - PlannedAt > MaxAgeSec` (default `30s`), the plan is stale → **yield & re-sense**.
2. **Event-Journal Instruction Fence**: Query the append-only event journal for any user-originated event (`origin == "instruction"` or `UserPromptSubmit`) on the target pane or session with `seq > ObservedSeq`. If present → **abort & yield (`user-instruction-after-plan`)**.
3. **Live Pane Activity & Draft Guard**:
   - If the target pane is currently `working` or `waiting` → **abort & yield (`pane-busy`)**.
   - If the target pane has an unsubmitted non-empty draft or an unreadable composer (`dispatch.BoxEmpty` fails) → **abort & yield (`draft-or-unclear-composer`)**.
   - If a human client is actively focused in the target pane (or another live pane sharing the same repo/worktree) within the recent-activity window → **abort & yield (`active-user-focus`)**.
4. **Repo/Branch Action Lease (Phase 2/3)**: Single-flight lock keyed by `(repo_root, branch, action_kind)` so overlapping ticks or concurrent workers cannot collide on the same worktree or PR.

On any yield, `EnforceCommanderYield` (wired via `--l2 [--observed-seq N] [--planned-at N]` on `gtmux send` and `gtmux reap`) releases any acquired action lease, executes **nothing**, logs a `gtmux:audit:yielded` (`yielded-to-user`) record with the exact reason, and never pesters the user about the aborted action.

#### First-Class Proposal Card & Blocking-First Decisions Hierarchy (Phase 2, Phase 5 & Unified Model)
Across CLI (`gtmux hq proposals`), macOS Workspace, Mobile/iPad, and Web, user decisions follow one strict two-tier hierarchy (`Overview.decisions`: `blocking_count`, `suggestions_count`, `total_count`; see [UNIFIED-DECISIONS-AND-CALIBRATION.md](UNIFIED-DECISIONS-AND-CALIBRATION.md)):
- **Tier 1 — Blocking (`Needs Input` / `阻塞待决`)** ALWAYS renders above **Tier 2 — HQ Suggestions (`Proposals` / `HQ 建议`)** in visual and DOM/accessibility order.
- Proposal schema: `id`, `category` (`neglect | momentum | hygiene | autonomy_upgrade`), `project`, `matter_id`, `summary`, `why_now`, `evidence_refs`, `proposed_action`, `autonomy_level`, `reversibility`, `harm_tier` (`low | medium | high`, default effective `medium`; active proposals sort high-harm first), `status`, `created_at`, `expires_at`, `decided_at`, `decision_reason`, `defer_until`, `advice_id`.
- 1-tap actions: **Approve**, **Defer**, **Dismiss (with inline optional short reason)**, **Always allow (≤L2 reversible)**. Every disposition feeds directly back into `advice.jsonl` (and `Knowledge / HQ Calibration`), while expired proposals back-sync their open `advice_id` to `moot`. Web, Mobile, and macOS display a calm `High impact` / `高影响` pill strictly when `harm_tier == "high"`.

---

## 4. Phased Delivery Roadmap & Success Metrics

| Phase | Scope | Status |
|---|---|---|
| **Phase 1: Foundation** | Bilingual design authority (`PROACTIVE-HQ.{md,zh.md}`); KB `KindPreference` + HQ consult actions (`communicate`/`prioritize`/`propose`/`escalate`); `advice` per-category stats & `<30%` throttle flag; machine-enforced `hqSchedule` quiet hours; `stuck·working`, `matter·neglect`, and zero-change-gated `horizon·brief` sensors; deterministic `CheckCommanderYield` anti-collision guard; Playbook v80. | **Implemented** |
| **Phase 2: Proposals, Breakpoints & HQ Push** | First-class `Proposal` surface (CLI `gtmux hq proposals` + HTTP `/api/hq/proposals` + macOS/Mobile/Web Proposal Tray) with 1-tap feedback into `advice` & KB `RecordPreference`; CGO-free macOS HID + tmux `DeepFocus / Breakpoint / Available / Away` estimator; `gtmux hq notify` (`POST /api/hq/notify`) for HQ-synthesized dynamic mobile push (`hq-highlight`, quiet-hours/DeepFocus/rate/dedup gated); repo/branch single-flight action lease integrated into `CheckCommanderYield`; Playbook v81. | **Implemented** |
| **Phase 3: Off-Pane Radar & Condition Holds** | Default-on read-only offline local `git` hygiene & dual-pane same-branch conflict probe (`gitwatch.go`, `git·hygiene`); explicit opt-in `gh` PR/CI cache probe (`prwatch.go`, `pr·watch`); condition-driven `GoalHold` (`on_pane_done`, `on_pr_ci`, `on_user_return`, `on_resource_ok`, zero-write-when-idle `EvaluateHoldTriggers`); Playbook v82. | **Implemented** |
| **Phase 4: Implicit Taste & Self-Calibration** | Positive-approval (`KindApproval`) & per-project focus (`TopProjects`) mining in `internal/mine` with spool routing (`best-practices/pref-mined-*`); `advice.AboutStats.EligibleForL3` (`>=85%` over `>=5` decided) & `CalibrationSummary` surfaced in `gtmux advice --tally [--json]` and zero-change-gated `distillSensor` hints; overlapping & >90d stale `KindPreference` drift detection in `knowledge dream`; Playbook v83 & `PBT-027`. | **Implemented** |
| **Phase 5: SilentEvo Self-Evolution** | Preventable harm tiers (`low=1`, `medium=3`, `high=10`) across `advice`, harm-first `OpenProposals` ranking + calm cross-surface `High impact` badge (Web/Mobile/macOS), and `EvaluateHQNotifyGate` final-slot reservation (`harm-budget-reserved`); verified silent omissions (`gtmux advice --omission`) with automatic throttle recovery (`ThrottleRecovered`) & Dual-Window Hold Gate (`StatsByAboutAt` comparing 7d short vs long windows, high-harm conservative floor); deterministic `EvaluateVoI` (`h_i = L(let go) - L(act)`), day-seeded bounded silent `SelectSilentSpotChecks` wired into due `selfCheckSensor` hints, and `DetectPassiveOmissions`; Playbook v84 & `PBT-030`. | **Implemented** |
| **Unified Decisions & Calibration** | Blocking-first unified Decisions hierarchy (`Overview.decisions`) across Web/macOS/Mobile/iPad with inline optional dismiss reasons; 7-day `advice.ExpireStale` & proposal-expiry back-sync; `<HQHome>/calibration-overrides.json` (`auto`/`normal`/`quiet`) wired into `StatsByAboutAt`, `distill`, `selfcheck`, `gtmux advice --tally`; `gtmux hq calibration [status\|override\|omission]` & owner-only `/api/hq/calibration*` driving the cross-surface `Knowledge / HQ Calibration` panel; see [UNIFIED-DECISIONS-AND-CALIBRATION.md](UNIFIED-DECISIONS-AND-CALIBRATION.md). | **Implemented** |

### North-Star Metrics
- **Proposal / Advice Acceptance Rate**: ≥ 60% overall; automatic downgrade/recalibration below 30% (≥ 5 samples; high-harm categories hold until ≥ 8 samples and < 20%, with automatic omission recovery).
- **Deep-Focus False Interruptions**: → 0% for non-L3 events (enforced via `deep_focus` gate and `EvaluateVoI` active-focus suppression).
- **Commander Collision Rate**: 0 concurrent HQ/user conflicts on L2 actions (tracked via `gtmux:audit:yielded` / `yielded-to-user` catches vs. user pushback).
- **Zero-Change Silence Discipline**: 100% silence on `horizon·brief`, `matter·neglect`, `distillSensor`, and `selfCheckSensor` when nothing changed or needs attention.

---

## 5. Research References & Design Lineage

Phase 5's self-evolution mechanisms directly adapt four decision-theoretic insights from:

- **Xin Heng (Tote AI), *"SilentEvo: How Proactive Agents Learn What to Check, Keep, and Change"*, Nov 2026.**
  - **Selective Labels & Omission Audit**: Breaks permanent blindness on throttled categories via verified silent omissions (`gtmux advice --omission`, `ThrottleRecovered`), bounded daily silent spot-checks (`SelectSilentSpotChecks` on due `selfCheckSensor` passes), and zero-interruption passive omission detection (`ExtractSuppressedAlerts` + `DetectPassiveOmissions`).
  - **Preventable-Harm Weighting ($h_i = L(\text{let go}) - L(\text{act})$)**: Replaces flat count weighting with explicit harm tiers (`low=1`, `medium=3`, `high=10`) across advice calibration, harm-first `OpenProposals` ranking, and `EvaluateHQNotifyGate` final-slot reservation (`harm-budget-reserved`).
  - **Learning When to Hold**: Introduces the Dual-Window Hold Gate (`StatsByAboutAt` comparing 7-day short vs. long windows) so transient bursts never thrash throttling or L3 graduation policy.
  - **VoI-Driven Check & Notify Certification**: Adapts SilentEvo's `certify_act / unresolved_inspect / certify_skip` bands into deterministic `EvaluateVoI`, wired into `POST /api/hq/notify` so actively focused (`<60s`) or already-mitigating targets certify zero preventable harm without LLM cost.
  - *Deliberate gtmux divergence*: Unlike SilentEvo's online bandit/LLM judge loop, gtmux keeps all sensing, gating, VoI scoring, and spot-check sampling 100% deterministic, zero-token Go inside `gtmux serve`—reserving LLM turns strictly for HQ's bounded chief-of-staff judgment.

Additional foundational references informing Phases 1–4:
- Eric Horvitz, *"Principles of Mixed-Initiative User Interfaces"* (CHI 1999) — Expected Utility gating.
- Manuela Züger & Thomas Fritz, *"Interruptibility of Software Developers and its Prediction Using Psycho-Physiological Sensors"* / *FlowLight* (CHI 2015 / 2017) — flow protection and cognitive breakpoints.
- *Inner Thoughts* (CHI 2025) — separating covert state tracking from overt interruption.
- *Collaborative Gym* (2025) — shared human-agent workspace and non-blocking proposals.
- *ProactiveBench* / *ProAgentBench* / *PROEVENT* (2024–2026) — empirical characterization of LLM over-actuation bias.
