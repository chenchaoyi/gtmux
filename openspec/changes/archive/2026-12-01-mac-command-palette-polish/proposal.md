# Proposal: Mac Command Palette (`⌘⌥G`) Polish & Productivity Upgrade

## Why

The macOS global quick switcher (`CommandPalette.swift`, summoned via `⌘⌥G`) has lagged behind the menu-bar popover (`MenuView.swift`) and accumulated several keyboard and layout defects:

1. **Keyboard & lifecycle defects (P0)**:
   - Local `.keyDown` monitor intercepts `Return`, `Escape`, and arrow keys during IME composition (`hasMarkedText()`), breaking CJK search input.
   - Re-opening the reused `NSPanel` never re-asserts SwiftUI search field focus because `.onAppear` only runs once.
   - Hardcoded height formula (`min(count * 54 + 120, 380)`) leaves dead whitespace and shifts the panel's top edge (search bar) while typing; `center()` always opens on `NSScreen.main` instead of the pointer's display.
   - Live `AgentStore` refreshes can leave `selected` out of bounds or shifted onto a different agent.
   - Plain `1–9` sends digits blindly on waiting rows even before options load or when no numbered options exist; `WaitingReplyView` advertises `← close` which does nothing in the palette; `Escape` dismisses immediately instead of clearing a non-empty query first.
2. **Information & capability gaps (P1)**:
   - HQ (`isSupervisor`), watched plain panes, external desktop conversations, and native non-tmux sessions are invisible in `⌘⌥G`.
   - Agent rows drop `waitingRowTint`, `errored` error text/pill, `bg` background-running pill/text, `detached` pill, `latest` pill, and live spinning `working` rings (`surfaceVisibility` never injected).
3. **Visual & productivity upgrades (P1/P2)**:
   - Light mode outer stroke uses white `0.10` (invisible on light frosted panel) and private low-contrast text opacities diverge from `Theme.Palette`.
   - Left row indices `1–9` visually collide with `WaitingReplyView`'s `1/2/3` reply badges; section headers omit counts; empty fleet shows a dead "No matching agents" message.
   - Built-in quick actions (`>` command mode or keyword search: new session, screenshot, HQ workspace/board/knowledge/usage, all panes, restore, doctor, pair phone, preferences), `Ctrl+N`/`Ctrl+P`, `⌘⏎` secondary open, `⌘C` copy pane ID, and relevance-ranked search turn `⌘⌥G` into a true global command center.

## What Changes

- Upgrade `CommandPalette.swift` (and add small pure helpers for key routing, layout anchoring, and command entries), expose `onOptionsLoaded` / `showCollapseHint` on `WaitingReplyView`, add relevance scoring in `AgentStore.swift`, and wire quick commands + secondary actions in `AppDelegate.swift`.
- Add comprehensive unit tests in `macapp/Tests/GtmuxBarTests/CommandPaletteTests.swift`.

## Surfaces

- **Terminal**: No change.
- **Menu bar**: Directly upgrades the macOS `⌘⌥G` Command Palette panel and shares `WaitingReplyView` option-loaded feedback cleanly without regressing the menu-bar popover.
- **Phone**: No change.
- **iPad**: No change.
- **Web**: No change.
