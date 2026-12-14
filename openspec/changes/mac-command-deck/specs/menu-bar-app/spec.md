## ADDED Requirements

### Requirement: Mac Command Deck adapts responsively to display dimensions with dual-pane context preview
`CommandPaletteController`, `CommandPaletteView`, and `PaletteLayout` SHALL size panel width and body height relative to the target display's `visibleFrame` and measured `ChromeHeight`. Displays at least `960pt` wide SHALL default to a dual-pane layout toggleable via `⌘\` and persisted in `UserDefaults`, collapsing to single-pane on narrower screens. The right pane SHALL show live digest context and waiting reply options without shifting left-list height.

#### Scenario: Wide display vs narrow display opening Command Deck
- **WHEN** the user opens `⌘⌥G` on a `1728×1080` display and then on a `900×700` display
- **THEN** the wide display opens a top-anchored dual-pane deck sized proportionally to `visibleFrame` with live preview on the right, while the narrow display collapses to a single-pane layout within screen margins

### Requirement: Mac Command Deck aligns section ordering with menu bar and surfaces HQ Attention
`PaletteModel` and `CommandPaletteView` SHALL match the menu-bar section order: `HQ`, `HQ Attention` (Blocking then Proposals when non-empty), `Needs you`, `Errored`, `Needs review`, `Working`, `Idle`, `Watched`, `Elsewhere`, `External sessions`, and `Quick actions`. `Needs review` SHALL use a distinct SwiftUI ID and support `⌘U`/`⌘⇧U` plus `auto_clear` on jump. Empty opens SHALL focus the highest-priority actionable entry and collapse long `Idle` tails when total sessions exceed 10.

#### Scenario: User triages HQ Blocking matters, Proposals, and Needs review sessions from Command Deck
- **WHEN** the user opens `⌘⌥G` with a waiting session, an HQ Blocking matter, an HQ Proposal, and a `Needs review` session
- **THEN** sections render in menu-bar order with `HQ Attention` below `HQ` and `Needs review` between `Errored` and `Working`, initial focus lands on the waiting session, `⏎` opens an HQ matter in HQ Workspace, `⌘⏎` jumps to its linked pane, `⌘Y`/`⌘D` acts on a Proposal, and `⌘U`/`⌘⇧U` manages review flags

### Requirement: Mac Command Deck supports scope slicing, section jumping, inline quick reply, Pinyin search, and MRU switch
`CommandPaletteKeyRouter`, `PaletteModel`, and `PalettePinyinSearch` SHALL support `Tab`/`⇧Tab` scope cycling (`All`, `Attention`, `Working`, `HQ`), prefix filters (`!`, `?`, `>`, `%`), `⌥↑`/`⌥↓` section jumping, `⌘R` inline quick-reply delivery to tmux panes without switching windows, Chinese Pinyin full and initials search matching, and `⌘L` switching to the previously visited session while keeping IME composition keys untouched.

#### Scenario: Keyboard-only triage using Tab slice, Pinyin search, inline reply, and MRU switch
- **WHEN** the user cycles slices with `Tab`, types `rc` to find a session titled `日常更新`, presses `⌘R` to send a one-line reply, and later presses `⌘L`
- **THEN** `Tab` narrows visible rows to the active slice, `rc` matches `日常更新` via Pinyin initials, `⌘R` delivers the reply without stealing focus, and `⌘L` jumps to the previously visited session
