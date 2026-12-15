## MODIFIED Requirements

### Requirement: Dynamic Needs review section and review flag actions in macOS menu bar

The macOS menu bar app SHALL decode `needs_review`, `review_source`, and `review_at` on `Agent` rows and keep flagged sessions inside their existing execution-state sections (`Waiting`, `Errored`, `Working`, `Idle`) without creating a standalone `Needs review` section. Flagged `Idle` rows SHALL sort first by `review_at` descending with auto-dot vs `bookmark.fill` badges, show `Clear all / 全部已看` on the `Idle` header when unread items exist, and fire `auto_clear` on click.

#### Scenario: Needs review section grouping, indicators, and auto-clear on focus

- **WHEN** an idle pane has `needs_review: true`
- **THEN** it stays in **Idle** sorted ahead of read idle panes with its unread dot or manual bookmark badge, and the **Idle** header exposes **Clear all / 全部已看**
- **AND** clicking an `"auto"` flagged pane fires `auto_clear`, while clicking a `"manual"` pane preserves its bookmark
- **AND** when no panes are flagged unread, no **Clear all** button is shown

### Requirement: Mac Command Deck aligns section ordering with menu bar and surfaces HQ Attention

`PaletteModel` and `CommandPaletteView` SHALL match the menu-bar section order: `HQ`, `HQ Attention` (Blocking then Proposals when non-empty), `Needs you`, `Errored`, `Working`, `Idle` (unread sessions sorted first with inline badges), `Watched`, `Elsewhere`, `External sessions`, and `Quick actions`. Flagged sessions SHALL support `⌘U`/`⌘⇧U` and `auto_clear` on jump. Empty opens SHALL focus the highest-priority actionable entry and keep unread idle rows above any collapsed `Idle` tail.

#### Scenario: User triages HQ Blocking matters, Proposals, and Needs review sessions from Command Deck

- **WHEN** the user opens `⌘⌥G` with a waiting session, an HQ Blocking matter, an HQ Proposal, and an unread idle session
- **THEN** sections render in menu-bar order without a separate `Needs review` section, the unread session appears at the top of **Idle** with its inline badge, initial focus lands on the waiting session, `⏎` opens an HQ matter in HQ Workspace, `⌘⏎` jumps to its linked pane, `⌘Y`/`⌘D` acts on a Proposal, and `⌘U`/`⌘⇧U` manages review flags
