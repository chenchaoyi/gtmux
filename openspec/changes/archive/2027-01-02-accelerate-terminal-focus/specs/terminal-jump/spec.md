## ADDED Requirements

### Requirement: Bounded lookups on pane jumps

The desktop focus command SHALL resolve a pane from one snapshot, verify its selection and avoid a second Ghostty traversal on a literal match.

#### Scenario: Literal title among similar tabs
- **WHEN** a Ghostty session has both an exact title and a similarly named or decorated tab
- **THEN** the literal session wins using the live tab reference

#### Scenario: Selection fails
- **WHEN** the requested pane disappears or its selected identity changes
- **THEN** focus fails without activating a different target or clearing the review flag
