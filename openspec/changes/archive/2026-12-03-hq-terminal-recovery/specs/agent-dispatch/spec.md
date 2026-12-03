## ADDED Requirements

### Requirement: Inline Bracketed Prompt Detection and Historical Prompt Exclusion
The prompt parser and dispatch draft guard MUST recognize active bottom-of-screen inline bracketed choice prompts (such as `[1] Good  [2] Fine  [3] Bad  [0] Skip`) as waiting options rather than unsubmitted drafts, and MUST NOT misclassify an already-submitted historical prompt line that has agent turn output below it as an unsubmitted composer draft.

#### Scenario: Inline bracketed survey is detected as waiting options and not as a draft
- **WHEN** a pane displays a previous submitted `> ...` turn, agent output/error lines, and an inline `[1] Good  [2] Fine  [3] Bad  [0] Skip` prompt replacing the composer box
- **THEN** `prompt.WaitingOptions` returns the four choices (`1`, `2`, `3`, `0`)
- **AND** `dispatch.DraftOfColored` does NOT report the historical `> ...` line as an unsubmitted draft
- **AND** `dispatch.Deliver` refuses with `StateRefusedWaiting` (`EvidenceMenuOpen`) instead of `StateRefusedDraft`
- **AND** `dispatch.Reach` reports `ReachWaiting` rather than `ReachDraft`

#### Scenario: Prose citations and dismissed inline prompts do not trigger waiting options
- **WHEN** a pane contains Markdown links or numbered citations in prose, or shows an empty composer prompt below an earlier inline survey
- **THEN** `prompt.WaitingOptions` returns nil
