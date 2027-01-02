## Context

Android shards share a GitHub QA APK and store coverage for each device and attempt. Existing fallback evidence lacks the assignment issued before execution. The local emulator may use ARM64 while hosted CI uses x86_64.

## Goals / Non-Goals

Exercise the same cases and compare the same package for a trusted push. No local status writer, self-hosted runner, PR checkout or automatic substitution.

## Decisions

- Select a specific main push and attempt via read-only GitHub metadata. Match a clean source checkout and verify the archive digest, build receipt and APK. Allow a previous build attempt within this run.
- Create a private, fresh assignment with a random challenge before invoking the existing journey once. Observe the emulator identity and record ABI explicitly. Reject incomplete results. Keep logs, screenshots and device identifiers local.
- Use OpenSSH signatures with a dedicated namespace and separately pinned public key. The verifier re-fetches hosted evidence, checks every case and consumes the challenge once. Pending hosted evidence may be checked later. A match describes functional agreement only.
- Reuse the device harness, shard selection and result validators. Use isolated tests for invalid signatures and provenance instead of repeating UI scenarios.

## Risks / Trade-offs

A local signing key attests to its operator, not to isolation from that operator. Local state can be deleted, so deduplication is confined to a trusted comparison directory. Never count these records as required checks. A future change to admission requires separate trusted state, a protected verifier, an explicit ABI policy and failure classification.

## Migration Plan

Opt in per run. Stop invoking the tool to roll back. No old run receives a retroactive signature.
