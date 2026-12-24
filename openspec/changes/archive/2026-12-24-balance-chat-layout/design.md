## Context
A fixed participant target adds width only on the leading edge. Separate tool offsets drift as a result.
## Goals / Non-Goals
Center long agent replies and preserve human alignment, selection, scrolling, controls and font sizing. Leave terminal semantics untouched.
## Decisions
Give the opposite edge equal space, using existing outer padding for the avatar. Keep the HQ fold tied to the animated header. Use real vector disclosure icons. Keep scrollable shortcuts accessible.
## Risks / Trade-offs
Narrower lines can wrap earlier. Check small widths, tablet, bilingual messages and color schemes. Preserve full-width terminal and live panels.
