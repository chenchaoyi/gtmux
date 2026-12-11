# Unified HQ Decisions & Calibration Model

> **Status**: Active design authority
> **Chinese twin**: [UNIFIED-DECISIONS-AND-CALIBRATION.zh.md](UNIFIED-DECISIONS-AND-CALIBRATION.zh.md)
> **Related authority**: [PROACTIVE-HQ.md](PROACTIVE-HQ.md) · [UI-CRAFT.md](UI-CRAFT.md) · [api/contract.md](../../api/contract.md)
> **Scope**: `internal/advice`, `internal/hqworkspace`, `internal/hq`, `internal/app`, `internal/server`, Web UI, macOS menu-bar app, and iPhone/iPad/Android app.

---

## 1. Motivation: Eliminating the Four-Way Split

As gtmux evolved from a passive tmux radar into a proactive chief-of-staff, four separate decision-like concepts accumulated across surfaces:

1. **Pane-level `waiting` / Needs Input**: live coding-agent prompts waiting on permission, plan, or question menus.
2. **Situation Board Zone A (`Waiting on your decision`)**: hand-maintained escalations in `notes/board.md`.
3. **Proactive `Proposals` tray**: non-blocking L1/L2 suggestions from `proposals.jsonl`, previously rendered *above* blocking `Needs Input` on Web and Mobile, and *below* it on macOS.
4. **CLI-only `gtmux advice` ledger**: HQ's internal judgment ledger (`advice.jsonl`), where standalone one-off advices remained `open` indefinitely (40–58 days in real usage) and SilentEvo calibration stayed invisible and untunable from every GUI.

Users should never have to decode internal storage boundaries (`tmux` hooks vs. `board.md` vs. `proposals.jsonl` vs. `advice.jsonl`) just to answer "what is blocked on me right now?" or "how do I tell HQ to stop nudging me about worktree cleanup?". This design collapses those four fragments into **three orthogonal user-facing concepts** with one strict ordering rule and one unidirectional feedback loop.

---

## 2. The Three-Concept Mental Model

Every surface—terminal CLI, macOS Workspace, Web HQ Hub, iPhone, and iPad—exposes the same three responsibilities without overlap:

| Concept | User Question | Contents & Rules |
|---|---|---|
| **1. Decisions (`待你拍板`)** | *"What needs my call right now?"* | One unified inbox ordered strictly by urgency: **Tier 1: Blocking (`阻塞待决`)** ALWAYS first, **Tier 2: HQ Suggestions (`HQ 建议`)** immediately below. Internal `advice` IDs are never exposed as a separate inbox. |
| **2. Situation Board (`态势板`)** | *"What is happening across my fleet?"* | Global operational snapshot (fleet health, active matters, host resources, handoff log) plus HQ's `notes/board.md` escalations with 1-click reply prefill into HQ chat. |
| **3. Knowledge & HQ Calibration (`知识与调教`)** | *"What should HQ remember, and how proactive should it be?"* | Two peer views under one Knowledge surface: **Knowledge Base** (reusable preferences, workflows, pitfalls) and **HQ Calibration** (30-day judgment scorecard, per-category proactivity overrides, omission reporting, and 1-tap feedback-to-KB capture). |

### Two-Tier Decisions Ordering

- **Tier 1 — Blocking (`阻塞待决`)**: Work cannot proceed without user action (`Matter.UserInput` with empty `answer_id`). Always rendered at the top in visual and DOM/accessibility order across Web, macOS, iPhone, and iPad.
- **Tier 2 — HQ Suggestions (`HQ 建议`)**: Non-blocking proactive `Proposal` cards ranked by preventable harm tier (`high` > `medium`/unset > `low`), newest first. Every card supports 1-tap **Approve**, **Defer**, **Dismiss** (with an optional inline short reason that never blocks single-click dismissal), and **Always allow** (restricted to reversible `L1`/`L2` proposals).

---

## 3. Unidirectional Lifecycle & Stale-Advice Expiration

Data flows strictly in one direction—never backward from long-lived knowledge into transient decision queues:

```mermaid
flowchart LR
    D["1. Decisions\n(Blocking + HQ Suggestions)"] -->|"Approve / Dismiss (+ reason) /\nAlways / Expired / Omission"| C["2. Calibration Ledger\n(advice.jsonl + overrides)"]
    C -->|"Always allow / Dismiss reason /\n1-tap Save to KB / distill"| K["3. Knowledge Base\n(Kind: preference / corrections)"]
    K -.->|"Consulted before next\nHQ proposal or dispatch"| D
```

### Automatic 7-Day Stale-Advice Expiration (`advice.ExpireStale`)

Standalone advices recorded directly via `gtmux advice` (outside a timed Proposal) previously lingered `open` forever once overtaken by events, inflating open counts without representing real pending decisions.

