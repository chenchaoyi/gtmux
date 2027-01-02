## Context
The native launch plate already has the geometry used by the shared loading mark. Preserve the handoff and readiness contract.

## Decisions
Use the same 112pt plate and initial focus. Cycle the three panes in place using the existing native animation and foreground and Reduce Motion lifecycle. Restore settings is the only startup phase the view can reliably describe. The short attributed quote is already used for the empty radar. Reuse the bilingual copy, with no link or delayed exit on startup. Omit the epigraph on short windows or at accessibility text sizes. Keep the status in flow for safe scrolling.

## Risks
Check first-frame position and color transitions, especially when the asset is decoded asynchronously. Use component tests for layout and accessibility. Check actual cold boot manually, without a new timing-sensitive device test.
