## Why
An ambiguous send can lose recovery when a different prompt shares its prefix or a receipt belongs to another request. A late completion or refresh can also change the wrong state.

## What Changes
Check response identity, bound terminal evidence, unify key dispatch, and prevent stale status and resource updates.

## Surfaces
- Terminal and menubar consume corrected native completion data.
- Phone and Android use guarded send reconciliation and HQ index refresh. Duo tabletop uses the existing key controller.
- iPad also protects explicit sidebar choices during preference loading.
- Web checks receipt identity and terminal evidence.

## Capabilities
### Modified Capabilities
- mobile-app: send recovery, workspace preferences, HQ refresh and tabletop input.
- browser-mirror: send recovery.
- agent-radar: completion evidence.

## Impact
Existing contracts and storage formats remain unchanged. No live session input is required.

The macOS menubar Environment Check window also needs independent resizing under menu-bar-app.
