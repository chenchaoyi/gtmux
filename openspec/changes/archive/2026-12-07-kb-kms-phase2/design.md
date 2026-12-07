# Design: Knowledge Base KMS Phase 2 — Cross-Surface Governance Loop

## Backend Design
1. **Engine wrappers (`internal/knowledge/knowledgeapi.go`)**:
   - `KnowledgeCapture(topic, lesson string) (Candidate, error)`: validates non-empty lesson and topic via `validKnowledgeTopic`, constructs a `Candidate` with `Source: "user"`, and appends through `AppendCandidate` (flock-serialized).
   - `KnowledgePromote(id, audience, repo, why string, carryNow bool) (string, error)`: validates live entry, non-pending status, allowed audience (`hq`, `machine`, `repo`, `everyone`), canonical repo path for `repo`, and enforces the sensitive-entry rule (sensitive entries only allow `hq`). Commits `knowledgeOpPromote`, and when `carryNow && audience != AudienceEveryone`, immediately invokes `carryKnowledge(id, false)` returning the written destination path.
   - `KnowledgeDismiss(key, why string) error`: validates non-empty candidate key and reason, commits `knowledgeOpDismiss` through `commitKnowledgeWithSources`.
   - `KnowledgeConfirm(id string) error`: validates live `StatusHypothesis` entry and commits `knowledgeOpConfirm`.
   - `KnowledgeSync() (SyncReport, error)`: runs `SyncMachine(false)` under the existing lock.
2. **HTTP API (`internal/server`)**:
   - `POST /api/hq/knowledge/capture`: owner-only (`403` for guests), audited under `"knowledge"`, accepts `{topic, lesson}`, returns `200 {ok: true, candidate}`.
   - `POST /api/hq/knowledge/act`: owner-only, extends `knowledgeAct` with additive `audience`, `repo`, `carry_now`, and extends the closed verb list to `land | retire | carry | withdraw | promote | dismiss | sync | confirm`. Preserves backward compatibility with existing `HQKnowledgeAct` dep while adding richer `HQKnowledgeActExt` dep when wired.

## Cross-Surface UI Design
- Follow the calm, monochrome-first aesthetic established in Phase 1 (no rainbow badges or noisy dialogs).
- Every mutation refreshes the knowledge index (and health panel where open) after success and reports truthful server-side refusal copy on error.
- `Promote to rule` uses clear user-facing scope labels (`HQ rules` / `All local agents` / `Project repo` / `Product feedback` and ZH equivalents) and allows 1-step `Apply now` for `hq`, `machine`, and `repo`.
