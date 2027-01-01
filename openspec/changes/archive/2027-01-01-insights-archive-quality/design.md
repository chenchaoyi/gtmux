## Context
The v3 cache is keyed by path. A budgeted pass may see old and new copies at different times. Agy often records ordered results without IDs. DSH uses committed frames.

## Goals / Non-Goals
Preserve useful history without copying logs or inferring missing text. Do not parse arbitrary project files or private SQLite stores.

## Decisions
- Keep file watermarks for caching, select one valid summary per agent and native session before filtering, prefer live and recent records, and reindex available v3 entries in bounded passes. A missing glob match alone cannot establish deletion. A failed decode cannot replace a good snapshot.
- Stream zstd with bounded memory, use compressed file metadata for invalidation and reuse DSH's frame reader. Keep partial JSONL offsets for appends.
- Consume known call IDs once. For anonymous ordered results keep a bounded per-batch queue across appends. Trust explicit outcomes over text. Count a loop once per uninterrupted run of three failures of that tool.
- Use human prompt boundaries for corrections. Prefer repository metadata for worktree attribution. Report observed comparisons, counts and testable next steps without inferring causation from message length or timing.

## Risks / Trade-offs
Deleted v3 data cannot be recomputed. Old summaries can carry old heuristics. Session windows select whole sessions by last activity. Background indexing can take several passes. New fields are optional and older clients can ignore them.
