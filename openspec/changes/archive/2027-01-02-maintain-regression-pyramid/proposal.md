## Why

Simulator photo seeding can prevent unrelated pull requests from reaching their tests. Each fix needs a regression check at the lowest layer that reproduces the failure. Reviews should also identify obsolete or duplicated checks.

## What Changes

Keep native Photos handoff and markup in full acceptance. Remove the photo fixture from routine iPhone smoke. Record regression coverage, deliberate manual checks and test retirement decisions in review. Add lightweight validation and document the release evidence.

## Surfaces

- terminal and menubar: no product changes. Check logic with Go or Swift first.
- phone: smaller iOS PR smoke, full native picker acceptance retained.
- iPad: unchanged split view acceptance on main.
- Web: test logic before browser interaction. Manual checks remain outside automated passes.
