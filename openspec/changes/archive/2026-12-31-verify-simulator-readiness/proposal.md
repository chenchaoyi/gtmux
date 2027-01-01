## Why
CoreSimulator can report a failed migration with exit code zero. Distinguish discovery, functional launch and real test results before spending a build.

## What Changes
Probe readiness in the current account, expose an optional functional check and verify ambiguous boot results.

## Surfaces
- terminal: preflight for developers and automation
- menubar: no runtime changes
- phone: iOS simulator harness only
- iPad: same harness
- Web: no changes
