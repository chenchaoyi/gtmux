## ADDED Requirements

### Requirement: CLI `limits` supports `--agent` scoping and wallet-only display

`gtmux limits` SHALL accept `--agent <keys>` (and `--agents`, space- or `=`-separated, comma-delimited) using the shared usage agent normalizer so users can inspect quota windows and wallet balances for specific agents just like `gtmux usage --agent`, and SHALL render account wallet balances when `Balances` is non-empty even if subscription `Windows` and `Unknown` are empty.

#### Scenario: Filtering `gtmux limits` to a single agent or wallet-only provider

- **WHEN** a user runs `gtmux limits --agent agy` or `gtmux limits --agent deepseek`
- **THEN** only matching quota windows, unknown-plan notices, or wallet balances are displayed, and an unknown agent key exits `2` with a localized error on stderr
