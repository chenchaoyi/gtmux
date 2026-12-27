## Context
The release definition may differ from the product. Read reviewed plans and the source catalogue at the product SHA. Compare against the previous stable first-parent tag. Separate file inventory, design IDs and runner results. Match only unambiguous identities, retain gaps and distinguish PBT.
## Decisions
Reuse the existing atomic Go profile with an attempt-specific archive name. Verify its digest and aggregate distinct blocks weighted by statement count. Missing evidence stays unavailable. No raw logs, source lines or machine paths are published.
## Risks
Dynamic selectors and suites with no exports cannot establish a pass. Keep the existing required gates. This change adds review context only.
