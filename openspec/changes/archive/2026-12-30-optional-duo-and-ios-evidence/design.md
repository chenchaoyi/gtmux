## Context

Simulator runtime order can vary between allocations, even on the same commit. A single simulator screenshot timeout also caused a repeat of a completed phone suite.

## Decisions

Use explicit target profiles with one inventory selector for preflight and execution. Rank compatible devices before choosing a runtime. Preserve the existing iPhone and iPad matrix as the release verifier default. Reuse the existing simulator build and WebdriverIO harness for a manual, unsigned Duo job. Keep Duo reports separate by kind and artifact name. Require the same phone screenshots. Bound screenshot retries to a single timeout and keep UI assertions unchanged.

## Risks

The Mac pool may lack the requested hardware template. Fail before dependency installation. Local evidence remains separate. A manual job failure never triggers automatic release retries.

Pull requests run smoke, radar, send feedback and photo markup on a regular phone. Full CI remains available by dispatch and mandatory for release. Smoke evidence has its own identifier.
