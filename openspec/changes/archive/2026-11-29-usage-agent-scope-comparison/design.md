# Design: Usage & Limits Agent Scope and Comparative Analysis

## Context

Users run diverse coding agents side by side (`Claude Code`, `Codex`, `Antigravity`, `Kimi Code`, `DeepSeek Harness`, `Gemini`, `Cursor`, `opencode`). Each agent exposes a different combination of capacity and telemetry:
- **Subscription quota windows**: `Claude Code` (5h + weekly all-models + per-model weekly) and `Codex` (5h session and/or weekly window + `plan_type`).
- **Monetary wallet balances**: `DeepSeek Harness` (`CNY`/`USD` recharge & bonus decimal strings).
- **Transcript token + context-window telemetry without local account quota**: `Antigravity` (`PLANNER_RESPONSE`) and `Kimi Code` (`wire.jsonl` `step.end` + `llm.request.maxTokens`).

## Architecture & Decisions

1. **Persistence via Hidden-Agent Set (`gtmux.usage.hiddenAgents.v1`) + Ephemeral Focus Filter**:
   - Storing `hiddenAgents: string[]` (default empty) ensures newly installed or newly active agents appear automatically without manual onboarding, and keeps all existing default-state E2E/unit tests deterministic.
   - In addition to toggling persistent agent visibility in the `Manage agents` (`选择 Agent`) tray, tapping an agent pill on the scope bar focuses or multi-selects active comparison targets on the fly (`focusedAgents`), scoping `Limits & balances`, `Output tokens` (including the 366-day heatmap via `DayOut.by_agent`), `Comparative analysis`, and `Sessions`.

2. **Factual Window Pace & Headroom Calculation**:
   - When a current `UsageWindow` carries `reset_unix > now` and a known rolling duration (`hour` = 3600s, `session` = 18000s, `day` = 86400s, `week` / `week-all` / `week-model` = 604800s), elapsed fraction is `clamp(1 - (reset_unix - now) / spanSec, 0, 1)`.
   - Comparing `pct_used` against `elapsedPct` yields factual window pacing (`pct_used - elapsedPct >= 15` → ahead of reset pace; `<= -10` → plenty of headroom; otherwise on pace) without inventing token-to-percent conversions.
   - Visual bar color continues to obey `quotaTone(tier, pct, dark)` (`DESIGN §9` / `usage-bar-tiers`) exclusively.

3. **Multi-Archetype Agent Limit Cards**:
   - **Quota Card**: Header with avatar, agent name, `plan_type` pill (`Pro`, `Max`, etc.), and tightest-window headroom badge; per-window progress bar with elapsed-time tick, `% used` / `% left`, reset countdown, and pace note.
   - **Balance Card**: Exact currency amounts per wallet (`Recharge` / `Bonus`), never summed across currencies.
   - **Context Capacity Card**: Shown for selected token-tracked agents without a live quota/balance row when they have active sessions or recorded usage, displaying live session count, peak context occupancy (`ctx %`), and honest source scope (`Session context · No local account quota`).

4. **Comparative Analysis Studio & Non-Status Series Palette**:
   - Uses a calm, non-status categorical palette (indigo, slate-blue, violet, teal-slate, warm-stone) so share bars never mimic status red/amber/green/cyan.
   - Computes share %, 7d daily average, today-vs-average ratio (`today / (week / 7)`), input-to-output leverage (`week_in / week_out`), peak context %, and deterministic insights in pure view-model functions (`usageModel.ts` and `HQUsagePresentation.swift`) covered by unit tests.
