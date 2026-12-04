## ADDED Requirements

### Requirement: HQ cruise gear and safe process-level gear-shift rotation

`gtmux hq` SHALL accept `--preset`, `--model`, and `--effort` for its remembered cruise gear. `gtmux hq --rotate` SHALL accept `--preset`, `--model`, `--effort`, `--temporary`, `--reset-default`, and `--reason`. Context-only rotations SHALL keep `/new` or `/clear`; gear-changing rotations SHALL queue a durable `BoxEmpty`-guarded exit-and-relaunch handoff in `serve` preserving `TargetStamp`, and `--temporary` overrides SHALL auto-revert on the next routine rotation.

#### Scenario: Temporary gear shift elevates effort and auto-reverts on next routine rotation

- **WHEN** HQ runs `gtmux hq --rotate --effort high --temporary` while idle
- **THEN** `serve` waits for an empty composer, exits the old agent cleanly, relaunches HQ in the same pane with `effort: high`, records `temporary: true`, and a subsequent plain `gtmux hq --rotate` automatically relaunches back to the default cruise gear

#### Scenario: Gear-shift rotation refuses to type over a user draft

- **WHEN** a relaunch gear-shift rotation is queued and the HQ composer holds a user draft
- **THEN** `serve` holds the request without sending `/exit` or relaunching until the composer is confirmed empty
