## Why

A guarded paste can stall before Enter. A return code alone leaves the supervisor unaware of a stranded continuation.

## What Changes

Persist the write boundary before input and wake HQ on stalled deliveries. Observe the original attempt without replay.

## Capabilities

### Modified Capabilities
- `agent-dispatch` tracks interrupted quota delivery through settlement.

## Surfaces

- Terminal and attach use the HQ alert. No new terminal writer or attach capability.
- Menubar continues to consume ordinary status.
- Phone and iPad have no new controls.
- Web has no new controls.

## Impact

HQ dispatch and slow tick share a private receipt with no raw draft or screen.
