# Tasks: HQ Matter Human-in-the-Loop (HITL) Tracking UX

## 1. Test Design
- [x] Author, self-review, seal, and commit `docs/test/designs/hq-hitl-tracking-ux-20261201.json` before editing any test file.

## 2. Go Core Projection & Playbook
- [x] Add `MatterBriefing`, `LiveSession`, `ProjectMatterWithSessions`, and `AnnotateMessageDecisions` in `internal/hqworkspace/projection.go` (WireSchema stays 1).
- [x] Wire live session matching and decision status annotation into `workspaceDetail` in `internal/app/hqworkspace_reads.go` without affecting discovery-free `--stored` reads.
- [x] Update `internal/hq/playbook/{en,zh}/workspace.md` (and `entry.md` summary line) for HITL human-readable reporting and trailing internal refs; bump `hqPlaybookVersion` to 71 and file fingerprint in `internal/hq/hq.go`.
- [x] Add unit tests in `internal/hqworkspace/briefing_test.go`, `internal/app/hqworkspace_briefing_test.go`, and `internal/hq/workspace_playbook_test.go`.

## 3. macOS Native Workspace
- [x] Extend `HQWorkspaceModels.swift` to decode additive `projection.briefing`, `projection.nextResponsibility`, and message `decisionStatus` / `resolvedBy` / `resolvedAt`.
- [x] Add `HQMatterBriefingCard.swift` (Situation Briefing Card + HITL Action Bar with confirmation dialogs and pure presentation helpers).
- [x] Add draft-preserving `requestStatusCheck(for:)` and `focusComposerForGuidance()` on `HQWorkspaceStore.swift`, and integrate briefing card + action bar into `HQWorkspaceView.swift`.
- [x] Update `HQWorkspaceConversation.swift` to badge, visually de-emphasize, and collapse withdrawn/answered/superseded decision messages by default.
- [x] Add targeted Swift tests in `macapp/Tests/GtmuxBarTests/HQMatterBriefingTests.swift`.

## 4. Mobile (Phone & iPad) & Web Parity
- [x] Extend `mobileapp/src/api/hqWorkspace.ts` and `mobileapp/src/screens/hqWorkspaceModel.ts` with briefing/decision types and pure formatting/prompt helpers.
- [x] Update `mobileapp/src/screens/HQMatterSheet.tsx`, `hqWorkspaceStyles.ts`, and `demoHQWorkspace.ts` with Situation Briefing Card, read-only HITL Action Bar (prefill + closure confirmation), and denoised historical decision timeline.
- [x] Add targeted Mobile tests in `mobileapp/src/screens/HQMatterBriefing.test.tsx`.
- [x] Add `internal/server/web/hq-matter.js`, wire owner-only HQ Matters entry in `app.js` / `index.html` / `style.css`, and add Node tests in `internal/server/web/hq-matter.test.cjs`.

## 5. Documentation, Test Catalogue & Verification
- [x] Update `api/contract.md`, `docs/design/hq-workspace.md` + `.zh.md`, and `docs/design/WEB.md` + `.zh.md`.
- [x] Map test selectors in `docs/test/implementations.json`, refresh via `python3 scripts/test_design.py --refresh`, and run targeted Go, Swift, Jest, Web, and `./scripts/check-design.sh` checks.
