# Design: Unified HQ Decisions & Calibration Model

## 1. Three-Concept Mental Model
All user surfaces present three clean, non-overlapping responsibilities:
1. **Decisions (`待你拍板`)**: Every pending item asking for user action, strictly layered by urgency:
   - **Blocking (`阻塞待决`)**: Work cannot proceed without user action (`Matter.UserInput` with empty `answer_id` and unmatched `board.md` decisions).
   - **HQ Suggestions (`HQ 建议`)**: Non-blocking proactive `Proposal` cards (`approve` / `defer` / `dismiss` [+ optional short reason] / `always`).
2. **Situation Board (`态势板`)**: Global operational picture (fleet health, active matters, host resources, handoffs) with a compact unified Decisions summary.
3. **Knowledge & HQ Calibration (`知识与调教`)**:
   - **Knowledge Base**: Timeless, reusable user preferences, workflows, and pitfalls.
   - **HQ Calibration**: Historical judgment scorecard, category-level proactivity overrides, missed-alert (`omission`) reporting, and one-tap promotion of recurring feedback into KB preferences.

Data flows strictly in one direction:
`Decision (Blocking / Suggestion) → Calibration Ledger (advice.jsonl) → Knowledge Base (preferences / corrections)`.

## 2. Storage & Acyclic Package Ownership
- `internal/advice/overrides.go` owns `<HQHome>/calibration-overrides.json` (0600, atomic write under `.advice.lock`). Because `internal/advice` is a leaf package above `internal/state`, `hq`, `app`, `distill`, `selfcheck`, and HTTP handlers all consume the exact same effective calibration without circular imports.
- Override modes:
  - `""` / `"auto"`: Defer to automatic SilentEvo dual-window harm-weighted calibration.
  - `"normal"`: Force category active (clears `ShouldThrottle`, sets `EffectiveMode = "normal"`).
  - `"quiet"`: Force category suppressed (`ShouldThrottle = true`, sets `EffectiveMode = "quiet"`).
- `advice.ExpireStale(now, ttlSec)` (default `7 * 86400` seconds) atomically appends `op:"mark", outcome:"moot", words:"auto-expired after 7d"` for open advices older than the TTL. Invoked opportunistically during HQ self-check / calibration reads (when running from HQ home or owner server) and explicitly via `gtmux advice --expire-stale`.
- When `hqworkspace` expires an open proposal (`Status == expired`), `internal/app/hq_proactive.go` reconciles its linked `AdviceID` to `advice.Moot` if still open.

## 3. HTTP & CLI Contracts
- `GET /api/hq/calibration` (owner-only) & `gtmux hq calibration status --json`:
  ```json
  {
    "window_days": 30,
    "tally": { "given": 12, "taken": 8, "declined": 2, "moot": 1, "open": 1, "omissions": 1 },
    "categories": [
      {
        "about": "hygiene",
        "given": 5, "taken": 2, "declined": 3, "moot": 0, "open": 0, "omissions": 0,
        "harmWeightedRate": 0.4, "takenRate": 0.4, "hasRate": true,
        "shouldThrottle": false, "eligibleForL3": false, "throttleRecovered": false,
        "holdState": "hold", "userOverride": "", "effectiveMode": "normal"
      }
    ],
    "recent_feedback": [
      { "id": "a12", "at": 1796347668, "what": "...", "about": "hygiene", "harmTier": "medium", "outcome": "declined", "words": "Only remind on weekends", "markedAt": 1796350000 }
    ]
  }
  ```
- `POST /api/hq/calibration/override` (owner-only) & `gtmux hq calibration override --about <cat> --mode auto|normal|quiet [--reason "..."]`:
  Updates `<HQHome>/calibration-overrides.json`, journals `gtmux:audit:hq-calibration`, and returns the refreshed `CalibrationSnapshot`.
- `POST /api/hq/calibration/omission` (owner-only) & `gtmux hq calibration omission --what "..." [--about <cat>] [--harm low|medium|high] [--why "..."]`:
  Calls `advice.RecordOmission`, journals `gtmux:audit:hq-calibration`, and returns `{ "advice": ..., "snapshot": ... }`.

## 4. UI Craft & Cross-Surface Alignment
- Blocking items ALWAYS render above HQ Suggestions on Web (`app.js`), macOS (`HQWorkspaceOverview.swift`), and Mobile/iPad (`HQOverview.tsx`).
- Dismissing a suggestion offers an inline, zero-friction optional short-reason input without blocking single-click dismissal.
- HQ Calibration sits behind a clean segmented toggle inside the Knowledge surface (`Knowledge Base` | `HQ Calibration`), honoring `docs/design/UI-CRAFT.md` (4px spacing rhythm, symmetric divider padding, bounded desktop reading column `<= 960px`, explicit hover/focus/active states, `>= 14px` SVG icons).