- **Default TTL**: `advice.DefaultAdviceTTLSec = 7 * 86400` (7 days).
- **Mechanics**: `advice.ExpireStale(now, ttlSec)` runs atomically under `.advice.lock`, scanning `open` entries with `at <= now - ttlSec` and appending `op:"mark", outcome:"moot", words:"auto-expired after <N>d"`. Re-running is idempotent; `moot` stays outside the acceptance-rate denominator.
- **Triggers**:
  - Automatically during due HQ `self-check` passes (`internal/hq/selfcheck.go`).
  - Opportunistically during calibration reads (`GET /api/hq/calibration` and `gtmux hq calibration status`), reporting the count in `expired_stale` when non-zero.
  - Manually on demand via `gtmux advice --expire-stale [--days 7] [--json]`.

### Proposal-Expiry Back-Sync

When a `Proposal` expires (`status == "expired"`) while its linked `advice_id` is still `open`, `reconcileExpiredProposalAdvice` (`internal/app/hq_proactive.go`) marks that advice `moot` (`words: "proposal expired"`) during proposal and calibration reads. An expired suggestion never leaves an orphaned `open` entry in `advice.jsonl`.

### Proposal Actions & Dismiss Reasons

- `approve` → marks linked advice `taken`.
- `always` (reversible `L1`/`L2` only) → marks linked advice `taken` and writes a `KindPreference` entry (`tags: ["autonomy", category, project?]`) into `internal/knowledge`.
- `dismiss` → marks linked advice `declined` with the user's optional `reason` stored in `advice.words`; when `reason` is non-empty, also queues a candidate under `corrections` (`knowledge.KnowledgeCapture`) and surfaces the item in `recent_feedback` for 1-tap KB capture (`best-practices` for `taken`, `corrections` for `declined`/`omission`) that HQ distills into long-lived rules.

---

## 4. User Calibration Overrides, Omissions & SilentEvo Interaction

### Storage & Acyclic Package Ownership

User category overrides live in `<HQHome>/calibration-overrides.json` (`0600`, atomic write under `.advice.lock`), owned directly by `internal/advice/overrides.go`. Because `internal/advice` is a leaf package above `internal/state`, every consumer—`StatsByAboutAt`, `CalibrationSummaryExtended`, `gtmux advice --tally`, `distillSensor`, `selfCheckSensor`, `gtmux hq calibration`, and HTTP `/api/hq/calibration*`—computes the exact same effective calibration without introducing circular imports.

### Override Modes & Effective Mode Resolution

Each category override accepts one of three normalized values (`NormalizeOverrideMode`):

| Mode | Aliases | Stored in file? | Effect on `AboutStats` | `effectiveMode` |
|---|---|---|---|---|
| `auto` | `""`, `"default"` | Removed (deleted) | Defers entirely to SilentEvo dual-window harm-weighted rules | `normal` \| `throttled` \| `l3_ready` |
| `normal` | `"active"` | Persisted (`"normal"`) | Forces category active: clears `shouldThrottle = false` (even if acceptance rate fell below the auto-throttle threshold) | `normal` |
| `quiet` | `"mute"`, `"muted"` | Persisted (`"quiet"`) | Forces category suppressed: sets `shouldThrottle = true` and `eligibleForL3 = false` | `quiet` |

In UI controls, these three modes are presented as **Auto (`自动`)** / **Active (`保持提醒`)** / **Quiet (`静音`)**.

### Interaction with SilentEvo Dual-Window Harm-Weighted Calibration

SilentEvo's automatic calibration (see [PROACTIVE-HQ.md §3 & §5](PROACTIVE-HQ.md)) remains the baseline whenever a category is in `auto` mode:

- **Harm weights**: `low = 1`, `medium = 3` (default), `high = 10`.
- **Dual-window hold gate**: compares the 7-day short window against the long window; disagreements set `holdState: "hold"` (`short-long-disagree`) to prevent policy thrashing.
- **Auto-throttle & L3 graduation**: standard categories auto-throttle at `< 30%` over `>= 5` decided (`< 20%` over `>= 8` decided for high-harm categories); `>= 85%` over `>= 5` decided with zero recent omissions sets `eligibleForL3 = true` (`effectiveMode: "l3_ready"`).
- **User override precedence**: `ApplyOverrides` overlays explicit user choices on top of `StatsByAboutAt`:
  - `quiet` immediately suppresses the category (`shouldThrottle = true`, `eligibleForL3 = false`, `throttleRecovered = false`, `holdState = "hold"`, `holdReason = "user-override"`, `effectiveMode = "quiet"`), even with zero samples. User-muted `quiet` categories are excluded from SilentEvo's automatic spot-checks (`SelectSilentSpotChecks`) and auto-throttled distill hints (`CalibrationSummaryExtended`).
  - `normal` immediately keeps the category active (`shouldThrottle = false`, `eligibleForL3 = false`, `throttleRecovered = false`, `holdState = "hold"`, `holdReason = "user-override"`, `effectiveMode = "normal"`), overriding automatic low-rate throttling while preserving historical stats for visibility.
  - Overridden categories with zero recent samples are still included (`holdReason: "user-override"`), and the four canonical proactive categories (`neglect`, `momentum`, `hygiene`, `autonomy_upgrade`) always appear in `BuildCalibrationSnapshot` so users can tune them before samples accumulate.

