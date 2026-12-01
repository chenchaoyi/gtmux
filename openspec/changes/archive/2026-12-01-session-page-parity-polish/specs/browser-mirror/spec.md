## ADDED Requirements

### Requirement: Desktop composer keys, state-preserving Diff, and Tile approvals

Web desktop sessions (`pointer: fine`) SHALL keep composer quick-tools (snippets, input history, terminal keys entry, and control keys) accessible. Web Diff polling SHALL preserve expanded paths, wrap preference, and scroll offset while offering Expand/Collapse all and error Retry. Workbench tiles SHALL render waiting approval cards and refresh Chat after sends, and Focused Terminal arrow keys SHALL NOT hijack scrolling to switch panes.

#### Scenario: Desktop composer exposes snippets, history, and terminal keys

- **WHEN** a user opens a writable session in a desktop browser (`pointer: fine`)
- **THEN** `.cx-keys` remains visible with Quick replies, Input history, and Terminal keys controls enabled

#### Scenario: Diff poll preserves tree state and supports Retry

- **WHEN** `/api/diff` returns updated content while directories/files are expanded or Wrap is off
- **THEN** the expanded paths and Wrap preference are preserved across the re-render
- **AND** an initial load failure renders an actionable Retry button

#### Scenario: Workbench tile renders approval card and refreshes Chat on send

- **WHEN** a workbench tile's agent enters `waiting` or receives a sent message in Chat mode
- **THEN** the tile renders the waiting approval controls and refreshes its tile transcript after sending

### Requirement: Focused status parity, Chat navigation, and Trace Jump-to-Chat

Web `pollConversationStatus` SHALL track `error`, `error_text`, `bg`, `bg_count`, `bg_text`, and `since`, syncing `lastAgents` and server clock; focused headers and `.chat-state` SHALL show amber `errored` and `bg` cues consistently. Web Chat SHALL offer Jump-to-Bottom and Expand/Collapse all, and Web Trace SHALL provide a Jump-to-Chat action that closes Trace and highlights the matching turn in Chat.

#### Scenario: Errored and background states stay consistent across header and chat banner

- **WHEN** an `idle` pane reports `error: true` or `bg: true` in focused view
- **THEN** both `#bar` and `.chat-state` reflect the errored/background state without showing green `idle`

#### Scenario: Trace jumps directly to the matching turn in Chat

- **WHEN** a user activates `Jump to chat` on a Trace inspector record
- **THEN** the Trace dialog closes and Chat scrolls to and highlights the corresponding turn
