# Tasks

- [ ] Atomic `state.json` write + mutex serialization + `StaleAfter = 300s` in `internal/servermode`
- [ ] Harden `sleepguard.sh` (`staleSeconds = 300`, `bootGraceSeconds = 900`, single `pmset -g ps` + `InternalBattery` filter)
- [ ] Dedicated serve heartbeat loop, 3-sample `StateLapsed` debounce, and `servermode.exit` diagnostic logging in `internal/app`
- [ ] Reorder menu-bar quit alert buttons (`Quit anyway` default) in `macapp/Sources/GtmuxBar/AppDelegate.swift`
- [ ] Add unit tests mapped to sealed test design (`SMR-001`..`SMR-004`) and run all gates
- [ ] Archive OpenSpec change into `openspec/specs/server-mode/spec.md`
