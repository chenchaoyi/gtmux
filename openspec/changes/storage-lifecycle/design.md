## Context
The workspace serializes an atomic database. Relay and workspace archives use separate locks. Compaction may restart after writing a shard but before publishing the hot database.

## Goals / Non-Goals
Bound scratch lifetime, reduce retained bytes and preserve every user record. No implicit migration of existing homes, no changes to pairing, no removal of permanent profiles, pinned files, project work or personal notes.

## Decisions
- Enumerate named local stores. Report logical sizes and counts without bodies. Do not follow symlinks.
- Publish closed month gzip streams only after validation, byte comparison and sync. Retain a normal JSONL path for late arrivals. Readers combine sealed history and late records. Explicit expansion supports downgrade.
- Use exact row comparisons on retries. Detect duplicate audit lines without deleting history solely on ID. Keep the manifest keyed by logical shard.
- Opt-in packing groups completed matters with their messages inside the atomic snapshot, using a fenced disk schema. Restore expands before normal validation. Keep hot views, idempotency and backup self-containment. Reject oversized expansion.
- Lock the profile scratch namespace during writes and keep a grace period. A dry run never opens a cleanup transaction.
## Risks / Trade-offs
Older clients cannot interpret compressed files. Keep conversion explicit and support reversal before downgrade. A corrupt month stops maintenance. Packed snapshots still need memory to hydrate the full view. Operator material stays outside runtime cleanup.
