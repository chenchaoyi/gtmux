# Proposal: macOS Menu-Bar Popover Main Page Polish

## Why

The macOS menu-bar popover (`MenuView.swift`) has accumulated visual and cognitive overhead as HQ reporting, environment health, external sessions, and local workspace entries were added:

1. Header `summaryText` counts disagree with the visible section counts below (external sessions get folded into `idle`, `errored` is omitted, and the leading total mixes HQ + workers + external).
2. On a red machine tier, the HQ card expands all 5 rows (~35% of the panel), duplicates the banner's `⊞` / `📖` doors, and renders `HQ acts` as a non-clickable dead row even when it lists wake anomalies.
3. Three stacked bottom bars (`environmentBanner` for non-blocking advisories, full-width `Open local workspace`, and the bottom action bar with `gtmux X · by ccy`) compress the agent list.
4. Toolbar buttons, footer buttons, and clickable external conversation rows lack hover feedback; `/` / `⌘F` / `Ctrl+N`/`Ctrl+P` shortcuts and search clear/count chrome are missing; and tmux agent rows have no right-click context menu.

## What Changes

- Align `MenuView.summaryText` 1-to-1 with the visible section counts (`waiting`, `errored`, `working`, `idle`, `external`/`elsewhere`).
- Keep HQ compact with a 1-line inline red machine alert strip when collapsed, hide duplicate banner doors when expanded, and make `HQ acts` open HQ Workspace Activity.
- Tier `EnvironmentHealth` visibility (full banner only for checking/failed/blocking; compact `🩺 N` badge in the footer for non-blocking advisories), move `Open local workspace` into a compact bottom-bar button with the `macwindow` icon, and tighten the footer version label to `vX.Y.Z`.
- Add hover affordances across toolbar/footer/external rows, subtle clickable chevron on readable external sessions, `/` / `⌘F` / `Ctrl+N`/`Ctrl+P` keyboard shortcuts, search clear/count chrome, and a right-click context menu on `AgentRowView` (jump, copy pane ID/session name, targeted screenshot, local workspace).

## Surfaces

- **Terminal**: No change.
- **Menu bar**: Refines `MenuView.swift`, `ScreenshotController.swift`, and `AppDelegate.swift`.
- **Phone**: No change.
- **iPad**: No change.
- **Web**: No change.
