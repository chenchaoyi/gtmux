## ADDED Requirements

### Requirement: Proposals carry preventable harm tiers and sort high-impact items first
`hqworkspace.Proposal` SHALL support an optional `harm_tier` (`low`, `medium`, `high`) so active proposals sort by preventable harm weight before recency, and UI surfaces highlight `high`-harm proposals calmly without cluttering routine items.

#### Scenario: High-harm proposals rank ahead of newer medium or low proposals
- **WHEN** `OpenProposals` returns active proposals containing `low`, `medium`, and `high` harm tiers
- **THEN** `high`-harm proposals appear ahead of `medium` and `low` proposals regardless of creation timestamp, breaking ties by newest `CreatedAt` then `ID`

#### Scenario: Cross-surface Proposal cards display a calm high-impact badge only for high harm
- **WHEN** Web, Mobile (Phone/iPad), or macOS renders a Proposal card with `harm_tier == "high"`
- **THEN** the card displays a localized `High impact` / `高影响` pill without showing extra harm clutter on `low` or `medium` proposals
