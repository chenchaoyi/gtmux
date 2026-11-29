# Tasks: usage-agent-scope-comparison

- [ ] 1. Add Kimi Code usage parsing (`internal/usage/parse.go`, `internal/radar/usagesources.go`), per-agent `DayOut.ByAgent` (`internal/usage/daily.go`), and `radar.FilterUsageReport` + `gtmux usage --agent` (`internal/radar/usage_filter.go`, `internal/app/usagecmd.go`, `internal/app/helpdata.go`).
- [ ] 2. Redesign Mobile/iPad `usageModel.ts`, `UsageAccounts.tsx`, and `UsageSheet.tsx` with persistent agent visibility + quick filter chips, tailored multi-archetype limit cards (headroom + reset pace + context capacity), scoped activity charts, and comparative analysis studio.
- [ ] 3. Redesign macOS `HQUsagePresentation.swift`, `HQUsageAccounts.swift`, and `HQUsageView.swift` with matching persistent agent scope controls, structured limit cards, and comparative analysis block.
- [ ] 4. Update paired EN + ZH documentation (`docs/cli*.md`, `docs/design/DESIGN*.md`, `docs/design/MOBILE*.md`, `docs/design/usage-presentation-research*.md`) and `1.0.210` release notes, pass all Go, Swift, and Mobile gates, and archive the OpenSpec change.
