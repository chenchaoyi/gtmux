## Why
A user needs to review installed integrations before removing them. A remote assistant needs an identity separate from local terminal access.

## What Changes
- Add an optional loopback HTTP MCP resource with externally issued OAuth tokens and revocable client grants.
- Add a native installer inventory and selection review to Settings.

## Capabilities
### Modified Capabilities
- agent-connections: remote authorization and native review.

## Surfaces
- terminal: explicit remote mode alongside stdio
- menubar: review individual integrations and service removal in General
- phone: no change to device pairing or mobile screens
- iPad: no change to tablet screens
- Web: OAuth discovery for MCP clients, no browser console change
