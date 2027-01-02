## Context
The stack explicitly turns off iOS content pop. The separate compact shell changes visibility at release with no intermediate frame.
## Goals
Reveal the prior screen while dragging and allow cancellation. Keep existing reader instances and avoid competing with horizontal controls.
## Decisions
Use UIKit for iPhone Detail on iOS 26+ where the installed native stack gives scrollable content precedence. Keep the global opt-out and the editor gesture lock. Keep older systems on native edge navigation.
On a compact inline shell, move an opaque reader over the mounted radar only from an eligible left edge. Track displacement from the first touch, settle using a bounded native animation and publish the list only after successful completion. Cancel on multitouch, termination, resize or selection change. Exclude hidden content from input and accessibility.
## Risks
Responder grant can reset dx. Preserve the initial touch coordinate. Invalidate callbacks before stopping an animation. Check native recognizer arbitration and visible frame continuity by hand on device.
