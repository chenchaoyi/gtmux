## ADDED Requirements

### Requirement: Durable history across cleanup and compression
Insights SHALL retain valid summaries on confirmed source deletion, identify unavailable originals, and count each agent and session identity once across reports, lists and review samples. It SHALL stream Codex zstd rollouts in both session trees, reuse unchanged watermarks and read DSH committed frames.

#### Scenario: A rollout moves to compressed storage
- **WHEN** a JSONL disappears and a zstd copy with the same native session ID arrives in a different path
- **THEN** the live copy replaces the missing source in the report and a subsequent unchanged pass reads zero rollout bytes

#### Scenario: Only the summary survives
- **WHEN** the original is missing at upgrade or after a sync
- **THEN** the summary still contributes within its time window, the session shows that its original is missing and review does not open it

### Requirement: Evidence for human and tool metrics
Insights SHALL exclude automatic traffic and built-in controls from human workflow signals, group linked worktrees by repository, count at most one failure per matched call and base review comparisons on observed sample sizes.

#### Scenario: Interleaved outcomes
- **WHEN** different tools run together and results arrive with IDs or in a native ordered batch
- **THEN** only the matching tool receives the outcome, a success breaks its streak, and duplicate or unmatched results cannot create errors

#### Scenario: Automated follow-up
- **WHEN** a relay wake follows an assistant reply
- **THEN** it adds no human prompts, corrections or heatmap activity and review avoids claims about faster resolution
