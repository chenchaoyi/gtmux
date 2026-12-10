# Session Insights (Phase 1 — Deterministic Incremental Analytics & Usage Cache Hygiene)

## Why
Users running multiple coding agents through gtmux accumulate gigabytes of native transcripts across Codex, Antigravity (`agy`), Claude Code, Kimi Code, OpenCode, and DeepSeek Harness (`dsh`), yet currently have no unified way to inspect prompt volume, time-of-day activity patterns, prompt style vs. rework/correction rates, Skills & slash command utilization (including dormant installed skills), or tool failure rates & friction loops. Meanwhile, `usage/` accumulates thousands of small per-session counter files forever because disk hygiene deliberately skips it.

## What Changes
- Add a cgo-free Go package `internal/insights` that incrementally scans native agent logs using per-file `(size, mtime, byte_offset)` watermarks into a single compact ledger (`state.StorePath("insights")`), reusing `internal/transcript` / `internal/mine` noise subtraction (stripping `gtmux send`, HQ wake lines, tool outputs, and harness wrappers) and `internal/panecommands` skill discovery without duplicating raw transcripts.
- Compute deterministic, zero-token analytics: KPI summary (real prompts, sessions, avg turns, tokens & cache hit rate, correction/rework rate, high-friction sessions), 24h × 7d activity heatmap, agent & project splits, prompt-style vs. rework buckets, Skills & slash-command rankings plus dormant installed skills, tool call/failure/consecutive-loop stats, and drillable high-friction sessions.
- Expose `gtmux insights` CLI (`--days`, `--agent`, `--project`, `--sessions`, `--refresh`, `--json`) and owner-only HTTP endpoints `GET /api/insights` and `GET /api/insights/sessions` (forbidden for guest share links), plus throttled incremental refresh on `gtmux serve` slow-tick.
- Add safe pruning of stale orphan `usage/*.json` session counter files (>60 days untouched and backing transcript missing) in `diskHygieneSweep`.
- Surface Session Insights across Web (`hq-insights.js` tab inside HQ Hub), macOS (`HQResourcePage.insights` + `HQInsightsView.swift` inside `gtmux HQ`), and Mobile/iPad (`InsightsSheet` + `HQResourceCards` summary card).

## Surfaces
- **Terminal / CLI**: `gtmux insights [--days N] [--agent ...] [--project ...] [--sessions] [--refresh] [--json]` renders a compact localized (EN/ZH) terminal report with KPIs, ASCII activity strip, prompt-style vs. rework breakdown, Skills/Tools tables, and machine-readable JSON.
- **macOS menu-bar app**: Adds `Insights` (`会话洞察`) to `HQWorkspaceSidebar` (`HQResourcePage.insights`) and renders a native two-column `HQInsightsView` inside `gtmux HQ` with timeframe/agent/project filters, KPI strip, 24×7 heatmap, prompt-style bars, Skills & dormant list, Tools friction table, and high-friction session drill-down.
- **Web**: Adds an `Insights` tab to HQ Hub (`openHQMatters`) powered by `hq-insights.js` and `GET /api/insights` + `GET /api/insights/sessions`, obeying `docs/design/UI-CRAFT.md`.
- **iPad**: Adds an Insights summary card in `HQResourceCards` and a two-column adaptive `InsightsSheet` modal in HQ Workspace.
- **Phone (iOS / Android)**: Adds an Insights summary card in `HQResourceCards` and a concise vertical summary sheet (4 KPIs, top prompt finding, top Skills & Tools friction, high-friction session list) without dense 24×7 matrices.
