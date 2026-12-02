# Tasks

- [x] Create OpenSpec change `hq-terminal-recovery` and seal test design (`docs/test/designs/hq-terminal-recovery.json`)
- [ ] Add inline bracketed choice prompt parsing in `internal/prompt/prompt.go` and tests
- [ ] Fix historical prompt false-positive draft detection and `ReachWaiting` in `internal/dispatch/{region.go,deliver.go}`, `internal/app/doctor.go`, and `internal/hq/slowtick.go`
- [ ] Support digit `0` in `mobileapp/src/ui/terminalKeys.ts` and `internal/server/web/terminal-keys.js`
- [ ] Add `LiveTerminalModal.tsx`, wire `SessionInteractionCard`, `SessionToolsMenu` Terminal action, and `SendFailedBar` `onViewTerminal` across `HQScreen` and `DetailScreen`
- [ ] Run Go, Web, Mobile, and design conformance gates and archive OpenSpec change
