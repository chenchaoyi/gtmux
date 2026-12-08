## ADDED Requirements

### Requirement: Cross-surface topic icons, tinted pills, and custom slug parity
macOS, Web, and Mobile/iPad knowledge views MUST assign each built-in topic and custom fallback a distinct icon and low-saturation tint outside DESIGN §9 status colors. Topic navigation and headers MUST prefix each topic with its icon, entry rows in mixed views MUST render an icon+label topic pill (hidden when filtered to a single topic), and macOS MUST humanize custom topic slugs identically to Web and Mobile.

#### Scenario: Topic pills show in mixed views and hide in single-topic views
- **WHEN** an operator browses All knowledge, Standing rules, Inbox, Vault, or Search on macOS, Web, or Mobile/iPad
- **THEN** topic navigation/headers display each topic's icon, entry rows show a compact icon+label topic pill, and `agent-reliability` displays as `Agent reliability` across all three surfaces
- **AND WHEN** the operator filters the list to a single specific topic
- **THEN** the redundant per-row topic pill is hidden

### Requirement: Standing rules naming and top explanation banner across surfaces
macOS, Web, and Mobile/iPad knowledge views MUST label the rules filter "Standing rules" (EN) / "常驻规则" (ZH) and display a concise top explanation banner when selected, clarifying that standing rules are promoted into HQ or local agent instruction files while all other knowledge stays in the library for HQ to look up on demand.

#### Scenario: Standing rules view explains promoted rules versus on-demand entries
- **WHEN** an operator selects `Standing rules` / `常驻规则` on macOS, Web, or Mobile/iPad
- **THEN** a top explanation banner clarifies that standing rules load automatically in new sessions while other knowledge stays in the library for on-demand lookup
