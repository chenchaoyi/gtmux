## ADDED Requirements

### Requirement: Flex-stacked single-pane Web terminal and resilient key uncertainty recovery

The single-pane Web terminal view (`#pane`) SHALL stack `#pinned`, `#term`, `#reply-bar`, `#pane-input`, and `#pane-ro` in a vertical flex layout without fixed header or composer pixel offsets, re-fitting xterm when `#term` resizes. When a legacy or digit key send returns network or 5xx uncertainty while `cap` is null, `terminal-keys.js` SHALL render recovery actions without throwing when `cap` arrives.

#### Scenario: Uncertain legacy key send followed by capability refresh

- **WHEN** a legacy or digit key send returns HTTP 503 while `cap` is null and `cap` subsequently loads
- **THEN** the uncertainty notice renders without throwing a `TypeError`, keeps `"Continue without retry"` interactive, and retains the original key name if retried
