## Context
A current, bounded display snapshot already provides model, period and utilization.
## Goals / Non-Goals
Expose scope, age and omissions without inventing availability or merging windows. Keep existing provider choice and usage shortcut.
## Decisions
Rank current readings before stale ones, prefer different providers in automatic compact mode, and break ties deterministically. Display multiple windows per provider in focused or grouped views. Count omitted exhausted windows separately. A second distinct explicit choice requests a comparison. Keep balances and recorded output in their own units.
## Risks / Trade-offs
WidgetKit has a fixed frame. Preserve a visible overflow summary and link to full Usage instead of shrinking arbitrary data. Existing stale timers and app-group boundaries stay intact.
