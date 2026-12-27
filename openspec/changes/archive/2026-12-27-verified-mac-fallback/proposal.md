## Why
Unassigned macOS runners strand published CLIs and prevent signed mirror updates even after a notarized local release.
## What Changes
Add a supervised release command, independent Mac package verification before local mirror promotion and delivery receipts.
## Surfaces
- Terminal: maintainers can watch and complete a release from a trusted Mac.
- Menubar: verified distribution, no runtime UI change.
- Phone: separate installation evidence, no package changes.
- iPad: same private delivery boundary.
- Web: downloadable reports show provenance and outcomes.
