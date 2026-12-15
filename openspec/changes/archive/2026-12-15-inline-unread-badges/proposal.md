# Proposal: Keep Unread Review Markers Inline Within Existing Status Sections

## Why

Lifting unread (`needs_review`) sessions into a standalone **Needs review / 待回看** section mixes two orthogonal dimensions—execution state (`Waiting`, `Errored`, `Working`, `Idle`) and read state (`unread` / `pinned`)—on the same vertical axis. On a busy fleet, it creates visual clutter, adds an extra section header between `Errored` and `Working`, and makes header idle totals (e.g. `13 空闲`) disagree with the visible `Idle` section count (`空闲 12`).

## What Changes

Remove the standalone **Needs review** section across all interactive UI surfaces while keeping every review-flag capability intact:
1. **Pure execution-state sections everywhere**: `Needs you (Waiting)` → `Errored` → `Working` → `Idle` (plus `HQ`, `HQ Attention`, `Watched`, `Elsewhere`, `External` where applicable). Header totals match section counts 1:1.
2. **Unread sessions float to the top of `Idle` with inline badges**: Completed/idle sessions with `needs_review: true` stay inside `Idle`, sorted to the top by `review_at` descending (fallback `since` descending), followed by read idle sessions sorted by `since` descending. Auto-unread rows keep their subtle dot indicator and manual bookmarks keep their bookmark icon (`bookmark.fill` / `>= 14px` SVG).
3. **Contextual `Clear all / 全部已看` on the `Idle` section header**: In owner mode, when at least one session is flagged unread, the `Idle` section header surfaces the compact `全部已看 / Clear all` control (hidden when no unread flags exist or for guests).
4. **Command Deck tail-collapse protection**: In macOS `⌘⌥G` Command Deck, `Idle` tail-collapsing never hides unread sessions (`visibleIdleLimit = max(3, unreadIdleCount)`), and `Attention` slicing (`Tab` / `!`), `⌘U`/`⌘⇧U`, and smart initial focus continue surfacing unread sessions.

## Surfaces

- **menubar**: Removes the separate `Needs review` section from `AgentStore.groupRadarSections`, `MenuView`, and `CommandPalette`; floats unread sessions to the top of `Idle` with inline badges and places `全部已看 / Clear all` on the `Idle` header when unread items exist.
- **terminal**: No change; CLI `gtmux agents --unread`, `--mark-unread`, `--mark-read`, `--clear-all-unread`, and `auto_clear` hooks remain untouched.
- **phone**: Removes the separate `needs_review` section from `mobileapp/src/ui/theme.ts` and `SectionList.tsx`; floats unread idle panes to the top of `Idle` and shows `Clear all / 全部已看` on the `Idle` header in owner mode when unread items exist.
- **iPad**: Shares the mobile `RadarPanel` / `SectionList` implementation automatically.
- **Web**: Removes the separate `needs_review` section from `internal/server/web/app.js`; floats unread idle panes to the top of `Idle` and renders `Clear all / 全部已看` on the `Idle` header in owner mode when unread items exist (hidden for guests).
