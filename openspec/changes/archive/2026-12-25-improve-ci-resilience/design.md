## Context
A completed CI run can include successful jobs, unallocated Apple jobs and a failed aggregate. Branch updates and manual retries race the recovery decision.

## Decisions
Process completed CI metadata on Linux using only the default branch script. Require an exact unallocated job annotation, current repository and live ref, unchanged run attempt and no independent failures. Retry failed jobs together with their dependents at most twice. Preserve operator control over deployments and signing. Prefer ARM for unsigned builds and reserve Intel for late retries after qualifying it with the same product assertions. Use narrow path allowlists and retain full scope for uncertainty. Separate compiler caches by target set, use Gradle task inputs, and key browser downloads to the lockfile.

## Risks and rollback
Provider capacity is not guaranteed. Skip ambiguous failures and stale runs. Cache misses must rebuild locally. Disable the recovery listener to return to manual retries without touching required checks.
