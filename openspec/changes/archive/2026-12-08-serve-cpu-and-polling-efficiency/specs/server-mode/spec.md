# Server Mode Delta Specification

## ADDED Requirements

### Requirement: Server mode caches static platform capabilities and avoids duplicate readback probes
`servermode.Supported()` SHALL cache static OS version and power-tool capability checks per process, and `servermode.Current()` SHALL reuse its live sleep-disabled readback result instead of invoking a duplicate readback command when computing `Platform`.

#### Scenario: Repeated servermode.Current calls reuse static capability probes and single readback
- **WHEN** `servermode.Current()` is invoked repeatedly during a process lifetime
- **THEN** static OS version and `pmset` capability probes execute at most once
- **AND** each `Current()` call performs at most one live sleep-disabled readback probe
