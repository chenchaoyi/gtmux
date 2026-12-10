## ADDED Requirements

### Requirement: macOS HQ Workspace presents Situation Board as a first-class interactive briefing
The macOS menu-bar app SHALL expose Situation Board (`"Situation Board"` / `"态势板"`) directly in the HQ Workspace sidebar and render an interactive executive briefing (KPI strip, freshness bar, search/filter, lifted Decisions, clickable live pane cards with `focus(_ pane:)`, chronological handoff timeline with stable fold IDs, collapsible standing context, and Raw toggle) within a bounded centered reading column (`<= 920pt`).

#### Scenario: Opening Situation Board on macOS shows live posture immediately and preserves fold state across polls
- **WHEN** the user selects Situation Board from the macOS HQ Workspace sidebar
- **THEN** pending decisions are lifted at the top, active/attention panes render as full-row clickable status cards that focus the target pane on click, search filters panes and handoffs in place, and periodic 20-second polls preserve the user's expanded/collapsed section state using content-derived IDs rather than positional indices

#### Scenario: macOS Markdown renderer handles strikethrough and line breaks cleanly
- **WHEN** board prose or table cells contain `~~strikethrough~~` or `<br>` tags
- **THEN** `Markdown.swift` renders strikethrough styling and line breaks rather than leaking literal syntax tokens
