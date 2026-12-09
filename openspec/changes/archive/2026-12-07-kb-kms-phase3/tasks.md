# Tasks: Knowledge Base KMS Phase 3

- [x] 1. Preserve sensitive encryption in `ApplyReview`, add `KnowledgeRevise` (with `ErrRevisionConflict`), `KnowledgeHistory`, and CLI subcommands `revise`/`history` (`KBP3-001`)
- [x] 2. Add owner-only `POST /api/hq/knowledge/revise` (`409` on conflict) and `GET /api/hq/knowledge/history` HTTP endpoints (`KBP3-002`)
- [x] 3. Add in-place Write/Preview Markdown editor and read-only Revision History panel to Web `#kb-workspace` (`KBP3-003`)
- [x] 4. Add native `Edit` sheet (Write/Preview + CAS `--base-revision`) and Revision History inspector section to macOS `HQKnowledgeView` (`KBP3-004`)
- [x] 5. Add in-place CAS Markdown editor and read-only Revision History disclosure to Mobile `KnowledgeEntryReader` / `KnowledgeSheet` (`KBP3-005`)
- [x] 6. Verify all Go, Web, macOS, Mobile, and design gates, refresh test design, and archive `kb-kms-phase3`
