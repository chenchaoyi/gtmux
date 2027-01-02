## ADDED Requirements
### Requirement: One startup signal
The React Native startup view SHALL group the app identity and a localized progress label, announce one busy state, and leave immediately on readiness. On sufficiently tall screens it SHALL include an attributed excerpt from the existing bilingual Dune epigraph.

#### Scenario: Startup in portrait
- **WHEN** settings are restoring and the screen has room for supporting copy
- **THEN** one pane mark, the wordmark and progress appear above the attributed excerpt

#### Scenario: Compact startup
- **WHEN** available height is limited or the text size is large
- **THEN** progress remains accessible without a fixed footer or overlapping text
- **AND** the shared mark remains still with Reduce Motion enabled
