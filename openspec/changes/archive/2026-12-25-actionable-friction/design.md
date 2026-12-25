## Context
The report retains per-tool counters and one indexed sample per session. Aggregate samples previously depended on map iteration order.

## Decisions
Use only filtered index summaries. Return the leading three failing tools per reported session and redact samples before serving. Keep new detail out of coaching packs. Keep expansion local to the displayed report and allow access to all returned rows. Derive a next step and a measurable check from observed signals. Place a draft in HQ only after an explicit tap. Exclude raw samples and paths from drafts.

## Risks
Older servers lack breakdowns. Fall back to session-level evidence without inventing tool attribution. Samples are excerpts and can be incomplete.
