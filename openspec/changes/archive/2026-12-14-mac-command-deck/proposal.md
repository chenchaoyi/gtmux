# Proposal: Upgrade macOS Quick Switcher (`⌘⌥G`) to Responsive Dual-Pane Command Deck

## Why

The macOS global quick-invoke panel (`⌘⌥G`) currently renders as a narrow single-column `640×480` strip:
- Only ~7–8 rows fit on screen, making it impossible to scan a 12–20 session fleet at a glance.
- Each row shows only a single truncated subtitle with no live goal/last/ask context, and expanding waiting reply options pushes lower rows off-screen.
- The recently added `Needs review` (`needs_review`) section from `AgentStore.radarSections` is dropped in `CommandPalette.swift`, causing missing review grouping and duplicate `IDLE` headers.
- Core HQ attention items (Blocking `humanInput` matters and non-blocking `Proposals`) are absent from the panel, forcing users to leave the keyboard and open HQ Workspace just to see what needs a decision.
- Keyboard navigation lacks scope slicing (`Tab`), section jumping (`⌥↑↓`), smart initial focus on the highest-priority actionable row, inline quick reply (`⌘R`), Pinyin initials matching, and MRU last-session toggle (`⌘L`).

## What Changes

Upgrade the macOS `⌘⌥G` Command Palette into a **responsive, screen-relative dual-pane Command Deck** that aligns strictly with the menu-bar popover's section ordering and sizing discipline (`PanelMetrics`):
1. **Screen-relative adaptive layout (`PaletteLayout`)**: Sizes both width and height relative to the target display's `visibleFrame` and measured chrome (`ChromeHeight`), supporting dual-pane panorama by default on wide displays (`⌘\` toggles dual/single pane and persists preference) and gracefully collapsing to single-pane on narrow displays.
2. **Menubar-aligned section order + HQ Attention**: Mirrors the menu-bar popover's exact ordering — `HQ` → `HQ Attention` (Blocking `humanInput` matters then `Proposals`, hidden when empty) → `Needs you (Waiting)` → `Errored` → `Needs review` → `Working` → `Idle` (tail-collapsed when fleet is large and query is empty) → `Watched` → `Elsewhere` → `External sessions` → `Quick actions`.
3. **Top panorama status filter bar & keyboard-first speed**:
   - `Tab` / `⇧Tab` cycles slices (`All`, `Attention`, `Working`, `HQ`); prefix shortcuts `!` (Attention), `?` (HQ), `>` (Commands), `%` (pane ID) filter immediately.
   - Smart initial focus lands on the highest-priority actionable entry (`Waiting` → `HQ Blocking` → `Errored` → `Needs review` → `HQ Proposal` → `Working` → `HQ`).
   - `⌥↑` / `⌥↓` jumps between section groups; `⌘1`–`⌘9` jumps directly to the first 9 visible entries.
   - `⌘U` toggles `Needs review` on the selected tmux pane, `⌘⇧U` clears all review flags, and jumping to an auto-flagged pane triggers `auto_clear`.
   - `⌘Y` accepts / `⌘D` dismisses a selected HQ Proposal; `⏎` opens an HQ matter in HQ Workspace and `⌘⏎` jumps to its linked execution pane.
4. **Right-pane live context preview (`PalettePreviewView` + `PaletteContextStore`)**:
   - Zero-latency initial render from in-memory `AgentStore` and cached snapshots, backed by fast loopback `GET /api/digest` and throttled `GET /api/hq/workspace` (with CLI fallbacks).
   - Displays agent status, repo/branch, context usage, `Goal`, `Last`, `Ask`, and moves `WaitingReplyView` (`1–9` direct reply) into the right preview pane so the left list never shifts height.
5. **Phase 2 speed accelerators**:
   - `⌘R` opens an inline quick-reply bar inside the right preview pane to send a free-text message directly to the selected tmux pane without leaving the current app.
   - Chinese Pinyin initials and full-pinyin matching (via `CFStringTransform`) in search scoring (`rc` matches `日常更新`).
   - `⌘L` toggles to the previously visited session (MRU stack).

## Surfaces

- **menubar**: Primary target — upgrades `⌘⌥G` Command Palette in `macapp/` (`GtmuxBar`), aligning section ordering (`HQ`, `HQ Attention`, `Needs you`, `Errored`, `Needs review`, `Working`, `Idle`, `Watched`, `Elsewhere`, `External`) and screen-relative layout metrics with `MenuView` / `PanelMetrics`.
- **terminal**: No new CLI commands; reuses existing `gtmux focus`, `gtmux send`, `gtmux digest`, `gtmux agents` review-flag commands, and `gtmux hq` commands as standalone fallbacks.
- **phone**: No change; already surfaces `Needs review` and HQ two-tier decisions in mobile screens.
- **iPad**: No change; shares the mobile implementation.
- **Web**: No change; already surfaces `Needs review`, HQ two-tier decisions, and `⌘K` workbench palette.
