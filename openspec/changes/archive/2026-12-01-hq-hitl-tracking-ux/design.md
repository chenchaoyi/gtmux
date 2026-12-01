# Design: HQ Matter Human-in-the-Loop (HITL) Tracking UX

## 1. Go Core Deterministic Projection (`internal/hqworkspace/projection.go`)

### 1.1 `MatterBriefing`
Add an additive `Briefing *MatterBriefing` (`json:"briefing,omitempty"`) field to `MatterProjection`.

`ProjectMatterWithSessions(d Database, m Matter, now int64, live []LiveSession, liveKnown bool) MatterProjection` computes:
- **`LastActivityAt`**: maximum positive timestamp among `m.AssessmentAt`, all messages in `d.Messages` whose canonical matter equals `m.ID`, and all non-`goal-followup` reconciliations for `m.ID`. Only when all three are zero does it fall back to `m.UpdatedAt`. This prevents metadata-only renames or participant unlinks from resetting staleness while still reporting an honest creation/update time for brand-new matters.
- **`IdleSeconds`**: `max(0, now - LastActivityAt)` when `LastActivityAt > 0 && now >= LastActivityAt`, else `0`.
- **Live execution session counts**: match active ongoing execution associations (`RemovedAt == 0 && Role == "execution" && Until == 0`) against `live` using exact `Conversation.Same`. Deduplicate by conversation identity (`agent/home_id/session_id`). Track `ActiveSessionCount`, `WorkingSessionCount` (`status == "working"`), and `WaitingSessionCount` (`status == "waiting"`). If a matter has zero active ongoing execution associations, `LiveSessionsKnown` is `true` with `ActiveSessionCount = 0` without needing roster discovery.
- **`Health` and `Stale`**:
  - `terminal`: `m.State == "completed" || m.State == "closed" || m.MergedInto != ""` (`Stale = false`, `HumanActionNeeded = false`).
  - `needs-input`: `m.State == "needs-input"` and unanswered `m.UserInput != nil && m.UserInput.AnswerID == ""` (`HumanActionNeeded = true`; `Stale = IdleSeconds >= 24*3600`).
  - `held`: `NextResponsibility.State == "held"` (user pause/refusal or unexpired external hold; `Stale = false`, `HumanActionNeeded = false`).
  - `active`: `m.State == "open"` with `WorkingSessionCount > 0 || WaitingSessionCount > 0` (`Stale = false`, `HumanActionNeeded = WaitingSessionCount > 0`).
  - `stale`: `m.State == "open"` (not `held`), `WorkingSessionCount == 0 && WaitingSessionCount == 0`, and either `(LiveSessionsKnown && ActiveSessionCount == 0 && IdleSeconds >= 24*3600)` or `IdleSeconds >= 48*3600` (`Stale = true`, `HumanActionNeeded = true`).
  - `quiet`: all remaining `open` or reply-saved/awaiting-HQ matters (`Stale = false`, `HumanActionNeeded = false`).
- **`Summary` / `SummaryKind` / `SummaryAt`**:
  - Prefer `m.Assessment` (excerpted to 768 runes, `SummaryKind = "assessment"`, `SummaryAt = m.AssessmentAt` — left 0 if unset, never fabricated).
  - Fallback to latest HQ message (`Speaker == "hq" && validKind(Kind)`) for canonical `m.ID` (`SummaryKind = msg.Kind`, `SummaryAt = msg.At`).
  - Otherwise `SummaryKind = "empty"`.
- **`NextStep`**:
  - Unanswered `m.UserInput.Prompt` when `m.State == "needs-input"`.
  - Otherwise `m.Responsibility.Hold.Condition` (if held) or `m.Responsibility.Action` (if present).

Existing `ProjectMatter(d, m, now)` delegates to `ProjectMatterWithSessions(d, m, now, nil, false)`.

In `internal/app/hqworkspace_reads.go`:
- `workspaceDetail` checks whether the selected matter has ongoing execution associations; if so, it matches them against `workspaceCandidates()` and passes `liveKnown = true` into `ProjectMatterWithSessions`. Otherwise it passes `liveKnown = true` with an empty slice without running roster discovery.
- `workspaceStoredSnapshot` / `list --overview --stored` remains strictly discovery-free (uses `ProjectMatter` with `liveKnown = false`).

### 1.2 Timeline Decision Resolution (`AnnotateMessageDecisions`)
`AnnotateMessageDecisions(d Database, matterID string) map[string]DecisionMeta` evaluates every message in `d.Messages` resolving to canonical `matterID` where `Speaker == "hq" && (Kind == "decision" || UserInput != nil)`:
- **`active`**: `m.State == "needs-input" && m.UserInput != nil && m.UserInput.ID == msg.ID && m.UserInput.AnswerID == ""`.
- **`answered`**: `m.UserInput != nil && m.UserInput.ID == msg.ID && m.UserInput.AnswerID != ""` OR any non-cancelled user message in `d.Messages` has `ReplyTo == msg.ID`. Sets `ResolvedBy` and `ResolvedAt` from that user reply.
- **`withdrawn`**: Not active and no non-cancelled user reply, AND an HQ message in `d.Messages` has `ReplyTo == msg.ID` (written by `ClearInput`). Sets `ResolvedBy` and `ResolvedAt` from that HQ message.
- **`superseded`**: Any other historical decision message that is no longer active (e.g., closed/completed matter or legacy replaced prompt).

