# Proposal: Cross-Surface Read-Only Machine Diagnostics (P2 Step 1)

## Why

Following the macOS HQ Machine UX upgrade (PR #2061), three high-value diagnostic gaps remain across the fleet:
1. **No subprocess drilldown**: When a pane consumes 1.3 GB RSS or 33% CPU, users cannot see how many child processes are inside that pane's tree or which subprocess (`node`, `go`, `pytest`, etc.) is responsible.
2. **No short-term trend visibility**: Point-in-time percentages cannot tell whether memory, disk, or load is climbing or steady over the last ~5 minutes.
3. **Cross-surface asymmetry**: `GET /api/usage` already serves the full `resource` snapshot (`machine` + `agents` + `orphans`, owner-only) for both macOS and Linux hosts, yet Phone, iPad, and Web only showed a minimal summary (or nothing in Web HQ), leaving remote users unable to identify heavy panes or copy orphan cleanup commands.

## What Changes

1. **Go Core (`internal/resource`, `internal/radar`, `api/contract.md`) — macOS & Linux**:
   - Extend `AgentUse` with additive optional fields: `procs` (process count in pane subtree), `top_cmd` (heaviest process basename), and `top_rss_mb` (its RSS in MB).
   - Add a bounded in-memory ring buffer (`history`, up to 24 samples of `{at, mem_free_pct, disk_use_pct, load_ratio}`, zero disk I/O) attached to `resource.Report`.
2. **macOS HQ Window (`macapp/`)**:
   - Decode `procs`/`top_cmd`/`top_rss_mb` and `history`, render subtle inline 5-minute trend sparklines in the Memory/Disk/Load KPI cards, and display subprocess drilldown captions under heavy multi-process session rows.
3. **Phone & iPad (`mobileapp/`)**:
   - Extend `UsageReport['resource']` TypeScript types with `agents` and `history`.
   - Upgrade the Machine section in `UsageSheet` with multi-condition warning summary, sortable Session Processes (`RSS` / `CPU`, Top 3 expandable on compact Phone, full list on regular iPad, subprocess drilldown, tap to open session Chat), and localized Orphan Processes with one-click Copy command (read-only).
4. **Web (`internal/server/web/`)**:
   - Add an owner-only **Machine (`机器`)** tab inside the Web HQ hub (`hq-machine.js` + `app.js` + `style.css` + `index.html`) reading `GET /api/usage` (`resource`), displaying 4 `warn_key`-driven KPI cards with inline SVG sparklines, multi-condition banner, sortable Session Processes with subprocess drilldown & click-to-open-pane, collapsible idle shell rows, and localized Orphan Processes with Copy command.

## Surfaces

- **Terminal / CLI**: `gtmux resource --json` and `gtmux usage --json` emit additive optional `procs`, `top_cmd`, `top_rss_mb`, and `history` fields on both macOS and Linux (cgo-free).
- **macOS menu bar / HQ window**: `HQMachineView` adds 5-minute card sparklines and per-session subprocess drilldown.
- **Phone (iOS & Android)**: `UsageSheet` Machine section adds multi-condition warnings, sortable Top-3 expandable Session Processes with tap-to-open-pane & subprocess drilldown, and localized copyable Orphan commands.
- **iPad**: `UsageSheet` regular layout renders the full sortable Session Processes list, subprocess drilldown, and localized copyable Orphans.
- **Web**: Owner-only Web HQ hub gains a dedicated `Machine` (`机器`) tab with KPI sparklines, sortable Session Processes (click to select pane), collapsible idle shells, and copyable Orphan commands (guests remain blocked by existing `/api/usage` `fullOnly` auth).
