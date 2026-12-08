# Design: Human-friendly Knowledge Base reading, simplified standing-rule dialog, and governance UX

## Structured Reading Splitter (Exact Slices, Zero Hallucination)

Every surface implements the same deterministic splitter over the resolved language body:
1. **Safety guards**: If the source contains Markdown reference link definitions (`^ {0,3}\[[^\]\r\n]+\]:`) or HTML comments (`<!--`), return the full body untouched so Markdown scope never breaks.
2. **Trailing Evidence & History fold**:
   - First scan outside fenced code blocks (` ``` ` / `~~~`) for an explicit history/evidence heading: `历史记录`, `历史`, `证据与历史`, `证据`, `出处`, `History`, `History records`, `History notes`, `Evidence`, `Evidence & history`, `Evidence and history`, `Sources`, `Source` (with optional parenthetical or colon suffix, rejecting ordinary titles like `History API` or `历史记录查询`). If a later peer/higher non-history heading appears, abort folding.
   - If no explicit heading matched, scan paragraphs from the tail backwards (outside code fences). Fold trailing paragraphs that start with provenance labels (`出处：`, `来源：`, `Evidence:`, `Source:`, `Sources:`) or dated incident addenda (`YYYY-MM-DD` followed by `新增`/`补充`/`更新`/`修复`/`记录`/`复发`/`incident`/`update`/`added`/`note` or punctuation `，`, `,`, `：`, `:`), stopping before any takeaway marker or as soon as only one leading paragraph remains. Also peel trailing provenance lines (`出处：`/`来源：`/`Source:`) from the bottom of the final paragraph when preceded by content.
3. **Takeaway / Core rule extraction**:
   - On the remaining current text, scan outside code fences for explicit takeaway/rule paragraphs starting with `通用判据：`, `新增通用判据：`, `核心规则：`, `结论：`, `规则：`, `Rule:`, `Rules:`, `Takeaway:`, `Takeaways:`, `Summary:`, `TL;DR:` (including bold/bullet prefixes) or explicit `## 核心规则` / `## Core rules` / `## Rule` / `## Takeaways` headings.
   - Extract them as exact substrings into `takeaways` when doing so surfaces buried rules out of surrounding prose (multi-paragraph / >240 chars or when remaining prose/history exists), removing them from `body` without losing or rewriting a single character.
   - Mobile retains `knowledgeReading(source)` returning `{lead, body, history}` for backward compatibility with existing invariants and exposes `knowledgeReadingStructured(source)` for the Takeaways card + evidence count UI.

## Standing-Rule Scope Picker & Optional Notes

- Separate the 3 standing-rule scopes (`hq`, `machine`, `repo`) into scannable cards with concise destination copy. Sensitive entries allow only `hq` with a 1-line explanation and keep `carryNow = false` (encrypted vault entries cannot materialize plaintext into `LOCAL.md`).
- Non-sensitive standing rules apply immediately in 1 step (`carryNow = true`) with primary CTA **Apply rule / 应用规则** and a 1-line restart footnote, removing contradictory "save now, write later" copy and checkbox.
- Remove `everyone` from the standing-rule scope cards and offer **Send feedback to gtmux… / 向 gtmux 提改进建议…** as a dedicated secondary action for non-sensitive entries, preserving the existing `audience: "everyone"` prefilled GitHub Issue workflow.
- Replace required reason fields on Promote, Feedback, Retire, Withdraw, and Dismiss with **Note (optional) / 备注（选填）**. Enable the primary confirm button immediately (except `repo` with empty path and `land` with empty `--ref`). When blank, pass a clear default audit reason (`"Applied as standing rule"`, `"Prepared gtmux product feedback"`, `"Retired as no longer applicable"`, `"Withdrawn pending rule"`, `"Dismissed captured note"`) to preserve the strict Go CLI/API non-empty `why` contract.

## macOS Governance Actions & List Previews

- Add a toolbar overflow menu (`ellipsis.circle`) in `HQKnowledgeView` exposing **Ask HQ to refine / 让 HQ 精炼整理**, **Send feedback to gtmux… / 向 gtmux 提改进建议…** (non-sensitive, non-pending), and **Retire… / 标为过时…** (destructive) so governance is never buried inside the collapsed Info inspector.
- Wire **Ask HQ to refine** through `HQWorkspaceStore` (switching to `.conversation` and preparing the refine prompt in the composer without clobbering any existing user draft, matching Web/Mobile behavior).
- Add a 1-line readable preview snippet to macOS list rows (using takeaway-first extraction for normal entries and `"Encrypted on this Mac"` / `"本机加密条目"` for sensitive entries).

## HQ Playbook Authoring Standard

- Add structured authoring guidance to `internal/hq/playbook/{en,zh}/maintenance.md` (and `internal/knowledge/seeds.go`): lead with 2–3 concise rule bullets, place ≤3 dated citations under `## Evidence & history` / `## 证据与历史`, tighten top rules instead of appending mid-body logs on recurrence, and proactively flag fixed-version pitfalls for retirement.
- Bump `hqPlaybookVersion` from 78 to 79 and register the new fingerprint in `internal/hq/hq.go`.
