## Why
Cleaning a log currently erases the session from historical reports. Compressed rollouts and DSH frames are missed, and unnamed failures inflate shell retry counts.

## What Changes
- Retain compact summaries, reconcile duplicate identities, and index compressed native records locally.
- Count only attributed outcomes and human prompts. Tie review advice to measurements.
- Mark missing originals in session details and document the limits of historical data.

## Capabilities
### Modified Capabilities
- session-insights: archive coverage, metric attribution and review evidence.

## Surfaces
- Terminal: show missing originals in session rows and print measured comparisons.
- Menubar: macOS session rows identify missing originals.
- Phone: shared session details carry the same label.
- iPad: reuse the phone details in the adaptive sheet.
- Web: show the same status in friction rows.

## Impact
Go ledger and report readers, optional API field, client labels and bilingual documentation. No change to transcript ownership, deletion or network access.
