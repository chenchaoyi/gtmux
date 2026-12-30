## Why

Apple runners expose different simulator inventories. A Duo-only runtime can currently win over a standard iPhone. Each repeat then costs another runner allocation, build and device session. Keep release evidence reproducible and make Duo a deliberate choice.

## What Changes

- Choose a regular iPhone and iPad for ordinary acceptance regardless of runtime order.
- Offer a manual Duo run with its own result and screenshots.
- Check device availability before expensive work. Retry a timed-out iPad capture once without replaying gestures.
- Keep release verification tied to the full required set and the actual phone and tablet.

## Capabilities

### Modified Capabilities
- `release-journeys`: choose explicit device lanes and separate optional evidence.

## Surfaces

- Terminal: the journey runner identifies its selected mode and devices.
- Menubar: unchanged.
- Phone: regular iPhone acceptance and opt-in Duo checks.
- iPad: preserve all release checks and required screenshots.
- Web: Actions summary and artifacts identify the scope.

## Impact

CI workflows, the simulator harness, acceptance checks and bilingual operator docs. Non-goals include changing device signing, enabling self-hosted execution of pull requests, or treating local receipts as hosted results.
