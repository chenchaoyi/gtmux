# Tasks: artifact-cache-and-doctor

- [x] 1. Seal reviewed test design in `docs/test/designs/artifact-cache-and-doctor.json` and commit prior to test changes.
- [x] 2. Raise `internal/artifact` capacity to 512 MiB / 512 files, record `Automatic` on `Linked` snapshots, implement automatic on-write cache eviction without false `.revocations`, and add `Inspect` + `Prune`.
- [x] 3. Add `gtmux artifact prune [--json]`, classify `artifacts/` as runtime working data in `doctor_storage.go`, add `rowArtifacts()` in `doctor.go`, and wire `stepArtifactPrune` in `doctorfix.go`.
- [x] 4. Return HTTP `507` (`document_storage_full`) on `artifact.ErrLimit` in `internal/server/artifacts.go`, and map `507` / `storage_full` across Web (`references.ts` -> `documents.js`, `app.js`), iOS (`DocumentTransport.swift`, `DocumentStatusView.swift`), and Android (`DocumentTransport.kt`, `DocumentActivity.kt`).
- [x] 5. Update `api/contract.md`, `docs/design/conversation-documents.{md,zh.md}`, implement reviewed unit tests + `implementations.json`, stamp `v1.0.232` release metadata, archive OpenSpec change, and pass all gates.
