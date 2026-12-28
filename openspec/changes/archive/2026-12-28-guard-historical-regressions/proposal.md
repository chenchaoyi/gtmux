## Why
Recurring failures can survive a successful build. Maintainers need a reproducible history audit and actionable checks when a change brings back a known failure.

## What Changes
Add lightweight source checks, a replay benchmark and an independently visible report of historical misses. Use reviewed design cases and synthetic negative controls.

## Surfaces
- terminal and menubar keep their runtime behavior.
- phone and iPad retain the same UI. CI checks the mobile harness.
- Web keeps the same runtime and uses the same review policy.
