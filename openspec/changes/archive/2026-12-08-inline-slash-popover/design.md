# Design: Inline `/` and `$` Autocomplete Popover

## Trigger & Filtering Rules

Both Web (`internal/server/web/app.js`) and Mobile (`mobileapp/src/ui/slashPopover.ts`) implement the same pure trigger parser:

- Input `raw` must contain no newline (`\r` or `\n`) and must not have a staged command chip (`selectedCommand != null`).
- Leading slash token: `/^\/([A-Za-z0-9._:-]*)$/` → `{mode: 'slash', query}` (matches commands first, then skills).
- Leading skill token: `/^\$([A-Za-z0-9._:-]*)$/` → `{mode: 'skills', query}` (matches skills only).
- Once the user types whitespace (e.g. `/rename new-title`), the single-token regex no longer matches, so the popover closes cleanly and `Enter` submits normally.

Ranking within each section (commands, then skills):
1. Prefix match on the identifier (`cmd.slash` without leading `/` or `skill.slug`) comes first.
2. Substring match on identifier, localized title, or description comes second.
3. Inline list caps visible rows at 8 items to keep the composer viewport compact, while the footer button opens the full palette pre-filled with the active query.

## Catalog Loading & State Safety

- **Web**: Reuses `cachedCatalog` / `cachedCatalogPane` inside `createComposer`. An in-flight fetch guard (`inlineCatalogSeq`, `inlineCatalogLoading`, `inlineCatalogError`) prevents duplicate concurrent fetches and discards stale responses if the user switches panes or disconnects.
- **Mobile**: Shares `ensureCommandsCatalog()` between the `/` button (`openCommands`) and the inline popover `useEffect`, preserving `commandsReqSeq` + `keyTargetRef` stale-response protection.

## Selection & Keyboard Contract

- Selecting a **command**:
  - Clears the triggering `/query` or `$query` token from the composer input.
  - Stages as a removable command chip if `shouldStageCommand(cmd)` is true, opens confirmation dialog (`confirmCommandDialog` / `Alert.alert`) if `cmd.requires_confirm` is true, or executes immediately otherwise.
- Selecting a **skill**:
  - Clears the triggering token, attaches the removable skill chip (deduplicated by `slug`), and focuses the input for task text.
- **Web keyboard handling** on `textarea` `keydown`:
  - Only intercepts keys when the popover is visible and not dismissed.
  - `ArrowDown` / `ArrowUp` cycles `inlineActiveIdx` across rendered items.
  - `Tab` or plain `Enter` (no modifiers, not IME composing) applies the highlighted item when at least one item matches; if zero items match, `Enter` falls through to normal submission so users can still run unlisted `/custom` commands directly.
  - `Escape` sets `inlineDismissedValue = ta.value` and hides the popover until input text changes.
