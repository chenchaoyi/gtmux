# Design: Inline Unread Badges Inside Existing Status Sections

## Grouping & Ordering Rules (All Surfaces)

Every surface (`macapp`, `internal/server/web`, `mobileapp`) uses the same pure status-section grouping:
- `waiting` (`Needs you` / `需要你`)
- `errored` (`Errored` / `出错`, idle sessions with `errored == true`)
- `working` (`Working` / `运行中`)
- `idle` (`Idle` / `空闲`, non-errored idle/running sessions — including flagged unread sessions)

Within `idle`:
1. In owner mode (always on macOS; owner/full-scope on Web and Mobile), sessions with `needs_review == true` sort ahead of read sessions (`needs_review == false`).
2. Among unread idle sessions, sort by `review_at` descending (tie-break `since` descending).
3. Among read idle sessions (and in guest mode where review flags are stripped/hidden), sort by `since` descending.

## Inline Indicators & Clear-All Placement

- **Row badges**: Unchanged — auto unread shows the compact cyan dot; manual bookmark shows `bookmark.fill` (macOS) or `>= 14px` SVG bookmark (Web & Mobile); waiting/working panes with manual bookmarks keep their inline bookmark badge in place.
- **`Clear all / 全部已看`**: Rendered on the **`Idle` section header** only when in owner mode AND at least one visible session has `needs_review == true` (so zero extra chrome when nothing is unread). On macOS Command Deck, the top scope strip also retains the `Clear review` (`⌘⇧U`) shortcut button when `needsReviewCount > 0`.
- **Command Deck `Idle` tail collapse**: When `shouldCollapseIdleTail` is active (`store.agents.count > 10`), keep `max(idleCollapsedLimit, unreadCountInIdle)` rows visible so unread sessions at the top of `Idle` are never hidden behind `+N more`.
- **Command Deck `Attention` slice (`Tab` / `!`)**: When `effectiveScope == .attention`, filter the `Idle` section down to `needsReview == true` rows so users triaging via `Tab` / `!` still see every unread session alongside `Waiting`, `Errored`, and `HQ Attention`.
