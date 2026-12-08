# Proposal: Knowledge Base Topic Visuals & Standing Rules Clarity

## Why
Scanning the Knowledge Base list across macOS, Web, and Mobile/iPad currently suffers from three visual and conceptual clarity issues:
1. **Plain-text topic metadata lacks scannability**: Entries across mixed views (All knowledge, Standing rules, Inbox, Vault, Search) render their topic as unstyled grey text, and topic navigation lists have no visual glyphs—making it slow to distinguish pitfalls, corrections, workflows, working principles, computer environment, accounts, and custom topics at a glance.
2. **"Active rules" count causes confusion**: Showing a subset (e.g., 36 of 367) under "Active rules" / "生效中规则" / "生效规则" makes users wonder why the remaining knowledge entries are "inactive". These entries are specifically **standing rules** promoted into HQ or local agent instruction files, while all other knowledge stays searchable in the library on demand.
3. **Custom topic display mismatch on macOS**: Mobile (`formatTopicDisplay`) and Web (`knowledgeTopicLabel`) humanize unmapped kebab/snake custom topic slugs (`agent-reliability` → `Agent reliability`), while macOS (`knowledgeTopic`) still displays raw slugs.

## What Changes
- **Topic icons & subtle tinted pills (macOS, Web, Mobile/iPad)**: Map every built-in topic (`corrections`, `pitfalls`, `workflows`, `best-practices`, `environment`, `accounts`) and custom fallback (`tag`) to a distinct icon and low-saturation, high-contrast tint that never collides with DESIGN §9 agent status colors (`#EF4444`, `#06B6D4`, `#22C55E`, `#F59E0B`). Prefix topic navigation rows/headers with each topic's icon, render a compact icon + label pill on per-entry rows in mixed views, and hide the redundant topic pill when already filtered to a single topic.
- **Standing rules naming & explanation banner (macOS, Web, Mobile/iPad)**: Rename "Active rules" / "生效中规则" / "生效规则" consistently to **"Standing rules" / "常驻规则"**, and display a concise 1-line explanation banner at the top of the Standing rules view explaining that standing rules are promoted into HQ/local agent instruction files while all other knowledge stays in the library for HQ to look up on demand.
- **macOS custom topic display parity**: Update `knowledgeTopic(_:_:)` on macOS to humanize unmapped kebab/snake topic slugs identically to Web and Mobile (`agent-reliability` → `Agent reliability`).

## Surfaces
- **terminal**: Not applicable (CLI ledger keys, topic slugs, and `--json` output stay unchanged; presentation-only UI polish).
- **menubar**: macOS `HQKnowledgeView`, `KnowledgePresentation`, and `KBCandidateViews` add SF Symbol topic icons (`>= 12pt`), subtle tinted `KBTopicBadge` pills (hidden when filtered to a single topic), humanized custom topic names, "Standing rules" / "常驻规则" naming, and the Standing rules explanation banner.
- **phone**: Mobile `KnowledgeSheet`, `KnowledgeEntryReader`, `knowledgePresentation.ts`, and `SettingsIcons.tsx` add vector topic icons (`SIcon`), per-row tinted `TopicPill` badges (hidden inside single-topic view/peek), "Standing rules" / "常驻规则" filter chip, and the Standing rules explanation banner.
- **iPad**: Inherits all Mobile `KnowledgeSheet` and `KnowledgeEntryReader` topic icons, per-row topic pills, single-topic pill suppression, and Standing rules clarity in split view.
- **Web**: `hq-hub.js` and `style.css` add crisp inline SVG topic icons in the nav rail and topic chips, tinted `.kb-topic-pill` badges on entry rows (hidden when filtered to a single topic), "Standing rules" / "常驻规则" naming, and the `.kb-ws-rules-banner` explanation banner.
