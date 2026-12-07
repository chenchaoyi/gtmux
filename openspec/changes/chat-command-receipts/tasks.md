# Tasks: Chat Slash-Command Execution Receipts & Display

- [ ] Add `Kind` to `transcript.Turn` and parse Claude `<command-name>` + `<local-command-stdout>`/`<local-command-stderr>` in `internal/transcript/claude.go`
- [ ] Add `Command` and `Output` to `server.InputReceipt` and implement bounded pane-diff output extraction in `internal/app/serve.go`
- [ ] Render `kind: "command"` turns, live command receipts, deduplication, and `tui` live-view handoff in Mobile `ChatView` & `DetailScreen`
- [ ] Render `kind: "command"` turns, live command receipts, and `tui` live disclosure handoff in Web `app.js` & `style.css`
- [ ] Add unit tests (`CCR-001`..`CCR-004`), verify all gates, and archive OpenSpec change
