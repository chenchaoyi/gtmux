## ADDED Requirements

### Requirement: Conversation effort
Mobile Codex profiles with a model SHALL show the reported effort or an explicit unavailable value. Global defaults and other models MUST NOT supply missing effort.

#### Scenario: Conversation effort on a phone
- **WHEN** a Codex profile has no turn effort
- **THEN** the effort row indicates that no value was reported
