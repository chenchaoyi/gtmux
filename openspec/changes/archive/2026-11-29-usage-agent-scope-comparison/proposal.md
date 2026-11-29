# Proposal: Redesign Usage & Limits with Agent Scope Selection and Comparative Analysis

## Why

Today's Usage page (`UsageSheet` on phone/iPad and `HQUsageView` in the macOS HQ workspace) mixes every detected agent into a single unfiltered flow, leaves agents with different limit models (multi-window quotas vs wallet balances vs session context capacity) unevenly represented, and offers only a bare 3-column text table (`By agent | Today | Last 7 days`) with no visual share comparison, input/output leverage, window reset pace, or comparative takeaways. Users cannot choose which agents' usage and limits to display or compare.

## What Changes

1. **Core Multi-Agent Telemetry & CLI Filtering (`internal/usage/`, `internal/radar/`, `internal/app/`)**:
   - Include per-agent daily output (`by_agent`) on `Activity.Series` (`DayOut`) so year-at-a-glance heatmaps, weekly bars, cumulative curves, peaks, and streaks recalculate accurately when filtered to a subset of agents.
   - Extract Kimi Code per-step token deltas and context-window capacity from `wire.jsonl` (`step.end` + `llm.request`), marking `kimi` `tokens: true` in `UsageSource`.
   - Support `gtmux usage --agent <keys>` (repeatable or comma-separated) to filter CLI reports (`--json`, `--activity`, and human output) to selected agents.
2. **User-Selectable Agent Scope & Persistence (`mobileapp/`, `macapp/`)**:
   - Add an interactive Agent Scope bar (`All` + per-agent chips + `Agents` visibility picker) persisted locally (`AsyncStorage` on phone/iPad, `UserDefaults` on macOS) so users choose which agents appear and dynamically scope limits, activity charts, comparative metrics, and session lists.
3. **Tailored Multi-Agent Limit Cards (`UsageAccounts` / `HQUsageAccounts`)**:
   - Present heterogeneous agent limit models cleanly in structured cards: multi-window subscription quotas with plan badges, remaining headroom, and window-elapsed reset pace (`Claude Code`, `Codex`); exact multi-wallet currency cards (`DeepSeek`); and session context-capacity & live burn cards for token-tracked agents without local provider quota endpoints (`Antigravity`, `Kimi Code`), while keeping stale historical quota readings clearly separated in `History & sources`.
4. **Comparative Analysis Studio (`UsageComparison` / `HQUsageComparison`)**:
   - Replace the plain breakdown list with an aesthetic comparative studio featuring a stacked fleet share bar, lens switcher (`7d Output`, `Today`, `Input Read`, `Capacity & Context`), ranked per-agent rows with share %, daily average momentum, I/O ratio, and deterministic comparative insights.

## Surfaces

- **Terminal**: `gtmux usage --agent <keys>` filters plan windows, balances, sessions, and daily/activity totals to selected agents; Kimi Code sessions and `Activity.Series` per-agent splits enrich `gtmux usage --json`.
- **Menu-Bar App**: `HQUsageView` and `HQUsageAccounts` gain persistent agent scope selection, structured per-agent limit cards with headroom and reset pace, and the comparative analysis block with stacked share bar and insights.
- **Phone**: `UsageSheet` and `UsageAccounts` gain touch-friendly agent filter chips + persisted visibility manager, tailored multi-archetype limit cards, dynamic scoped heatmaps/charts, and interactive comparative analysis.
- **iPad**: Regular-width `UsageSheet` shares the persistent agent selector, multi-archetype limit cards, 44-week scoped activity charts, and comparative analysis studio without horizontal clipping.
- **Web**: Preserves existing session-focused browser mirror scope (`GET /api/usage` remains backward-compatible with additive `DayOut.by_agent` fields).

## Impact

- Additive, backward-compatible JSON field `by_agent` on `usage.DayOut`; existing clients and E2E selectors (`usage-account-details`, `usage-window-*`, `usage-bar-*`, `usage-balance`, `usage-token-breakdown`, `usage-tokens-*`, `usage-heatmap`, `usage-rest`) remain intact.
- Respects `docs/design/usage-presentation-research.md`: never synthesizes prices, never converts local tokens into provider quota percentages, never sums distinct currencies, and reserves semantic status colors (`#EF4444`, `#F59E0B`, `#22C55E`, `#06B6D4`) strictly for core-reported status/tiers.
