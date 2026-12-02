## ADDED Requirements

### Requirement: Single-window iOS scene lifecycle with buffered notification and link handoff
The iOS app SHALL adopt the single-window `UIWindowScene` lifecycle via `SceneDelegate` while keeping the React Native factory on `AppDelegate`. Cold and warm notification responses and scene links SHALL be buffered until JavaScript acknowledges them, UIKit quick-reply completions SHALL wait for asynchronous send settlement with a bounded fallback timeout, and live root layout metrics SHALL drive shared viewport sizing across iPhone and iPad.

#### Scenario: Background quick reply arrives before a visual scene connects
- **WHEN** a notification quick-reply action arrives while no visual `UIWindowScene` is attached
- **THEN** `AppDelegate` starts the headless React root, buffers the response with its completion callback, and JavaScript drains and acknowledges it after the reply finishes without blocking on safe-area insets

#### Scenario: Cross-server notification tap supersedes an earlier switch
- **WHEN** a user taps a notification for server B while a switch to server A is still settling
- **THEN** generation-checked intent ownership discards the superseded server A intent and opens the target pane only after server B is active and navigation is ready

#### Scenario: Scene link arrives while attaching a headless bridge or in warm state
- **WHEN** a `gtmux://usage` link arrives through `SceneDelegate`
- **THEN** `SceneLinkBuffer` retains the link until `UsageWidgetBridge` drains and acknowledges it, and guest or demo connections consume the initial link without reopening it on a later owner session
