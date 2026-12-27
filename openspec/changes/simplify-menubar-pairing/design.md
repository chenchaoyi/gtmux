## Context
The switcher is hidden on a fresh Mac. The existing server accepts #c= owner links and treats #code= as guest access. It supplies a name after enrollment.

## Goals / Non-Goals
Reduce choices before pasting and make the destination clear. No clipboard polling, discovery, access changes or automatic connections.

## Decisions
Reuse the Preferences sheet from the menu. Check the target locally, normalize supported custom links for the existing server, reject mixed or ambiguous credentials, and avoid logging raw errors. Keep manual setup, optional naming and the platform-specific guide available on demand. Match the whole base address, including tunnel path. Offer a shortcut for a known host while allowing replacement. View sessions switches explicitly and returns to the menu.

## Risks / Trade-offs
A one-time code may be consumed even when verification later fails. Avoid automatic retry and distinguish rejection from connection trouble. Keep guest copy and QR behavior separate.
