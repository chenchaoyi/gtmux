# Tasks: Knowledge Base KMS Phase 2 — Cross-Surface Governance Loop

- [ ] Add `KnowledgeCapture`, `KnowledgePromote`, `KnowledgeDismiss`, `KnowledgeConfirm`, and `KnowledgeSync` in `internal/knowledge/knowledgeapi.go`
- [ ] Wire owner-only `POST /api/hq/knowledge/capture` and extended `POST /api/hq/knowledge/act` ops in `internal/server` and `internal/app/serve.go`
- [ ] Add capture, 1-step promote, candidate dismiss, confirm, and sync controls in Web standalone workspace (`hq-hub.js`, `app.js`, `style.css`)
- [ ] Add capture, 1-step promote & apply (with repo folder picker), candidate dismiss, confirm, and sync in macOS (`HQKnowledgeActions.swift`, `HQKnowledgeView.swift`, `HQResourceStore.swift`)
- [ ] Add capture bar, 1-step promote, candidate dismiss, confirm, and sync in Mobile (`client.ts`, `KnowledgeSheet.tsx`, `KnowledgeEntryReader.tsx`, `HQScreen.tsx`)
- [ ] Add unit tests (`KBP2-001`..`KBP2-005`), verify all gates, and archive OpenSpec change
