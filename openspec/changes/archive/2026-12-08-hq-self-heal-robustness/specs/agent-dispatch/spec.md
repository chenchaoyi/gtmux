## ADDED Requirements

### Requirement: Optional CLI feedback surveys are distinguished from actionable waits in reachability

`dispatch.Reach` SHALL return `ReachFeedbackSurvey` (with `ok=false`) when an optional CLI feedback survey replaces the composer, while continuing to return `ReachWaiting` for actionable prompts and `BoxEmpty == false` for both so normal text is never pasted into a survey bar.

#### Scenario: Feedback survey returns ReachFeedbackSurvey and keeps BoxEmpty false

- **WHEN** `dispatch.Reach` inspects an idle agent pane showing `[1] Good  [2] Fine  [3] Bad  [0] Skip`
- **THEN** `Reach` returns `(ReachFeedbackSurvey, false)` and `BoxEmpty` returns `false`
- **AND** a genuine approval or trust menu still returns `(ReachWaiting, false)`
