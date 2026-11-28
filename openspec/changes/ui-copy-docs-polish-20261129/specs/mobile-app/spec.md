## ADDED Requirements

### Requirement: Cross-platform mobile prompts, screen-reader focus, and responsive modal layout

Mobile text prompts SHALL use a cross-platform modal input rather than iOS-only `Alert.prompt`. Modal sheets SHALL NOT wrap interactive children in an accessible touch-stopper that collapses VoiceOver/TalkBack focus, icon controls SHALL carry localized `accessibilityLabel`s, full-screen modals and iPad `UsageSheet` heatmaps SHALL fit within safe areas and sheet bounds, and `openDiff`, `onOpenTaskPane`, and readable external push taps SHALL navigate to their targets.

#### Scenario: Naming a new share link or renaming a server on Android

- **WHEN** an Android owner taps `New link…` in server management or `Rename` in a server menu
- **THEN** a modal text input sheet opens, accepts the label, and submits or cancels cleanly on Android and iOS alike

#### Scenario: Navigating an attachment or share sheet with a screen reader

- **WHEN** VoiceOver or TalkBack is active while `AttachSheet`, `ShareDeliverySheet`, or the `HQDisc` explainer sheet is open
- **THEN** each inner action button is individually focusable with a localized `accessibilityLabel` instead of collapsing into a single container element
