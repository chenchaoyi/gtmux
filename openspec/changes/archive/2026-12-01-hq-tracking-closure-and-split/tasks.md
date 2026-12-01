# Tasks: HQ Tracking Closure Discipline and On-Hold Grouping

- [x] Seal and commit test design `docs/test/designs/hq-tracking-closure-and-split-20261201.json` (`HCS-001`..`HCS-005`) before creating or editing test files.
- [x] Implement `internal/hqworkspace` `GoalHold` `since`/`extensions` tracking, `closure_audit` verdict, and `overview.on_hold` separation.
- [x] Bump HQ playbook to v73 (`en` + `zh` `workspace.md` + fingerprint) with delivery-closure, superseded-release closure, and external-hold cap rules.
- [x] Update macOS, Mobile, and Web workspace views to split active `Following` from default-collapsed `On hold` (`等待与暂缓`) with distinct hold status labels.
- [x] Add unit tests (`HCS-001`..`HCS-005`), map selectors in `docs/test/implementations.json`, refresh catalogue, archive OpenSpec, and verify all gates.
