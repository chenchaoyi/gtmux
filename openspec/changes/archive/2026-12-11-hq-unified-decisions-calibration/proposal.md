# Change: Unified HQ Decisions & Calibration Model

## Why
Users currently encounter four fragmented decision-like concepts across gtmux:
1. Pane-level `Needs Input` / waiting prompts.
2. Situation Board Zone A (`Waiting on your decision` / `待你处理`).
3. Proactive HQ `Proposals` tray (`主动建议`), rendered above `Needs Input` on Web/Mobile and below it on macOS.
4. CLI-only `gtmux advice` ledger, where obsolete one-off suggestions remain `open` indefinitely (40–58 days in practice), and SilentEvo calibration is invisible and untunable from any GUI.

Users should not need to understand internal backend sources (`tmux` hooks, `board.md`, `proposals.jsonl`, `advice.jsonl`). From the user's perspective, gtmux should expose **three clean, orthogonal concepts**:
1. **Decisions (`待你拍板`)**: one unified inbox ordered strictly by urgency — **Tier 1: Blocking (`阻塞待决`)** first, **Tier 2: HQ Suggestions (`HQ 建议`)** immediately below — with cross-source deduplication and zero exposure of internal `advice` terminology.
2. **Situation Board (`态势板`)**: global operational status (fleet health, active matters, host resources, handoffs) with a compact unified Decisions summary rather than a separate competing queue.
3. **Knowledge & HQ Calibration (`知识与调教`)**: long-lived reusable rules in the Knowledge Base alongside a calm **HQ Calibration** sub-view where users inspect HQ's judgment scorecard, override per-category proactivity (`Auto` / `Active` / `Quiet`), report missed alerts (`Omission`), and promote recurring feedback into KB preferences in one tap.

## What Changes
- **Go Core (`internal/advice`, `internal/hqworkspace`, `internal/hq`, `internal/app`, `internal/server`)**:
  - Add 7-day default stale-advice auto-expiry (`advice.ExpireStale` + `gtmux advice --expire-stale`) and auto-sync expired proposals back to `advice.Moot`.
  - Add user calibration overrides persisted at `<HQHome>/calibration-overrides.json` (`auto` / `normal` / `quiet`) applied consistently across `StatsByAboutAt`, `CalibrationSummaryExtended`, `distill`, `selfcheck`, CLI, and HTTP.
  - Add `advice.BuildCalibrationSnapshot` exposing 30d tally, per-category stats (including canonical proactive categories `neglect`, `momentum`, `hygiene`, `autonomy_upgrade`), user overrides, effective modes, and recent feedback items with user words/omissions.
  - Add `Overview.Decisions` (`blocking_count`, `suggestions_count`, `total_count`) to workspace overview snapshots.
  - Add CLI subcommand `gtmux hq calibration [status|override|omission]` and owner-only HTTP endpoints `GET /api/hq/calibration`, `POST /api/hq/calibration/override`, and `POST /api/hq/calibration/omission`.
  - Bump HQ playbook to v86 teaching the unified Decisions model, stale-advice expiry, and respect for user calibration overrides.
- **Cross-Surface UIs (Web, macOS, iPhone, iPad)**:
  - Enforce consistent Decisions ordering across all surfaces: **Blocking (`阻塞待决`) ALWAYS above HQ Suggestions (`HQ 建议`)**.
  - Support optional short-reason input when dismissing a suggestion (written to `advice.words` and KB candidate flow).
  - Add calm **HQ Calibration (`HQ 调教`)** sub-view inside Knowledge & Calibration across Web, macOS, and Mobile/iPad with per-category `Auto` / `Active` / `Quiet` toggles, inline Report Omission form, and one-tap Save to KB on recent feedback.
  - Align `mobileapp/src/api/hqWorkspace.ts` `HQAboutStats` types with Go `advice.AboutStats`.
- **Bilingual User & Technical Docs**:
  - Add `docs/design/UNIFIED-DECISIONS-AND-CALIBRATION.{md,zh.md}`.
  - Update `docs/design/PROACTIVE-HQ.{md,zh.md}`, `api/contract.md`, `docs/guides/hq-supervisor.{md,zh.md}`, `docs/guides/phone-and-web.{md,zh.md}`, `docs/cli.{md,zh.md}`, and `docs/phone.{md,zh.md}`.

## Surfaces
- **Terminal (CLI)**: `gtmux hq calibration [status|override|omission]`, `gtmux advice --expire-stale`, updated `gtmux advice --tally` displaying user overrides and effective modes, and HQ playbook v86.
- **Menubar (macOS)**: `HQWorkspaceOverview` enforces Blocking-first Decisions ordering with optional dismiss reason; `HQKnowledgeView` adds a `Knowledge / HQ Calibration` segmented view backed by `gtmux hq calibration` with category mode toggles, omission reporting, and one-tap KB capture.
- **Phone (iPhone & Android)**: `HQOverview` renders Blocking above HQ Suggestions with optional dismiss reason; `KnowledgeSheet` adds a `Knowledge / HQ Calibration` segmented switch with category toggles, omission reporting, and one-tap KB capture.
- **iPad**: Shares the responsive `HQOverview` and `KnowledgeSheet` calibration controls with bounded readable columns and touch-friendly controls.
- **Web**: HQ Hub Matters tab renders Blocking above HQ Suggestions with optional dismiss reason; Situation Board Zone A aligns with the unified Decisions summary; Knowledge tab adds a `Knowledge / HQ Calibration` segmented view with category toggles, omission reporting, and one-tap KB capture.
