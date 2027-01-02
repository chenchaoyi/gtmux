## MODIFIED Requirements

### Requirement: Structured transcript activity

Phone, iPad and Web SHALL display each transcript tool-step segment as a neutral disclosure with an activity heading and total call count. Expanded groups SHALL preserve call order and bounded argument summaries. App, browser and Trace SHALL use common recorded semantic operation labels rather than transport names when those operations are known; details SHALL retain the actual method, arguments and status. Unknown or mixed commands SHALL NOT be split into invented Read/Search calls. Complete bounded argv previews MAY be formatted without evaluating scripts. Web MAY retain its existing tool-count summary and wrapping argument previews.

#### Scenario: Read a group in a native session
- **WHEN** a reader opens tool steps on a phone or iPad
- **THEN** Phone/iPad SHALL use an unboxed grey summary and compact rows with distinct neutral semantic icons for known actions, with a generic icon for unknown tools. Only rows with additional recorded input, directory or a partial-detail notice SHALL offer detail expansion; empty inspectors SHALL be omitted. Details SHALL retain the recorded tool name, one selected original input and its recorded directory. Native code SHALL wrap within its viewport and share bounded syntax highlighting with Trace Preview and Markdown code fences. Long input SHALL offer a dedicated wrapping reader without horizontal drag controls or explanatory information actions; its selected source SHALL remain stable while underlying activity updates. Copy SHALL preserve the complete recorded input. Partial input and summary-only older cores SHALL retain concise provenance markers. Whole-group collapse SHALL remove row/detail content.

#### Scenario: Render a Codex group
- **WHEN** a session records Codex tool calls
- **THEN** Codex summaries SHALL prefer non-empty string `title`, then `description`, before existing command/path fallbacks, retaining the existing 80-rune limit. Surfaces SHALL render summaries as plain text and SHALL NOT infer per-call success, completion, duration or output from the existence of a call. Phone/iPad live and historical groups SHALL start folded until the reader opens them, and explicit reader choices SHALL survive updates and dropped older turns.

#### Scenario: Repeated browser calls

- **WHEN** a segment records six `js` calls with descriptions and one `wait`
- **THEN** its group counts seven calls, summarizes the repeated tools, and shows the recorded descriptions when expanded
- **AND** no call is labelled successful from its presence in the log

#### Scenario: An older core provides only tool names

- **WHEN** steps have no argument summaries
- **THEN** their ordered tool identities remain readable and the group can still be folded

#### Scenario: Inspect a long command on phone or iPad

- **WHEN** a reader expands a recorded command row
- **THEN** its original line breaks and argument text are selectable, syntax-colored and wrapped within the viewport, with the actual tool name and any recorded directory
- **AND** folding the row or whole group removes the detail, while appended calls do not override the reader's group choice
- **AND** a limited input is labelled partial, an old-core preview is labelled summary-only, and no result or duration is invented

## ADDED Requirements

### Requirement: Interactive session back
Native navigation SHALL retain edge-back. Only session detail on supported iOS 26+ native stacks MAY use interactive content pop, with priority for horizontal scroll controls and the image editor lock. Compact inline edge navigation SHALL reveal the list progressively during the drag, preserve reader state on cancellation and ignore stale completions.

#### Scenario: Return from a compact session
- **WHEN** a user swipes back from Chat or Terminal and reverses before release
- **THEN** the reader follows the gesture and stays open with its draft
- **AND** completing a new swipe reveals the prior screen without a second back
