## Why
The official download bucket grows by five large archives with each release. GitHub Releases already holds the long-term copies.

## What Changes
- Keep the newest 20 complete mirrors through stable. Retain all metadata and installers.
- Retire older binaries after checking their signed GitHub counterparts in a scheduled, operator-deployed Worker.

## Capabilities
### New Capabilities
- `release-mirror-retention` governs the public binary cache.
### Modified Capabilities
None.

## Surfaces
Terminal and menubar installers keep their verified GitHub fallback. Web links to older binary mirrors can expire. Phone and iPad packages are outside the bucket.

## Impact
One scheduled Worker with a private bucket binding. GitHub Actions requires no additional permissions.
