## Why

A local Android check can finish during a hosted delay. Without a pre-run assignment, independent artifact checks and signer identity, a reviewer cannot tell which build and shard actually ran.

## What Changes

Add an opt-in signed local comparison against GitHub Android coverage for trusted main pushes. Keep the required hosted jobs as the only source of pass/fail. Non-goals include accepting PR code on a developer machine, registering runners and automatically promoting a different ABI.

## Capabilities

### Modified Capabilities
- `ci-checks`: record and independently compare a local execution.

## Surfaces

- terminal: maintainers run the comparison from a trusted checkout.
- menubar: no application behavior changes.
- phone: Android phone shards can be checked with the existing QA build.
- iPad: unaffected, Android tablet coverage remains separate.
- Web: no new public uploads or application UI.

## Impact

Maintainer scripts, CI policy tests and operator documentation. No new GitHub permissions.
