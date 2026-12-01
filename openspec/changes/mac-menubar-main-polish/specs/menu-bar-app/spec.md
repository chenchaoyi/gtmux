## ADDED Requirements

### Requirement: Menu-bar header summary aligns with visible sections and HQ card stays calm on alerts
`MenuView.summaryText` SHALL report counts matching visible sections below (separating `waiting`, `errored`, `working`, `idle`, and `external`/`elsewhere` sessions). When collapsed on a red machine tier, the HQ card SHALL show a single inline red machine alert row instead of auto-expanding routine rows, hide duplicate banner doors when expanded, and open HQ Activity on `HQ acts` click.

#### Scenario: Fleet with errored, working, idle, and external sessions
- **WHEN** the popover renders 1 errored, 2 working, 3 idle tmux agents, and 2 external sessions
- **THEN** the header summary shows `1 errored · 2 working · 3 idle · 2 external` (localized in zh/en) matching every section header count below

### Requirement: Menu-bar footer tiers health alerts and adds hover, search shortcuts, and agent context menu
`MenuView` SHALL show a full environment banner only while checking, failed, or with blocking issues, collapsing advisory-only findings into a compact footer badge, keep the `macwindow` local workspace button compact on the bottom bar, and render `vX.Y.Z`. Controls and readable external rows SHALL show hover feedback, `/` and `⌘F` SHALL open search, `Ctrl+N`/`Ctrl+P` SHALL navigate, and tmux rows SHALL offer a context menu.

#### Scenario: Advisory-only doctor findings and targeted agent screenshot
- **WHEN** environment health reports only non-blocking recommendations and the user right-clicks a tmux agent row
- **THEN** the footer shows a compact advisory badge instead of a full-width banner, and the row context menu offers copy pane ID, copy session name, targeted screenshot preselecting that pane, and local workspace
