## Why
Legacy test registrations without a unique run result currently combine missing execution, duplicate aliases, obsolete symbols, fixtures and manual checks. Reviewers need to follow every entry to a result or a specific limitation.

## What Changes
Reconcile historical registrations against source and run identities. Run missing portable and native checks. Expose a searchable disposition and evidence in release reports.

## Capabilities
### Modified Capabilities
- ci-checks: trace historical test registrations without assuming execution.

## Impact
CI evidence collection and release review only.

## Surfaces
The terminal and menubar checks retain their native runners. The phone and iPad keep required simulator journeys. Web and responsive HTML reports show registration details. No change to shipped UI or signing.
