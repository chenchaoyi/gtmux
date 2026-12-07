## ADDED Requirements

### Requirement: Owner-authenticated remote knowledge capture
The server SHALL expose `POST /api/hq/knowledge/capture` restricted to owners (`403` for guests) that validates the target topic and lesson text and appends a pending candidate via the flock-serialized spool.

#### Scenario: Owner captures a note while guests are refused
- **WHEN** a guest posts to `/api/hq/knowledge/capture` and then an owner posts `{topic: "pitfalls", lesson: "Use /bin/rm in scripts"}`
- **THEN** the guest receives `403`, the owner receives `200` with the created candidate key, and the candidate appears in `GET /api/hq/knowledge`.

### Requirement: Extended remote knowledge governance actions
`POST /api/hq/knowledge/act` SHALL remain owner-only and support `promote` (with `audience`, optional `repo`, `why`, and optional 1-step `carry_now`), `dismiss` (settling a pending candidate with reason), `confirm` (confirming a hypothesis entry), and `sync` (synchronizing local machine rule carriers), while preserving sensitive-entry boundaries.

#### Scenario: One-step promote with carry_now writes the rule immediately
- **WHEN** an owner posts `op: "promote"` with `audience: "hq"`, `why`, and `carry_now: true` for a live unpromoted entry
- **THEN** the entry is promoted and carried into `LOCAL.md` in one request, returning `200` with the applied reference, while attempting `audience: "machine"` on a sensitive entry is refused with `400`.

### Requirement: Cross-surface governance controls on Web, macOS, and Mobile
Web, macOS, and Mobile knowledge views SHALL expose calm, user-facing controls for quick capture (`+ Capture`), 1-step rule promotion (`Promote to rule`), candidate dismissal (`Dismiss`), hypothesis confirmation (`Confirm`), and local agent carrier sync (`Sync local agents`).

#### Scenario: User captures, dismisses, promotes, confirms, and syncs across surfaces
- **WHEN** a user uses the capture form, candidate dismiss action, promote-to-rule control, hypothesis confirm control, or sync button in Web, macOS, or Mobile
- **THEN** the corresponding backend verb or CLI command executes with validated parameters and the UI refreshes cleanly without leaving stale state.
