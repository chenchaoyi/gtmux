# Change: Instant Live View Tail Rendering & Comprehensive iPad UI/UX Polish

## Why

1. Expanding Live View in Chat (`LiveProgress.tsx`) synchronously mounts up to 1,000 lines (~32 selectable multi-span `<Text>` chunks) inside nested `ScrollView`s while re-rendering the entire Markdown conversation tree on toggle and on every 1.5s pane poll, causing noticeable delay and initial stutter.
2. A full code-grounded iPad audit against `docs/design/MOBILE.md` §5 and `SURFACES.md` uncovered five P0 defects (collapsed sidebar button covering headers/back buttons, selecting 2nd+ native sessions broken, `KnowledgeSheet` topic trap, `compact ↔ regular` Split View navigation desync, cramped `KnowledgeSheet` split and misaligned `ActBar`), five P1 ergonomics gaps (full-width stretched modals/sheets/pairing/fullCompose, hardware keyboard gaps for `⌘K`/`⌘⏎`/`Esc`/`cursor`/`⌘=`/`⌘F`, full-width Chat/HQ composer and `HQConsoleView` chrome collapse on `workspaceMode`, rigid 2-col `PaneBrowserView` in portrait, missing sidebar active state/HQ card), and five P2 iPad-native polish items (pointer hover, fullscreen sidebar auto-hide, safe-area & `TerminalKeyPanel` breakpoints, masonry `PaneBrowserView`, lone HQ card width and `⌘⇧N`/`⌘,` shortcuts).

## What Changes

- **Live View expand performance (`LiveProgress.tsx`, `ChatView.tsx`, `DetailScreen.tsx`, `HQScreen.tsx`)**:
  - Progressive tail-first rendering: mount only the tail window (~64 rows, 2 chunks) on first expand frame for instant paint, loading older scrollback chunks progressively when scrolling upward or after interactions settle.
  - Decouple the Live View overlay and `lines` updates from the memoized Markdown turns list so toggling Live View and 1.5s pane polls never reconcile conversation bubbles or `ToolSteps`.
- **iPad P0/P1/P2 UI/UX fixes** across `SplitShell.tsx`, `App.tsx`, `KnowledgeSheet.tsx`, `RadarPanel.tsx`, `HQCard.tsx`, `DetailScreen.tsx`, `HQScreen.tsx`, `HQHeader.tsx`, `HQWorkspaceView.tsx`, `HQBriefCard.tsx`, `HQOverview.tsx`, `PaneBrowserScreen.tsx`, `DesktopConversationView.tsx`, `ExternalConversationHeader.tsx`, `Composer.tsx`, `RowSheet.tsx`, `AttachSheet.tsx`, `SnippetsPicker.tsx`, `SnippetsModal.tsx`, `HistoryModal.tsx`, `PairingScreen.tsx`, `SettingsRow.tsx`, `TerminalKeyPanel.tsx`, `KeyCommandBridge.tsx`, `keymap.ts`, `HoverPressable.tsx`, and `shellDrift.test.ts`.

## Surfaces

- **terminal**: No CLI behavior changes.
- **menubar**: No macOS menu-bar UI changes.
- **phone**: Benefits directly from instant Live View tail rendering and decoupled chat updates; compact phone layout and navigation stay intact.
- **iPad**: Primary target — resolves all P0/P1/P2 regular-shell layout, navigation, multitasking, modal sizing, pointer hover, and hardware keyboard gaps.
- **Web**: No Web UI changes.
