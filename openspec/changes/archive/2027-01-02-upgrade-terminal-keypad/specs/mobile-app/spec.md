## ADDED Requirements

### Requirement: Recognizable mobile keycaps and visible delivery
The phone and iPad Keys panel SHALL display labeled vector symbols for modifiers and common shortcuts, with exact chords and localized shortcut purposes. It SHALL keep the target, combination preview and delivery feedback outside the scrolling key grid. A touch cue SHALL acknowledge the tap only. Only a confirmed send SHALL show a transient success, renewed on repeated sends. Unknown outcomes SHALL retain recovery controls until resolved.

#### Scenario: Send a chord from a long grid
- **WHEN** a user selects modifiers and taps an enabled character
- **THEN** the preview becomes the actual in-flight chord and reflects its outcome without scrolling
- **AND** a successful result confirms sending to the terminal without implying execution

#### Scenario: Missing or expired acknowledgement
- **WHEN** an acknowledgement is lost or the input context has expired
- **THEN** the actual key and the appropriate warning remain visible
- **AND** no unrelated prior key is presented as the attempted send or replayed automatically

#### Scenario: Limited viewport
- **WHEN** space is limited by rotation, split view or larger text
- **THEN** the close control and feedback remain reachable while controls can scroll without shrinking tap targets