`workspaceMessage` carries additive `decision_status`, `resolved_by`, and `resolved_at`. Clients also implement a deterministic fallback when talking to older servers that omit `decision_status`.

## 2. Human-Oriented HQ Playbook (v71)

Update `internal/hq/playbook/{en,zh}/workspace.md` (and concise reporting pointer in `entry.md`):
- Require `assessment` and human-facing matter `report` bodies to follow:
  1. Goal & current verdict in plain language,
  2. Current progress and concrete blockers/risks,
  3. Explicit statement of whether user intervention is needed right now.
- Require internal audit identifiers (`UserPromptSubmit`, `SID`, `relay:...`, `events:...`, raw revision numbers) to be placed in structured citation fields or a compact trailing `Refs:` / `参考：` line instead of opening sentences.
- Bump `hqPlaybookVersion` to `71` and record the exact fingerprint in `internal/hq/hq.go`.

## 3. Client Surfaces

### 3.1 macOS (`macapp/Sources/GtmuxBar/`)
- Decode additive `projection` (`HQMatterProjection`, `HQMatterBriefing`, `HQGoalStatus`) on `HQWorkspaceDetail` and `decisionStatus` / `resolvedBy` / `resolvedAt` on `HQWorkspaceMessage`.
- Introduce `HQMatterBriefingCard.swift` (pure presentation helpers + SwiftUI view):
  - Compact status & health strip: state label + staleness / active session count + relative last-activity age, styled amber when `stale` (`Theme.Status.errored` / amber tint), red when `needs-input`, cyan when `active`, neutral when `quiet`/`held`/`terminal`.
  - Plain-language summary (`assessment` or latest report excerpt, cleanly bounded without duplicating the full raw conversation dump) + next step + explicit human-action indicator (`Action needed` / `需要你关注` vs `No action needed` / `暂无需你介入`).
  - Explicit **HITL Action Bar** directly below the briefing card:
    - When `state == "open"` or `"needs-input"`:
      - `Check latest status` / `核查最新进度`: sends a dedicated scoped status-check request to HQ (`store.requestStatusCheck(for: matter)`) with its own idempotency ID without touching or overwriting `store.draft`.
      - `Add guidance` / `补充指示`: focuses the composer (`store.focusComposerForGuidance()`) without clobbering existing draft text.
      - `Mark completed` / `标记完成` and `Close matter` / `结束事项`: open confirmation dialogs naming the matter before calling `op: "update"`.
    - When `state == "completed"` or `"closed"`:
      - `Continue following` / `继续跟进` directly on the action bar.
  - Keep `HQHumanInputCard` prominently highlighted at the top whenever `matter.state == "needs-input"`.
- Timeline denoising (`HQWorkspaceConversation.swift`):
  - Historical decision messages (`decisionStatus` in `withdrawn`, `answered`, `superseded`) display a clear pill badge (`Withdrawn` / `已撤回`, `Answered` / `已答复`, `Resolved` / `已处理`), muted visual styling, and default-collapsed body with an explicit `Show old decision` / `展开旧选择` toggle while keeping Copy full text available on expand.

### 3.2 Phone & iPad (`mobileapp/src/`)
- Extend `api/hqWorkspace.ts` with optional `projection.briefing` and message `decision_status` / `resolved_by` / `resolved_at` / `reply_to`.
- Add pure HITL formatting helpers in `hqWorkspaceModel.ts` (`briefingStatusLine`, `resolveDecisionStatus`, `statusCheckPrompt`, `guidancePrompt`, `stateChangePrompt`).
- Update `HQMatterSheet.tsx`:
  - Show the Situation Briefing Card directly under the title (with amber stale highlight when `stale`, active session count, relative update age, plain summary, and human-action badge) instead of hiding `assessment` behind a collapsed toggle.
  - Show the explicit HITL Action Bar right below the briefing card: `Check latest status` / `核查最新进度` and `Add guidance` / `补充指示` prefill the HQ console with scoped context; for open/needs-input matters, `Mark completed` / `Close matter` show an explicit `Alert` confirmation before prefilling the closure instruction to HQ (preserving the read-only HTTP workspace contract).
  - Visually de-emphasize and collapse withdrawn/answered/superseded decision messages in the timeline with explicit badges and an expand toggle.

### 3.3 Web (`internal/server/web/`)
- Create `internal/server/web/hq-matter.js` (loaded via `index.html`, pure formatting + dialog renderer, unit-tested via `node --test internal/server/web/hq-matter.test.cjs`).
- Wire an owner-only (`SHARE.all`) `Matters` / `事项` button in the HQ roster section (`tree-hq` and narrow radar HQ section) in `app.js`. Guests never see the button and `/api/hq/workspace` continues returning 403.
- The dialog lists matters from `GET /api/hq/workspace` and opens Matter Detail via `GET /api/hq/workspace?matter=ID`, rendering:
  - The same Situation Briefing Card (health/staleness badge, active session count, relative age, summary, next step, human-action signal),
  - Pending `user_input` decision card (choices prefill HQ composer if owner can type into the HQ pane; never auto-submit),
  - Read-only HITL Action Bar (`Check latest status`, `Add guidance`, and confirmed `Ask HQ to complete` / `Ask HQ to close` prefilling HQ composer),
  - Denoised timeline with withdrawn/answered/superseded decision badges and collapsed details.
