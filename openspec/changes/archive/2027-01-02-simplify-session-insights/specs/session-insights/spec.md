## ADDED Requirements

### Requirement: Readable session summaries and optional review
The Insights surfaces SHALL distinguish historical metrics from live alerts using text, spacing and neutral grouping. Review generation SHALL remain opt-in. Visible review metadata SHALL describe the selected scope, sample and masking without implementation identifiers.

#### Scenario: Before review
- **WHEN** an owner opens a populated report without a review
- **THEN** they can scan counts and inspect issues without first generating a review
- **AND** the optional review entry briefly describes local processing

#### Scenario: Generated review
- **WHEN** evidence repeats the displayed metric
- **THEN** it is displayed once per item, retaining any distinct evidence
- **AND** the review keeps its actions, including knowledge capture and discussion with HQ
