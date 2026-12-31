## Context
R2 expiration dates cannot count complete releases. A quiet period could otherwise expire stable.

## Goals / Non-Goals
Bound binary growth. Preserve metadata, publication, signed verification and all GitHub archives. Exclude mobile artifacts.

## Decisions
Run a separate scheduled Worker with no fetch handler or GitHub secrets. The operator controls its binding, activation and schedule. Public CI runs synthetic tests. A publisher can only advance stable after both readbacks. Reconcile against that signed pointer after publication, including manual recovery. Each invocation independently checks twenty newer complete releases before retiring at most five known files from one older release. Recheck the pointer before deleting. Concurrent invocations can only target already eligible keys. Partial deletion can retry. No lease or external state is required.

## Risks / Trade-offs
GitHub API outages, missing digests, invalid signatures and excessive inventory pages defer deletion. Missing historical direct downloads require GitHub access. Inspect scheduled logs for a backlog. No changes to public request handling.

## Migration Plan
Check the inventory and hashes first. Deploy with writes disabled, then explicitly enable. Disable the schedule to pause. Verified GitHub archives can restore older files.
