## Why
Session and report failures give different cues and leave the next step unclear. A failed read must remain distinct from verified empty data.

## What Changes
Use compact, bounded recovery states with specific guidance, accessible actions and optional diagnostics. Keep existing request ownership.

## Capabilities
### New Capabilities
- recovery-states

## Surfaces
- The terminal adds next steps to missing server and empty agent messages. Attach, JSON and exit codes stay unchanged.
- macOS menubar desktop conversation recovery uses native controls.
- Android and iOS phone, iPad and split views share recovery states.
- Web readers share accessible recovery in full and tiled layouts.
