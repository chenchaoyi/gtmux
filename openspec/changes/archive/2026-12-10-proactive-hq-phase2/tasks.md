# Tasks: Proactive HQ Phase 2

- [x] Author OpenSpec proposal, design, delta specs, and tasks (`openspec validate proactive-hq-phase2 --strict`)
- [x] Seal test design `docs/test/designs/proactive-hq-phase2.json` before test code
- [x] Implement CGO-free Presence/Flow/Breakpoint estimator (`internal/hq/presence*.go`) and wire into `SlowTickEval`
- [x] Implement Repo/Branch single-flight action lease (`internal/hq/actionlock.go`) and integrate with `CheckCommanderYield`
- [x] Implement `Proposal` store (`internal/hqworkspace/proposals.go`), `knowledge.RecordPreference`, `advice` feedback loop, CLI (`gtmux hq proposals`), and HTTP API (`/api/hq/proposals`, `/api/hq/proposals/act`)
- [x] Implement `gtmux hq notify`, `POST /api/hq/notify`, `PushManager.PushHQHighlight`, quiet/presence/rate/dedup gates, and Mobile `hq-highlight` tap routing
- [x] Implement Proposals Tray UI across Web (`hq-hub.js`, `app.js`, `style.css`), Mobile (`HQOverview.tsx`, `HQScreen.tsx`), and macOS (`HQWorkspaceOverview.swift`, `HQWorkspaceStore.swift`, `HQWorkspaceClient.swift`)
- [x] Update HQ Playbook to v81 (`en` + `zh`), CLI docs (`docs/cli.{md,zh.md}`), and `docs/design/PROACTIVE-HQ.{md,zh.md}`
- [x] Implement unit tests + `PBT-025` property tests, update `docs/test/PBT.{md,zh.md}` and `implementations.json`, refresh catalogue, and archive OpenSpec change
