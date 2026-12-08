# Design: Web UI Craft Standard & All Panes Redesign

## 1. Authoritative UI Craft Standard & Automated Guard

`docs/design/UI-CRAFT.md` (with Chinese twin `UI-CRAFT.zh.md`) defines 8 concrete rules referenced by `AGENTS.md`:
1. 4px spacing grid & symmetric vertical padding on bordered headers/tab bars/list rows.
2. Vector iconography (`>= 14px` SVG stroke icons for interactive chevrons/controls; no microscopic Unicode `▸`/`▾` fold triangles).
3. Single-definition CSS ownership (no distant higher-specificity overrides silently wiping `border-bottom`/`background`).
4. Opaque sticky headers with explicit bottom boundaries.
5. Centered desktop reading measure (`max-width: 960px`) for standalone list/browser pages and overflow-safe responsive grids inside floating windows/dialogs.
6. Explicit interactive affordances (`:hover`, `:focus-visible`, active states).
7. Clear typographic hierarchy and compact mono pills for identifiers (`@N`, `%N`).
8. Real-render multi-viewport verification before handoff.

`scripts/check-design.sh` adds machine checks verifying:
- `docs/design/UI-CRAFT.md` and `UI-CRAFT.zh.md` exist.
- Interactive fold headers in `internal/server/web/app.js` do not use bare Unicode `▸`/`▾` glyphs.
- `.hq-hub-tabs` and bordered tab bars in `internal/server/web/style.css` do not regress to `padding: 0 <x> <y>`.
- No duplicate `button.pb-session` override strips `.pb-session`'s `border-bottom` or sticky `background`.

## 2. All Panes Redesign

- **Header & centered container**: `#panes-bar` and `#panes-list` keep a centered max-width measure (`max-width: 960px; margin: 0 auto` on wide viewports via inner layout alignment) so session titles on the left and counts/status pips on the right remain within one glance.
- **Quick filter bar (`#panes-filters`)**: Sits cleanly below `#panes-bar` (inside the same centered measure) with filter pills:
  - `all` (`All` / `全部`)
  - `agent` (`Agents` / `Agent`)
  - `shell` (`Shell` / `终端`)
  - `waiting` (`Needs attention` / `待处理`, shown whenever `needYou > 0` or currently active)
  - Filters compose with `#panes-search` and update counts cleanly.
- **Session header (`.pb-session`)**:
  - Consolidated single CSS block (removing the clobbering `button.pb-session` rule at line 2010): `width: 100%; border: 0; border-bottom: 1px solid var(--divider); background: var(--bg); min-height: 44px; padding: 10px 16px;`.
  - Hover highlight (`background: var(--hover)`), focus ring (`outline: 2px solid var(--accent-ink)`).
  - Crisp `14px` SVG fold chevron (`uiIcon('right')`) inside `.pb-chev-fold`, rotated `90deg` when expanded (`:not(.folded) .pb-chev-fold svg`).
  - Session title at `13.5px`, `font-weight: 600`, `color: var(--fg)`.
  - Window IDs rendered as compact mono pills (`.pb-wid-pill`) instead of bare text mashed against the session name.
- **Pane row (`.pb-row`)**:
  - `.pb-pid` rendered as a crisp compact mono pill (`min-height: 22px; padding: 1px 6px;`) rather than inheriting `min-height: var(--control-size)` (`32–44px`) inside the `11.5px` subtitle line.

## 3. HQ Hub & Systemic Polish

- `.hq-hub-tabs`: `padding: 10px 20px;` (symmetric 10px top & bottom between `.dialog-head` divider and tab bar bottom divider).
- `.hq-machine-kpis`: `grid-template-columns: repeat(auto-fit, minmax(min(136px, 100%), 1fr))` and `.hq-machine-kpi { min-width: 0; }` so cards wrap gracefully inside narrow/resized HQ Hub windows without right-edge clipping.
- Workbench sidebar `.tree-win`: replace bare `<span>▾</span>` with `.tree-win-chev` containing `uiIcon('down')` (`12px` SVG).
- `.settings-body`: `padding: 10px 18px 12px;` so the first fieldset never hugs the header divider.
