## ADDED Requirements
### Requirement: Keyboard state agrees across mobile controls
The iOS conversation and HQ header SHALL track docked keyboard visibility through frame changes.

#### Scenario: Keyboard moves away from the bottom
- **WHEN** an iPad keyboard floats while editing at the live edge
- **THEN** the header becomes available and the reader regains bottom space

#### Scenario: Equivalent frames repeat
- **WHEN** the same visibility is reported repeatedly
- **THEN** the header animation does not restart

### Requirement: Proportional usage comparisons
Mobile and menu bar agent comparisons SHALL sort and draw usage by measured values without a minimum percentage.

#### Scenario: Zero or small values
- **WHEN** a row has zero quota usage and other rows have small positive percentages
- **THEN** the zero row has no fill and lower percentages sort below higher ones
