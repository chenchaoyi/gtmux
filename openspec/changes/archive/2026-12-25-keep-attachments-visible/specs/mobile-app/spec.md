## ADDED Requirements

### Requirement: Reachable attachment choices
The mobile composer SHALL release input focus when opening the attachment menu, keep actions reachable under keyboard transitions, and preserve existing draft content.

#### Scenario: Tapping add during keyboard presentation
- **WHEN** the attachment chooser opens before keyboard dismissal finishes
- **THEN** its options remain scrollable and only the first selected action runs after dismissal
