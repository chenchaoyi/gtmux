## MODIFIED Requirements

### Requirement: Touch-friendly Commands and Skills palette with multi-skill chips
The mobile, iPad, and Web session composers SHALL provide a Commands and Skills picker triggered by a `/` button or leading `/` and `$` input, confirming destructive commands such as `/exit` and attaching chosen skills as removable chips. Typing a single-token `/<query>` or `$<query>` without whitespace SHALL open an inline filtered autocomplete popover directly above the input with a footer link to the full palette.

#### Scenario: Selecting a skill attaches a removable chip without premature send
- **WHEN** a user selects one or more skills from the palette or inline autocomplete popover
- **THEN** each skill appears as a removable chip above the composer and the triggering `/query` or `$query` text is cleared so the user can enter task text and submit them together via `POST /api/command`

#### Scenario: Terminal mode sends slash inputs in terminal mode
- **WHEN** a user submits input while viewing the Live/Terminal tab
- **THEN** the client includes `mode: "terminal"` so single-line slash commands execute as terminal commands

#### Scenario: Long skill and command descriptions expand in place before selection
- **WHEN** a skill or custom command in the Mobile, iPad, or Web palette has a multi-line description exceeding the collapsed preview
- **THEN** the item provides an inline expand/collapse toggle that reveals the full description without selecting the item or closing the palette

#### Scenario: Typing a slash or dollar query filters candidates inline and applies with keyboard or tap
- **WHEN** a user types `/`, `/com`, `$`, or `$open` as a single token in the Web, iPhone, or iPad composer
- **THEN** matching commands and skills (for `/`) or skills (for `$`) appear in an inline popover directly above the input, loading the pane catalog on demand if uncached
- **AND** on Web, `ArrowUp`/`ArrowDown`, `Tab`/`Enter`, and `Escape` navigate, apply, and dismiss the popover, while typing whitespace or having zero catalog matches allows normal submission without interference
- **AND** selecting a destructive command (`requires_confirm`) still requires explicit confirmation before execution, and the footer action opens the full palette pre-filled with the current query
