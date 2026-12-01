# Tasks: kb-reading-search-candidates

- [x] Author OpenSpec proposal, design, delta spec, and sealed test design
- [x] Add `KnowledgeBodyMatchIDs` and `CandidateItems` to `internal/knowledge/knowledgeapi.go` and wire `HQKnowledgeBodyMatch` in `internal/server/hq.go` + `internal/app/serve.go`
- [x] Add `hqKnowledgeSearch` and `candidate_items` decoding in `mobileapp/src/api/client.ts`
- [x] Implement P0 + P1 + P2 upgrades in `knowledgePresentation.ts`, `knowledgeModel.ts`, `KnowledgeSheet.tsx`, `KnowledgeEntryReader.tsx`, and `HQScreen.tsx`
- [x] Add L1 tests (`KBU-001` Go server/knowledge body search & candidates, `KBU-002` Mobile P0/P1 list/sort/filter/search, `KBU-003` Mobile P2 candidates drawer, language toggle & Ask HQ revise)
- [x] Validate OpenSpec, archive change, run all Go + Mobile + design gates, and open PR
