## ADDED Requirements

### Requirement: Mac HQ Usage supports agent scope selection, tailored limit cards, and comparison

`HQUsageView` and `HQUsageAccounts` on macOS SHALL provide persistent agent visibility selection and quick scope chips, structured per-agent limit cards with headroom and reset pace, and a comparative analysis block matching the mobile information hierarchy.

#### Scenario: Mac HQ Usage scopes and compares selected agents

- **WHEN** the user selects or hides agents in the macOS HQ Usage view
- **THEN** limit cards, activity charts, comparative share rows, insights, and session rows scope to the active selection and persist hidden-agent choices in `UserDefaults`
