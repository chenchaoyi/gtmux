## Tasks

- [x] Audit `CommandPalette.swift`, `MenuView.swift`, `PanelSize.swift`, `HQOverviewModel.swift`, and `digest.go` for sizing, ordering, and data contracts.
- [ ] Write and seal test design (`docs/test/designs/mac-command-deck.json`) and commit it before any test edits.
- [ ] Implement `PalettePinyinSearch.swift` for cached Chinese Pinyin full + initials matching and integrate into `AgentStore` / `PaletteModel` search.
- [ ] Implement `PaletteContextStore.swift` for fast loopback `GET /api/digest`, throttled `GET /api/hq/workspace` (with CLI fallbacks), and proposal actions.
- [ ] Implement `PalettePreviewView.swift` for right-pane agent digest preview, moved `WaitingReplyView`, `⌘R` inline quick reply, HQ matter/proposal detail cards, and command previews.
- [ ] Upgrade `CommandPalette.swift` and `AppDelegate.swift`: screen-relative `PaletteLayout`, dual/single pane (`⌘\`), top scope filter bar (`Tab`/`⇧Tab`, `!`/`?`/`>`/`%`), menubar-aligned ordering with `HQ Attention` and `Needs review` (`⌘U`/`⌘⇧U` + `auto_clear`), smart initial focus, `⌥↑↓` section jump, `⌘Y`/`⌘D` proposal actions, `⌘L` MRU switch, and `Idle` tail collapse.
- [ ] Add comprehensive tests in `CommandDeckTests.swift` (and update `CommandPaletteTests.swift` where layout/order evolved), map in `docs/test/implementations.json`, refresh, and verify PR commit order.
- [ ] Update `docs/design/DESIGN.md` and `docs/design/DESIGN.zh.md` (`§4` Quick switcher), archive OpenSpec change, and pass `swift test`, `make check`, and `./scripts/check-design.sh`.
