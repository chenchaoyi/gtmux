# Design: Knowledge Base Topic Visuals & Standing Rules Clarity

## Visual System & Palette Restraint
Per `docs/design/DESIGN.md` §9, saturated red (`#EF4444`), cyan (`#06B6D4`), green (`#22C55E`), and amber (`#F59E0B`) are reserved strictly for live agent status and errored modifiers. Topic visuals therefore use a cohesive, low-saturation editorial palette with subtle tinted pill fills (~10% light / ~14% dark), hairline borders, and WCAG AA foreground ink:

| Topic | macOS SF Symbol | Web SVG / Mobile `SIcon` | Light Ink | Dark Ink |
|---|---|---|---|---|
| `corrections` | `arrow.uturn.backward.circle` | U-turn arrow in circle (`topicCorrections`) | `#9A3B52` | `#E39DAE` |
| `pitfalls` | `exclamationmark.triangle` | Warning triangle (`topicPitfalls`) | `#8F571C` | `#DFB17A` |
| `workflows` | `list.bullet.rectangle` | Checklist box (`topicWorkflows`) | `#2F5E8E` | `#8BB5DF` |
| `best-practices` | `checkmark.seal` | Checkmark seal (`topicBestPractices`) | `#3B6B52` | `#8BC4A6` |
| `environment` | `desktopcomputer` | Desktop monitor (`topicEnvironment`) | `#6B4E8E` | `#BBA4DC` |
| `accounts` | `key` | Key (`topicAccounts`) | `#496570` | `#97B8C4` |
| Custom fallback | `tag` | Tag (`topicCustom`) | `#565E6B` | `#B0B6C2` |

All macOS `Image(systemName:)` declarations obey DESIGN §16 (`>= 12pt` font size).

## Redundant Pill Suppression
- **Mixed views** (`All knowledge`, `Standing rules`, `Inbox`, `Vault`, `Most used`, global `Search`): each entry row renders its compact `icon + label` topic pill.
- **Single-topic filtered views** (macOS `navigation.selectedTopic != nil`, Web `activeTopic !== ''`, Mobile `listPane.kind === 'topic'` or expanded topic `peek` inside `IndexPane`): the topic pill is omitted on entry rows because the active topic header already establishes the topic.

## Standing Rules Clarity
- View/filter label renamed across all surfaces to **Standing rules** (EN) / **常驻规则** (ZH).
- When the Standing rules view/filter is selected (without a single-topic override), display a concise 1-line explanation banner at the top of the list:
  - EN: `Promoted into HQ or local agent instruction files and loaded automatically in every new session. All other knowledge stays in the library for HQ to look up on demand.`
  - ZH: `已提升并写入 HQ 或本机 Agent 指令文件，每次新会话自动生效；其余知识保留在库中，由 HQ 按需检索参考。`

## Custom Topic Display Parity
`knowledgeTopic(_:_:)` on macOS mirrors Web `knowledgeTopicLabel` and Mobile `formatTopicDisplay`: known built-in topics return localized labels; unknown slugs replace runs of `-`/`_` with a single space, trim outer whitespace, and uppercase the first character (`agent-reliability` → `Agent reliability`). Wire IDs and ledger keys remain untouched.
