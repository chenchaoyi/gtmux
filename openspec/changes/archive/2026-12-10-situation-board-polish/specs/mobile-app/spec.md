## ADDED Requirements

### Requirement: Mobile Situation Board presents a live-correlated executive briefing without empty-state flashes
The Mobile Situation Board (`BoardSheet`) SHALL preserve preloaded board data with explicit loading, error, and Retry states, render the structured executive briefing (KPI strip, freshness indicator, WCAG-AA lifted Decisions with inline accept/reply actions, priority-grouped live pane cards, chronological handoff timeline, standing context, and Raw toggle), and filter/auto-expand matching pane cards and handoff entries during search.

#### Scenario: Opening Situation Board from HQ Overview never flashes empty and supports inline decision actions
- **WHEN** the user taps the Situation Board card from HQ Overview on iPhone, iPad, or Android
- **THEN** `BoardSheet` immediately renders the preloaded board (or an explicit loading indicator if uncached, or an error banner with Retry on fetch failure) instead of flashing `"No situation board notes yet"`
- **AND** pending decisions display inline Accept recommendation / Reply actions without truncating text inside a native alert dialog

#### Scenario: Searching inside Mobile Situation Board reveals matching panes and handoffs
- **WHEN** the user enters a search query matching text inside a pane's task/status or a handoff entry
- **THEN** `BoardSheet` filters to matching pane cards and handoff entries and expands matching details so results are immediately visible

#### Scenario: HQ Overview Board card cleanly separates board posture from machine resource alerts
- **WHEN** HQ Overview renders resource cards while the host has an amber or red resource warning
- **THEN** the Situation Board card summarizes board-specific posture (pending decisions, tracked/active fleet, freshness) without embedding unrelated local machine resource alerts inside the board card
