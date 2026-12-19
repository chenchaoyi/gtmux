# Tasks: command-receipt-lifecycle

- [x] 1. Restrict `InteractiveTUI` in `internal/panecommands/panecommands.go` to genuine interactive TUI pickers and align client picker checks (`mobileapp/src/ui/commandReceipt.ts`, `internal/server/web/app.js`).
- [x] 2. Implement transient completed command receipt retirement (8s TTL with expand pause, newer-turn/next-prompt/next-command supersede) and `>= 14px` vector dismiss button on Mobile (`commandReceipt.ts`, `DetailScreen.tsx`, `ChatView.tsx`, `Icons.tsx`).
- [x] 3. Mirror transient completed command receipt retirement, `uiIcon('close')` dismiss button, and empty-state visibility check on Web (`internal/server/web/app.js`, `internal/server/web/style.css`).
- [x] 4. Add Go, Mobile, and Web regression tests (`CRL-001`..`CRL-003`), refresh test design trace, validate `./scripts/check-design.sh`, and archive OpenSpec change.
