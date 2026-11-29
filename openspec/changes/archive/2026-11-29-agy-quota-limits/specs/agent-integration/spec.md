## ADDED Requirements

### Requirement: Antigravity usage source declares subscription quota capability

When Antigravity (`agy`) is installed or observed in usage history or limits reports, `usageSources` SHALL advertise `tokens: true` and `account: "quota"` for `agy` so usage surfaces classify Antigravity as a quota-capable agent alongside Claude and Codex.

#### Scenario: Installed Antigravity advertises token and quota support

- **WHEN** the `agy` executable is discoverable on `PATH`
- **THEN** `usageSources` includes `agy` (`Antigravity`) with `installed: true`, `tokens: true`, and `account: "quota"`
