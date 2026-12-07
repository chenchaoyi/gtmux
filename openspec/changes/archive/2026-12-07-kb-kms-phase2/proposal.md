# Change: Knowledge Base KMS Phase 2 — Cross-Surface Governance Loop

## Why
Phase 1 upgraded Knowledge Base reading, navigation, backlinks, Vault masking, and health visibility across all surfaces. However, users on Web and Mobile still cannot capture a quick lesson, promote an entry into a standing rule, dismiss noisy captured notes, confirm hypotheses, or trigger local agent rule sync without dropping back to the CLI or macOS menubar.

## What Changes
- **Go Knowledge Engine & Owner HTTP API**:
  - Add engine helpers `KnowledgeCapture`, `KnowledgePromote` (supporting 1-step `carryNow` for `hq`/`machine`/`repo` scopes while enforcing sensitive-entry machine boundaries), `KnowledgeDismiss`, `KnowledgeConfirm`, and `KnowledgeSync`.
  - Add owner-only `POST /api/hq/knowledge/capture` (`403` for guests) and extend `POST /api/hq/knowledge/act` with `promote` (plus `audience`, `repo`, `carry_now`), `dismiss`, `sync`, and `confirm`.
- **Web Standalone Knowledge Workspace**:
  - Add `+ Capture` inline form, 1-step `Promote to rule` (with scope picker, optional repo path, and apply-now option), per-candidate `Dismiss`, `Confirm` for hypothesis entries, and `Sync local agents` in Active Rules / Health.
- **macOS Menubar**:
  - Add `+ Capture` popover, 1-step `Promote & apply` option with native folder picker for `Project repo`, per-candidate `Dismiss`, `Confirm`, and `Sync local agents`.
- **Mobile (iPhone & iPad)**:
  - Add `+ Capture` bar, 1-step `Promote to rule` scope picker in the entry reader, per-candidate `Dismiss` in captured notes, `Confirm` on hypothesis entries, and `Sync local agents` in Active Rules.

## Capabilities
### Modified Capabilities
- `hq-knowledge`: Owner-authenticated remote capture, 1-step rule promotion, candidate dismissal, hypothesis confirmation, and local carrier sync across Web, Mobile, and macOS.

## Surfaces
- **Terminal / CLI**: Reuses existing append-only ledger, spool, and carrier sync primitives (`gtmux capture`, `gtmux knowledge promote/land/dismiss/confirm/sync`).
- **macOS Menubar**: Adds quick capture, 1-step promote-and-apply with folder picker for project repos, candidate dismiss, confirm, and sync actions.
- **Phone (iOS / Android)**: Adds calm monochrome `+ Capture` bar, 1-step `Promote to rule`, candidate `Dismiss`, `Confirm`, and `Sync local agents`.
- **iPad**: Same governance actions in split KnowledgeSheet.
- **Web**: Same governance actions in standalone `#kb-workspace`.

## Impact
- `internal/knowledge/knowledgeapi.go`, `internal/server/{server,access,hq}.go`, `internal/app/serve.go`
- `internal/server/web/{hq-hub.js,app.js,style.css}`
- `macapp/Sources/GtmuxBar/{HQKnowledgeActions.swift,HQKnowledgeView.swift,HQResourceStore.swift}`
- `mobileapp/src/{api/client.ts,ui/demoClient.ts,screens/KnowledgeSheet.tsx,screens/KnowledgeEntryReader.tsx,screens/HQScreen.tsx}`
