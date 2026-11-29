## ADDED Requirements

### Requirement: De-escalation guard tracks storage-path changes cleanly

`servermode.GuardStatus()` SHALL verify that readable `sleepguard.sh` paths match `StatePath()` and `RevokePath()`, and `Revoke()` SHALL also write any legacy owned stand-down marker inside `state.Dir()`. Forward purpose migration SHALL stand down an active or legacy-path guard before moving `server-mode` and offer re-enabling `awake` afterward.

#### Scenario: Purpose migration runs while `clamshell` server mode is active

- **WHEN** `gtmux doctor --fix` migrates `server-mode` to `services/remote-access/server-mode` while gtmux-owned `clamshell` mode is active
- **THEN** the legacy `sleepguard` is cleanly revoked before `server-mode` moves so it never triggers a false `boot-reconcile` lapse, and the user is offered to re-enable `awake` on the migrated path afterward
