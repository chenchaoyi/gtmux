# Change: Human-friendly Knowledge Base reading, simplified standing-rule dialog, and governance UX

## Why

Long-lived knowledge entries accumulate chronological incident logs (`2026-09-28 ...`, `出处：...`, `2026-10-10 新增...`) that bury the reusable rule (`通用判据：...` / `Rule: ...`) inside walls of text. Meanwhile, the promote modal shows contradictory copy ("save first, write later" above a checked "write immediately" box), mixes product feedback (`everyone`) into standing-rule scopes, blocks submission with a required reason box, and on macOS hides Retire inside the collapsed Info inspector while omitting a 1-click "Ask HQ to refine" action and list-row previews.

## What Changes

- Add an exact-slice, zero-hallucination structured reader (`KBReadingSections` / `splitKnowledgeReading` / `knowledgeReadingStructured`) across macOS, Web, and Mobile/iPad that surfaces explicit takeaway/rule paragraphs in a calm top Takeaways card and folds trailing evidence/history sections (headings and dated/provenance tails) into a collapsed-by-default disclosure while preserving code-fence, reference-link, and HTML-comment guards.
- Redesign the standing-rule promotion dialog across macOS, Web, and Mobile/iPad into 3 scannable scope cards (`hq`, `machine`, `repo`) with 1-step immediate application for non-sensitive entries (no contradictory copy/checkbox), optional notes that supply clean default audit reasons to preserve the strict Go CLI/API contract, and a separate secondary overflow action for "Send feedback to gtmux…" (`everyone`).
- Surface first-class human governance actions (Retire, Ask HQ to refine, Send feedback to gtmux…) cleanly in macOS entry toolbar overflow menu, add 1-line readable list previews (masking sensitive entries), and align the refine prompt across Web and Mobile.
- Update HQ Playbook (`internal/hq/playbook/{en,zh}/maintenance.md`, bumping `hqPlaybookVersion` and fingerprint) and `internal/knowledge/seeds.go` to guide HQ to author concise 2-part entries (top 2–3 rule bullets + `## Evidence & history` / `## 证据与历史` capped to ≤3 citations) and proactively flag obsolete pitfalls for retirement.

## Surfaces

- terminal: HQ playbook authoring rules (`internal/hq/playbook/{en,zh}/maintenance.md`, `hqPlaybookVersion`), `internal/knowledge/seeds.go`, and strict Go CLI/API audit reason contract preserved unchanged.
- menubar: macOS HQ Knowledge reading canvas (Takeaways card + collapsed Evidence & history), 1-line list previews, redesigned 3-card standing-rule sheet with optional notes, toolbar overflow menu with Retire / Ask HQ to refine / Send feedback to gtmux.
- Web: HQ Knowledge workspace structured reading canvas (`<details>` evidence collapse + Takeaway card), 3-card standing-rule form with optional notes and separated product feedback action, aligned Ask HQ to refine prompt.
- phone: Mobile KnowledgeEntryReader structured Takeaways card + collapsed Evidence & history disclosure, simplified ActBar standing-rule scope cards with optional notes and separated product feedback action.
- iPad: Regular split-view KnowledgeSheet inherits the same structured reader, simplified 3-card standing-rule picker, optional notes, and separated product feedback flow.
