# Tasks: Cross-Surface Session Page Parity & Polish

- [x] Seal and commit test design `docs/test/designs/session-page-parity-polish-20261201.json` (`SPP-001`..`SPP-006`) before modifying test files.
- [x] Implement Web desktop `.cx-keys`, state-preserving Diff (Expand/Collapse all + Retry), focused status/header parity (`bg`/`error`), Chat Jump-to-Bottom + Expand-all, Workbench Tile approval card + Chat send echo + readable native `⌘K`, Focused Terminal arrow fix, Live View typography sync, Trace Jump-to-Chat + ETag/context dedup, and CSS/JS cleanup.
- [x] Implement Mobile `DiffModal` light-mode theming + selection + Expand/Collapse all + refresh + persisted wrap, persisted `terminalLayout`, `DesktopConversationView` display menu + fullscreen, light-mode Chat fullscreen bar, iPad `JumpToBottom` alignment, scoped `HistoryModal` clear, detached-HEAD Diff access, and `TraceModal` overview bar + sectioned filters + contrast/document fixes + Jump-to-Chat.
- [x] Add unit tests (`SPP-001`..`SPP-006`), map selectors in `docs/test/implementations.json`, refresh catalogue, archive OpenSpec, and pass all verification gates.
