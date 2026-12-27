# Proposal: Web UI Craft Standard & All Panes Redesign

## Why

Repeated basic visual-craft defects have slipped into the Web UI because `DESIGN.md` and `scripts/check-design.sh` enforce architectural invariants without codifying or gating fundamental UI craft rules:

1. **All panes**: Session fold arrows render as microscopic ~4px Unicode `▸`/`▾` glyphs (`11px` font), a later `button.pb-session` selector at line 2010 clobbers `.pb-session`'s `border-bottom` and sticky opaque `background` (leaving rows unseparated and scrolling text bleeding through headers), wide desktop screens stretch left titles and right status pips 1200px apart, there are no quick category filters (`All / Agents / Shell / Needs attention`), and `.pb-pid` is bloated by `min-height: var(--control-size)` inside a `11.5px` sub-line.
2. **HQ Hub**: `.hq-hub-tabs` sets `padding: 0 20px 10px`, slamming the tab strip directly against the header divider with zero top breathing room, and machine KPI grids risk clipping inside narrow floating windows.
3. **Systemic**: Workbench sidebar uses another bare Unicode `▾` fold glyph (`app.js:6776`), and there is no authoritative `UI-CRAFT.md` checklist or automated CI check catching these regressions.

## What Changes

1. Author bilingual [`docs/design/UI-CRAFT.md`](../../../../docs/design/UI-CRAFT.md) + `UI-CRAFT.zh.md` codifying 8 enforceable UI craft standards, wire it into `AGENTS.md`, and add automated craft guards to `scripts/check-design.sh`.
2. Redesign the Web **All panes** page: crisp `14px` rotating SVG fold chevrons, consolidated `.pb-session` styling (restoring divider lines, opaque sticky background, symmetric `44px` rhythm, and `:hover`/`:focus-visible`), centered desktop reading column (`max-width: 960px`), quick filter pills (`All / Agents / Shell / Needs attention`), polished `@N` window pills and compact `%N` copy chips.
3. Fix **HQ Hub** `.hq-hub-tabs` symmetric vertical padding (`padding: 10px 20px`) and responsive KPI grid containment (`minmax(min(136px, 100%), 1fr)`), replace Workbench sidebar's raw `▾` with a crisp SVG chevron, and give `.settings-body` clean top spacing.

## Surfaces

- **Terminal**: Unchanged (no web CSS or browser layout).
- **Menubar**: Governed by the shared `docs/design/UI-CRAFT.md` principles going forward; no menubar code changes in this PR.
- **Phone**: Web mirror on narrow viewports stays full-width with touch-friendly `44px` rows and wrapping filter pills; native RN app unchanged in this PR.
- **iPad**: Web mirror on tablet widths benefits from the centered `960px` All Panes column and symmetric HQ Hub tab bar; native RN app unchanged in this PR.
- **Web**: Full All Panes redesign, HQ Hub tab spacing & KPI grid containment fix, Workbench sidebar SVG chevron, and automated CSS/DOM craft checks in CI.
