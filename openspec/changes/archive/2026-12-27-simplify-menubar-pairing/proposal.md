## Why
Adding the first server requires finding a settings tab, recognizing that a browser URL also works on Mac, and sorting through optional credentials. A successful add closes the sheet without a way to see sessions.

## What Changes
Offer a direct menu action, a single secure link field, optional manual entry, a destination check and a choice to view sessions. Clarify which machine issues the link. Cover failures and layout with synthetic tests.

## Capabilities
### Modified Capabilities
- menu-bar-app: Simplify remote enrollment and access to paired sessions.

## Surfaces
- terminal: Existing gtmux pair command.
- menubar: Two clearly directed actions and one shared add sheet.
- phone: Unchanged QR pairing.
- iPad: Unchanged.
- Web: Unchanged browser link and guest flow.

## Impact
Only macOS UI and its tests and guides. Local serve remains responsible for enrollment and storage.
