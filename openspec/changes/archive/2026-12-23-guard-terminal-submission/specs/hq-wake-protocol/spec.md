## ADDED Requirements
### Requirement: Terminal wake and rotation ownership
A terminal wake SHALL require an exact batch receipt for the intended session or an unambiguous history boundary. A quoted continuation SHALL remain draft content. Rotation and bootstrap SHALL recheck the intended target and stable owned text after paste before sending Enter.

#### Scenario: User edits a wake
- **WHEN** an additional paragraph or quoted line appears in the composer
- **THEN** recovery leaves it untouched and cannot use the still-visible draft as a receipt

#### Scenario: Reset is interrupted
- **WHEN** the target changes, copy mode opens or the reset draft changes
- **THEN** no reset Enter or blind repaste follows
