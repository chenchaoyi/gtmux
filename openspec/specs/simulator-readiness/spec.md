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
#### Scenario: A disposable device cannot shut down
- **WHEN** a probe or journey encounters a shutdown failure
- **THEN** bound each cleanup command, attempt deletion only for the newly allocated UUID, and report a failed deletion without masking an earlier test failure
#### Scenario: Local XCTest needs a Simulator window
- **WHEN** a local iOS journey starts Appium
- **THEN** allow a Simulator window unless the operator explicitly requests headless mode, keep GitHub Actions headless, and propagate session and journey failures
