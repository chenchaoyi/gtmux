## Context
Show-only notifications miss intermediate keyboard size changes. Preserve native Android resize behavior.

## Decisions
Measure the iOS container in window coordinates, intersect with the docked keyboard and animate changes using keyboard timing. Keep geometry updates local to the wrapper. Preserve home indicator clearance for floating input.

## Risks
Rotation and sheet transitions can produce stale coordinates. Recompute on layout and final notifications. Verify focus, dismissal, reduced motion and repeated frames.
