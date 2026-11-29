## ADDED Requirements

### Requirement: Agent-scoped CLI usage and per-agent activity series

`gtmux usage` SHALL accept `--agent <keys>` (repeatable or comma-separated) to filter plan windows, balances, sessions, and history totals to the requested agents, and `History.Activity.Series` SHALL carry per-agent daily output (`by_agent`) alongside Kimi Code transcript token extraction.

#### Scenario: CLI filters usage report to selected agents

- **WHEN** `gtmux usage --agent codex,agy` or `gtmux usage --agent codex --json` runs
- **THEN** only matching agents' windows, balances, sessions, daily totals, and activity metrics are emitted

#### Scenario: Kimi Code wire journal contributes token and context usage

- **WHEN** a Kimi Code `wire.jsonl` records `llm.request` (`maxTokens`) and `step.end` token usage
- **THEN** `usage` attributes input/output deltas and context fraction to `kimi` and marks `kimi` `tokens: true` in `sources`
