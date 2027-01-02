## Why

A menu click waits for repeated tmux lookups and two Ghostty tab traversals. The first list often contains an unambiguous literal title.

## What Changes

Resolve the pane with a single snapshot. Check selection success. Let Ghostty focus a literal title during the first traversal and retain the existing decorated-title fallback.

## Surfaces

- terminal: preserve exact pane, terminal and detached session routing.
- menubar: the same focus command returns sooner on a literal match.
- phone: no changes to remote input.
- iPad: no changes to remote input.
- Web: shared terminal driver, no client changes.
