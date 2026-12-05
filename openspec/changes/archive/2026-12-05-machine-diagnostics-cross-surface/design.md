# Design: Cross-Surface Read-Only Machine Diagnostics

## 1. Go Core Extensions (`internal/resource`, `internal/radar`)

- **Subprocess attribution (`internal/resource/attribute.go`)**: Inside the existing `walk(root, children, byPID, ...)` loop, count every visited process (`procCount++`) and track the single process with highest `rssKB` (tie-breaking on higher `cpu` then lower `pid`), recording `Procs: procCount`, `TopCmd: baseComm(top.comm)`, and `TopRSSMB: top.rssKB / 1024`. Works identically on macOS and Linux with zero extra `ps` invocations.
- **Bounded in-memory trend history (`internal/radar/resource.go`)**: Guard a ring buffer (`maxResourceHistory = 24`) with a `sync.Mutex`. `recordResourceSample(now, m)` appends a `resource.Sample{At, MemFreePct, DiskUsePct, LoadRatio}` when the buffer is empty or at least 10 seconds have elapsed since the previous sample (or when any reading changed), capping length at 24 (~1.5 KB RAM, zero disk writes). `CurrentResource()` records the sample and returns a copied slice in `rep.History`.
- **Guest privacy**: `/api/usage` is already gated by `fullOnly`; no guest share token can read host processes, orphans, or history.

## 2. macOS (`macapp/`)

- Extend `ResourceReport.AgentUse` (`procs`, `topCmd`, `topRSSMB`) and `ResourceReport` (`history: [Sample]?`).
- Add `HQMachineMetricCard.trend: [Double]` (memory used %, disk used %, load %) and `HQMachinePaneRow.procSummary: String?` in `HQMachinePresentation.swift`.
- Render a lightweight SwiftUI `Path` sparkline inside KPI cards when `trend.count >= 2` and a compact secondary caption below multi-process rows.

## 3. Mobile Phone & iPad (`mobileapp/`)

- Add pure functions in `mobileapp/src/screens/usageModel.ts`: `machineConditions`, `machineProcesses`, `machineOrphans`, `formatResourceMem`.
- In `UsageSheet.tsx`, render the Machine section using these pure helpers: multi-condition status line, RSS/CPU sort chips, fleet total, compact Top-3 (expandable) vs regular full list, tap-to-open-pane (`onOpenPane`), subprocess drilldown, and copyable localized Orphans.

## 4. Web (`internal/server/web/`)

- Create `hq-machine.js` (UMD/global `window.GtmuxHQMachine`, tested in Node via `hq-machine.test.cjs`) holding pure model builders and DOM rendering for KPI cards + inline SVG sparklines, multi-condition summary, sortable Session Processes table, idle shell disclosure, and localized copyable Orphans.
- Add the `machine` (`机器`) tab to the owner-only HQ hub in `app.js`, fetching `GET /api/usage` and passing `lastAgents` + click-to-select-pane callback.
