## Why
A wake can remain in the composer while another channel declares success. A quoted continuation or a blank paragraph can also hide edits from an automatic Enter.

## What Changes
- Preserve multiline drafts and distinguish Codex status hints from actual output.
- Protect known composers across paste, retry, slash commands and HQ rotation.
- Require fresh submission evidence before acknowledging a task or wake.

## Surfaces
- Terminal CLI and HQ use guarded input and fresh receipts.
- Menubar, phone, iPad and Web keep the same API. Fast sends leave unverified tasks pending.

## Capabilities
### Modified Capabilities
- `agent-dispatch` covers terminal input, confirmation and ledger transitions.
- `hq-wake-protocol` covers wake and rotation safeguards.

## Impact
Go dispatch, hook, event, driver, HQ and server adapters. No new dependency.
Non-goals include changing native acceptance semantics, replacing tmux or publishing a release.
