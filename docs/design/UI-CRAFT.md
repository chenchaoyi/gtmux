# UI Craft Standard — gtmux Visual & Interaction Discipline

> Authoritative craft standard for **Web**, **Mobile (iPhone / iPad)**, and **macOS** surfaces.
> Complements `docs/design/DESIGN.md` (architecture & color tokens) with non-negotiable visual polish rules that every UI change MUST satisfy before handoff. Machine-checkable rules are enforced by `scripts/check-design.sh`.

## 1. Spacing Rhythm & Symmetric Vertical Padding

- Use a **4px spacing scale** (`4 / 8 / 10 / 12 / 16 / 20 / 24px`).
- Any horizontal bar bounded by a divider (`border-top` or `border-bottom`) — dialog headers, tab strips (`.hq-hub-tabs`), toolbars, list headers (`.pb-session`) — **SHALL use symmetric top and bottom padding** (e.g. `padding: 10px 20px`, never `padding: 0 20px 10px` or `11px 14px 5px`).
- Interactive list rows and clickable group headers target a minimum height of **`44px`** (`min-height: 44px`) so both mouse clicks and touch taps feel balanced.

## 2. Vector Iconography (No Microscopic Unicode Controls)

- Interactive disclosure chevrons, fold/expand toggles, close buttons, back arrows, and status indicators **SHALL use consistent stroke SVG icons** (`uiIcon(...)` on Web, SF Symbols on macOS, shared vector icons on Mobile) sized **`>= 14px`** (and `>= 16px` for primary toolbar/radar icons per `DESIGN.md §Icon sizes`).
- **NEVER** render interactive fold/expand controls with raw Unicode triangles (`▸`, `▾`, `▴`, `◂`), whose rendered height varies wildly by OS font (often collapsing to ~4px dots on macOS/iOS).
- Disclosure chevrons rotate smoothly (`transform: rotate(90deg)` with `prefers-reduced-motion` respect) between collapsed and expanded states.

## 3. Single-Definition CSS Ownership (No Distant Cascade Clobbers)

- Every component's visual rules (`.pb-session`, `.hq-hub-tabs`, `.cx-slash-popover`, etc.) **SHALL live in one contiguous section** of `internal/server/web/style.css`.
- **NEVER** add a later higher-specificity reset rule (such as `button.pb-session { border: 0; background: transparent; }` 1,700 lines later) that silently erases an earlier component's `border-bottom`, `background`, or `padding`.
- When converting a `<div>` to a `<button>` for accessibility, update the component's own primary rule block directly.

## 4. Opaque Sticky Headers & Clean Layering

- Any `position: sticky` header (`.pb-session`, `.trace-detail-modes`, `.kb-ws-reader-bar`) **SHALL declare an opaque `background` (`var(--bg)` or `var(--surface)`) and a crisp bottom boundary (`border-bottom: 1px solid var(--divider)`)** so scrolled rows never bleed behind sticky text.

## 5. Reading Measure & Overflow-Safe Containment

- Standalone browser/list pages (`All panes`, Knowledge Base reader, etc.) **SHALL constrain content to a comfortable centered reading column on wide desktop screens** (e.g. `max-width: 960px; margin: 0 auto`) so left titles and right status metadata stay in one visual sweep instead of separating by 1,200px.
- Grids and toolbars inside floating windows or dialogs (such as HQ Hub KPI cards and section headers) **SHALL use `minmax(min(Xpx, 100%), 1fr)`, `min-width: 0`, and `flex-wrap: wrap`** so cards and action buttons never clip at the right edge on resize or narrow viewports.
- Center agent replies within the reading column. Count the avatar target in the leading gutter and any overview rail in the trailing gutter. Check expanded and folded replies, Activity and actions at the same width.

## 6. Explicit Interactive Affordances

- Every clickable row, tab, chip, and button **SHALL provide visible `:hover`, `:focus-visible`, and active/selected states**.
- Controls must look interactive at rest — never ship a muted static-looking pill that users cannot distinguish from helper text (e.g. inline `/` autocomplete lists candidates directly rather than showing a bare grey hint label).

## 7. Typographic Hierarchy & Compact Identifier Chips

- Primary titles (`13.5–16px`, `var(--fg)`, `font-weight: 600–700`) must clearly outrank secondary descriptions (`12px`, `var(--fg2)`) and metadata (`11–11.5px`, `var(--fg3)`).
- Monospace system identifiers (`@1`, `%15`) belong in compact, low-noise mono pills (`font-size: 11px`, subtle surface + hairline border, `padding: 1px 6px`) and **MUST NOT** inherit `min-height: var(--control-size)` inside compact sub-lines where they distort row height.

## 8. Multi-Viewport Visual Self-Audit Before Handoff

Before marking any UI change ready for review:
1. Run `./scripts/check-design.sh` (verifies automated craft rules alongside architecture guards).
2. Inspect affected views across **Desktop (`1440px`), Medium/Floating (`800–960px`), and Mobile (`390px`)** in **both Dark and Light themes** — checking top/bottom spacing around every divider, chevron/icon visibility, sticky scroll behavior, right-edge clipping, and hover/focus clarity.
3. Any new recurring visual defect discovered in review **SHALL be added as a rule here and, wherever feasible, as a machine check in `scripts/check-design.sh`**.
