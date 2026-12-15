## Tasks

- [ ] Write and seal test design (`docs/test/designs/inline-unread-badges.json`) and commit it before any test edits.
- [ ] Update macOS menu bar (`AgentStore.swift`, `MenuView.swift`, `SectionCollapse.swift`) and Command Deck (`CommandPalette.swift`) to remove the standalone `Needs review` section, float unread sessions to the top of `Idle`, show `Clear all / 全部已看` on `Idle` header when unread items exist, and keep unread rows above any collapsed `Idle` tail.
- [ ] Update Web mirror (`internal/server/web/app.js`) to remove the standalone `needs_review` section, sort unread idle sessions to the top of `Idle`, and surface `Clear all` on the `Idle` header in owner mode when unread items exist.
- [ ] Update Mobile app (`mobileapp/src/ui/theme.ts`, `mobileapp/src/ui/SectionList.tsx`, `mobileapp/src/api/types.ts`) to remove the standalone `needs_review` section, sort unread idle sessions to the top of `Idle`, and surface `Clear all` on the `Idle` header in owner mode when unread items exist.
- [ ] Update tests (`ReviewFlagTests.swift`, `CommandDeckTests.swift`, `internal/server/web/reviewflag.test.cjs`, `mobileapp/src/screens/ReviewFlag.test.tsx`), update `docs/design/DESIGN.md` & `DESIGN.zh.md`, map selectors in `docs/test/implementations.json`, refresh, archive OpenSpec, and pass all verification gates.