### Omission Reporting (`POST /api/hq/calibration/omission`)

Users can report an alert HQ missed directly from any surface (or CLI `gtmux hq calibration omission`). Recording an omission appends an atomic `omission` record to `advice.jsonl` (default `about: "general"`, `harm: "medium"`), journals `gtmux:audit:hq-calibration`, and feeds immediately into SilentEvo's Selective Labels recovery:

- In `auto` mode, a verified recent omission clears automatic throttling (`throttleRecovered = true`) and blocks premature `L3` graduation.
- An explicit user `quiet` override remains respected until the user switches the category back to `auto` or `normal`.

---

## 5. Cross-Surface Contracts & Layout Parity

### CLI Commands

- `gtmux hq calibration [status] [--json]` — prints the 30-day tally, per-category `effectiveMode`, acceptance rate, and overrides (reconciling expired proposals and expiring stale >7d advices first).
- `gtmux hq calibration override --about <cat> --mode auto|normal|quiet [--reason "..."] [--json]` — sets or clears a category override and journals `gtmux:audit:hq-calibration`.
- `gtmux hq calibration omission --what "..." [--about <cat>] [--harm low|medium|high] [--why "..."] [--json]` — records a verified HQ omission and returns `{ "id", "snapshot" }`.
- `gtmux advice --expire-stale [--days 7] [--json]` — marks open advices older than `N` days as `moot`.
- `gtmux advice --tally [--since 30d|12h|all] [--json]` — applies user overrides and labels overridden categories (`user:quiet` / `user:active`).

### HTTP Endpoints & Workspace Overview

All calibration endpoints are **owner-only** (master token or full paired device; share guests receive `403`, access group `hq`):

- `GET /api/hq/workspace`: `overview.decisions` adds `{ "blocking_count", "suggestions_count", "total_count" }` (`blocking_count` counts all open blocking `human_input` matters even when the preview list caps at 3; `suggestions_count == len(proposals)`).
- `GET /api/hq/calibration`: returns `CalibrationSnapshot` (`window_days`, `tally`, `categories`, `recent_feedback`, optional `overrides`, optional `expired_stale`).
- `POST /api/hq/calibration/override`: accepts `{ "about", "mode", "reason?" }` and returns the refreshed `CalibrationSnapshot`.
- `POST /api/hq/calibration/omission`: accepts `{ "what", "about?", "harm?", "why?" }` and returns `{ "id", "snapshot" }`.

Full request/response schemas and status codes live in [api/contract.md](../../api/contract.md).

### Surface Parity Matrix

| Surface | Unified Decisions Order | Dismiss Reason | HQ Calibration Panel |
|---|---|---|---|
| **Terminal CLI** | `gtmux hq workspace list --overview --json` (`overview.decisions`) + `gtmux hq proposals list` | `gtmux hq proposals act --action dismiss --reason "..."` | `gtmux hq calibration [status\|override\|omission]` |
| **Web HQ Hub** | Matters tab renders **Blocking** above **HQ Suggestions**; Situation Board Zone A keeps `board.md` escalations with 1-click reply prefill | Inline optional short-reason input on Dismiss | `Knowledge` tab segmented toggle: **Knowledge Base \| HQ Calibration** (scorecard, `Auto / Active / Quiet` controls, inline Omission form, 1-tap Save to KB capture) |
| **macOS Workspace** | `HQWorkspaceOverview` renders **Blocking** above **HQ Suggestions** | Inline optional short-reason input on Dismiss | `HQKnowledgeView` segmented toggle: **Knowledge \| HQ Calibration** backed by `gtmux hq calibration` |
| **iPhone & iPad** | `HQOverview` renders **Blocking** above **HQ Suggestions** (responsive wide columns on iPad) | Inline optional short-reason input on Dismiss | `KnowledgeSheet` segmented switch: **Knowledge \| HQ Calibration** backed by `/api/hq/calibration*` |

Every GUI calibration view follows [UI-CRAFT.md](UI-CRAFT.md): 4px spacing scale, symmetric divider padding, bounded desktop reading column (`<= 960px`), `>= 14px` stroke icons, and explicit hover/focus/active states.
