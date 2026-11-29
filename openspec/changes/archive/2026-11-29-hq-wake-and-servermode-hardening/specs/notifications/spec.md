## ADDED Requirements

### Requirement: HQ wake and attention desktop notices are localized, coalesced, and auto-withdrawn

HQ channel, workspace, and relay desktop notices SHALL localize via `i18n.Tr` according to configured language, coalesce channel alerts under `channel/wake-delivery` (`hq-channel.attention`) with auto-withdrawal upon recovery, and refrain from paging the desktop for standalone `submission-unknown` bookkeeping.

#### Scenario: Chinese channel notice coalesces and withdraws on recovery

- **WHEN** `lang` is `"zh"` and an actionable HQ wake channel issue occurs and later resolves
- **THEN** `watchWakeHealth` posts a Chinese notice with `AttentionID: "channel/wake-delivery"`, updates `hq-channel.attention`, and writes `[]` on recovery so the menu-bar app withdraws the banner
