## Decision

Read pane, window, session and attachment state together. Check both selection commands, then verify the selected pane still belongs to the same session before focusing. Keep the existing fallback for detached sessions and explicit session targets. No cached mapping can go stale between clicks.

Read each Ghostty title once on the common path. Use strict code point identity for the entire session name and optional exact separator. Select via a tab reference. If there is no literal match, send the observed titles to the Go matcher for its existing alert-prefix policy and recheck the exact title before activation. Never retry an uncertain activation on error.

## Risks and verification

Guard against prefix collisions, case changes, marks, quotes and concurrent changes. Compare read-only traversal timings, test selection against an isolated server and leave foreground activation as a manual check.
