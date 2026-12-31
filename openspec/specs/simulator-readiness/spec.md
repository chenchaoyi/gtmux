# simulator-readiness Specification

## Purpose

Verify that simulator runtimes are visible and applications can start before relying on journey results.

## Requirements

### Requirement: Functional simulator readiness
The iOS harness SHALL reject unavailable runtimes before a standalone build and verify a system application launch when boot reports a migration failure despite a successful exit.
#### Scenario: A booted simulator cannot launch applications
- **WHEN** migration failed and launching Settings fails
- **THEN** stop before app installation and produce no test pass
#### Scenario: Probe without building
- **WHEN** the operator requests a functional probe
- **THEN** use only disposable devices for the selected profile, remove them even on failure and emit no acceptance result
