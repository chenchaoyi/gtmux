## ADDED Requirements
### Requirement: Mobile composer follows docked keyboard changes
The conversation and HQ input SHALL follow changes in docked iOS keyboard overlap without restarting chrome animations on repeated visible frames.

#### Scenario: Input method changes height
- **WHEN** the keyboard shrinks while editing
- **THEN** the input follows the updated overlap and retains its compact bottom spacing

#### Scenario: Floating or hidden keyboard
- **WHEN** the keyboard no longer occupies the bottom edge
- **THEN** the reader reclaims the unused space and preserves safe-area clearance

### Requirement: Transcript table alignment
Mobile transcript tables SHALL use the same bounded widths across header and data rows.

#### Scenario: Short header and long values
- **WHEN** row text exceeds the width of its heading
- **THEN** the cell wraps within its column and the table remains horizontally scrollable
