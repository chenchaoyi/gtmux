# Tasks: Chat Slash-Command Execution Receipts & Display

- [x] Add `Kind` to `transcript.Turn` and parse Claude `<command-name>` + `<local-command-stdout>`/`<local-command-stderr>` in `internal/transcript/claude.go`
- [x] Add `Command` and `Output` to `server.InputReceipt` and implement bounded pane-diff output extraction in `internal/app/serve.go`
- [x] Render `kind: "command"` turns, live command receipts, deduplication, and `tui` live-view handoff in Mobile `ChatView` & `DetailScreen`
- [x] Render `kind: "command"` turns, live command receipts, and `tui` live disclosure handoff in Web `app.js` & `style.css`
- [x] Add unit tests (`CCR-001`..`CCR-004`), verify all gates, and archive OpenSpec change
