## ADDED Requirements

### Requirement: Touch-friendly Commands and Skills palette with multi-skill chips
The mobile, iPad, and Web session composers SHALL provide a Commands and Skills picker triggered by a `/` button or leading `/` and `$` input, separating Commands and Skills, confirming destructive control commands such as `/exit`, and attaching chosen skills as removable chips above the input field.

#### Scenario: Selecting a skill attaches a removable chip without premature send
- **WHEN** a user selects one or more skills from the palette
- **THEN** each skill appears as a removable chip above the composer so the user can enter task text and submit them together via `POST /api/command`

#### Scenario: Terminal mode sends slash inputs in terminal mode
- **WHEN** a user submits input while viewing the Live/Terminal tab
- **THEN** the client includes `mode: "terminal"` so single-line slash commands execute as terminal commands
