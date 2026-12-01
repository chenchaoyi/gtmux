# Design: macOS Menu-Bar Popover Main Page Polish

## 1. Exact Section-Aligned Header Summary

`MenuView.summaryText` reflects the exact sections rendered below:
- Exclude supervisor from per-status worker counts (HQ has its own card) and separate tmux worker sections (`waiting`, `errored`, `working`, `idle`) from trailing non-tmux sections (`elsewhere`, `external`).
- Preserve `"no agents"` when empty and `"External conversations · HQ off"` when only status-only external rows exist (`store.total == 0`).
- Omit zero-count `waiting`/`errored` buckets so calm states stay clean, while always surfacing `errored` whenever > 0 so counts add up visually with section headers.

## 2. Calm HQ Card & Clickable Acts

- When `hqExpanded == false` and `store.hqState == .resource`, render only the single red `machine` row inline inside the HQ card (using already-polled `store.resource` with zero extra CLI spawns) instead of forcibly expanding all 5 routine rows.
- When `hqExpanded == true`, hide the redundant `⊞` / `📖` icon buttons in the HQ banner (keeping them when collapsed).
- In `hqReportRowView`, route `.did` (`HQ acts`) clicks to `HQWorkspaceController.shared.show(l10n: l10n, selection: .activity)` with a chevron indicator, while preserving `HQReportRow.door == nil` for existing `HQCardReportTests`.

## 3. Compact Footer & Severity-Tiered Health

- `EnvironmentBannerMode`: `.fullBanner` when `health.checking`, `health.failed`, or `(health.report?.counts["blocking"] ?? 0) > 0`; `.compactBadge(count)` when only non-blocking `recommended` advisories exist; `.hidden` otherwise.
- Place the localized `macwindow` local workspace button right on the single bottom bar beside `+ New session` (reclaiming two full-width rows ~74pt while keeping the bottom-bar placement and icon contract), and also keep it in the `⚙` menu.
- Shorten idle footer version text to `v\(appVersion)` (with concise check states).

## 4. Hover Feedback, Keyboard Flow & Agent Context Menu

- Add lightweight hover highlight pills for toolbar icons, footer controls, and readable `NativeRowView` rows (with a trailing `chevron.right` cue when readable).
- Support `/` and `⌘F` to open/focus search, `Ctrl+N`/`Ctrl+P` to move selection, and show match count + clear (`✕`) button in the search bar.
- Add `.contextMenu` on `AgentRowView` for tmux agents: Jump to Terminal, Copy Pane ID, Copy Session Name, Screenshot to This Agent (passing `preferredPaneID` into `ScreenshotController.start`), and Open Local Workspace.
