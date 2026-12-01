# Tasks: Turn Error Surfacing, Notifications, and HQ Transient Retry

- [ ] Seal and commit test design `docs/test/designs/turn-error-surfacing-and-retry-20261201.json` (`TER-001`..`TER-006`) before creating or editing test files.
- [ ] Implement Core `TurnErrorPath`, `StopFailure` error-text persistence and burst-gated desktop `attention` notification, radar `turn-outcome == "error"` propagation to `Errored` / `ErrorText`, and server `kind: "error"` SSE/push alerts.
- [ ] Bump HQ playbook to v72 (`en` + `zh`) with bounded single auto-retry guidance for transient network/API crashes.
- [ ] Implement Mobile `ChatView` and Web Focused/Tile Chat trailing error cards with Retry and View Terminal actions.
- [ ] Add unit tests (`TER-001`..`TER-006`), map selectors in `docs/test/implementations.json`, refresh catalogue, archive OpenSpec, and verify all gates.
