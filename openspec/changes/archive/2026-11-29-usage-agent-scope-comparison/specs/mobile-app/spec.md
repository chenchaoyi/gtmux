## ADDED Requirements

### Requirement: Selectable agent scope, tailored limit cards, and comparative usage analysis

`UsageSheet` on phone and iPad SHALL let users filter and persist which agents are shown, render tailored limit cards (quota windows with headroom and reset pace, exact balances, and session context capacity), and present a comparative analysis view with share bars, lens switching, and factual insights.

#### Scenario: Selecting agents scopes limits, charts, comparison, and sessions

- **WHEN** the user toggles visible agents or selects agent filter chips in `UsageSheet`
- **THEN** limits, output charts, comparative rows, and sessions update to the chosen agents and persist visibility preferences locally

#### Scenario: Heterogeneous limits and comparative insights stay factual

- **WHEN** `UsageSheet` renders agents with quota windows, wallet balances, and context-only telemetry
- **THEN** each agent displays its native limit unit and reset/pace context without inventing prices or quota percentages, alongside comparative share and pace insights
