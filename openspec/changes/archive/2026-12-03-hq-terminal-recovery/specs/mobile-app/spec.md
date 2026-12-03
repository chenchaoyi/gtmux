## ADDED Requirements

### Requirement: HQ Waiting Interaction Card and On-Demand Live Terminal Recovery
The mobile app MUST allow paired users to answer waiting HQ prompts directly inside `HQScreen`, inspect HQ's live tmux terminal screen with interactive recovery keys on demand, and jump directly to the live terminal screen from `SendFailedBar` whenever a send is refused due to screen state (`draft`, `asking`, `unavailable`, or `unconfirmed`).

#### Scenario: Waiting HQ prompt or survey can be answered in one tap
- **WHEN** HQ's status is `waiting` with replyable options (including digit `0`, such as `[0] Skip`)
- **THEN** `HQScreen` renders `SessionInteractionCard` with the prompt options and dispatches the chosen digit key (`0..9`) on tap

#### Scenario: User can inspect and recover HQ terminal on demand or from a send refusal
- **WHEN** a user opens `SessionToolsMenu` in `HQScreen` or taps `Terminal` (`查看终端`) on `SendFailedBar` after a `draft-present` or screen-state send refusal
- **THEN** the app opens `LiveTerminalModal` showing live colored pane output and interactive recovery keys (`Esc`, `Ctrl+U`, `Ctrl+C`, `0`, `↑`, `↓`, `Enter`, `q`)
- **AND** tapping `Terminal` (`查看终端`) on `SendFailedBar` in `DetailScreen` switches directly to Terminal mode
